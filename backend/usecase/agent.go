package usecase

import (
	"context"
	"errors"
	"log"
	"time"

	"escalator/entity"
	"escalator/output"
	"escalator/port"
	"escalator/rule"
)

// 画面へ返す稼働の形。中身は output と同じ
type AgentStatus = output.AgentStatus

// 稼働を待機中か離席に切り替える操作
// 離席にしたときは、持っていた対応中を待ちに戻す
type ChangeAgentStatus struct {
	users     port.UserRepository
	customers port.CustomerRepository
	statuses  port.AgentStatusRepository
	queue     port.TicketQueue
	current   *CurrentUser
	notices   Notifier
	audit     *AuditLog
}

// 稼働の切り替えに必要な保存先と、知らせ、記録を渡して作る
func NewChangeAgentStatus(users port.UserRepository, customers port.CustomerRepository, statuses port.AgentStatusRepository, queue port.TicketQueue, current *CurrentUser, notices Notifier, audit *AuditLog) *ChangeAgentStatus {
	return &ChangeAgentStatus{users: users, customers: customers, statuses: statuses, queue: queue, current: current, notices: notices, audit: audit}
}

// 稼働を待機中か離席に切り替える
// 離席なら対応中を待ちに戻す
// 成功したときは、切り替えたあとの稼働を返す
func (c *ChangeAgentStatus) Execute(ctx context.Context, authorization, targetID, rawStatus string) (AgentStatus, error) {
	//画面から来た文字を、待機中か離席かに直す
	//対応中など、画面から選べない値ならここで止める
	next, err := rule.ParseAvailability(rawStatus)
	if err != nil {
		return AgentStatus{}, asRule(err)
	}
	//ログイン中の人を確かめる。通らなければ稼働は変えない
	actor, err := c.current.Execute(ctx, authorization)
	if err != nil {
		return AgentStatus{}, asRule(err)
	}
	//相手の番号が空なら、自分の稼働を変える
	if targetID == "" {
		targetID = actor.ID
	}
	targetName := actor.Name
	targetRole := actor.Role
	//他人の稼働を変えるときだけ、その人の名前と役割を取り直す
	//知らせに載せる名前と、役割の確認に使う
	if targetID != actor.ID {
		target, err := c.users.FindByID(ctx, targetID)
		if err != nil {
			return AgentStatus{}, asRule(err)
		}
		targetRole = target.Role
		targetName = target.Name
	}
	//自分なら担当者だけ、他人なら管理者だけ、という決まりを確かめる
	if err := rule.CanSetAvailability(actor.Role, actor.ID, targetID, targetRole, next); err != nil {
		return AgentStatus{}, asRule(err)
	}
	now := time.Now()
	//待機中にするときは、チケットは戻さない
	//対応中から待機中へ戻るのは、チケットを完了したとき
	if next == entity.AgentAvailable {
		if err := c.statuses.GoAvailable(ctx, targetID, now); err != nil {
			return AgentStatus{}, asRule(err)
		}
		publish(c.notices, true, "", map[string]any{
			"type":    "agent_status_changed",
			"user_id": targetID,
			"name":    targetName,
			"status":  next,
		})
		return AgentStatus{UserID: targetID, Status: next}, nil
	}
	//離席にするときは、対応中があれば担当を外す
	//点数は今の時刻で計算し直してから待ちに戻す
	released, err := c.statuses.GoOffline(ctx, targetID, now, func(ticket entity.Ticket) (int, error) {
		customer, err := c.customers.FindByID(ctx, ticket.CustomerID)
		if err != nil {
			return 0, asRule(err)
		}
		planScore, err := rule.PlanScore(customer)
		if err != nil {
			return 0, asRule(err)
		}
		//担当が外れたので、超過も待ち時間も、待ちの点数として計算する
		return rule.PriorityScore(ticket.Severity, planScore, ticket.CreatedAt, now, customer.SLAMinutes, false)
	})
	if err != nil {
		return AgentStatus{}, asRule(err)
	}
	for _, ticket := range released {
		//待ち順の保存先が遅くても、この操作全体は止めない
		enqueueCtx, cancel := context.WithTimeout(ctx, 3*time.Second)
		err := c.queue.Enqueue(enqueueCtx, ticket.ID, ticket.PriorityScore)
		cancel()
		if err != nil {
			//チケットはすでに待ちに戻してあるので、載せ直しはあとでやり直せる
			log.Printf("待ち順に載せられませんでした。チケットは待ちに戻してあります。id=%s: %v", ticket.ID, err)
		}
		c.notifyReturned(ctx, ticket)
		c.audit.Record(ctx, actor.ID, entity.AuditTicketReleased, "ticket", ticket.ID, "離席にしたため、担当を外して待ちに戻しました")
	}
	publish(c.notices, true, "", map[string]any{
		"type":    "agent_status_changed",
		"user_id": targetID,
		"name":    targetName,
		"status":  next,
	})
	return AgentStatus{UserID: targetID, Status: next}, nil
}

// 待ちに戻したチケットを、担当者と起票した人へ知らせる
func (c *ChangeAgentStatus) notifyReturned(ctx context.Context, ticket entity.Ticket) {
	customerName := ""
	plan := ""
	customer, err := c.customers.FindByID(ctx, ticket.CustomerID)
	if err != nil {
		//顧客が見つからなくても、知らせ自体は出す
		//そのときは顧客名とプランを空のままにする
		log.Printf("顧客が見つからないため、待ちに戻した知らせに顧客名を付けられませんでした。id=%s: %v", ticket.ID, err)
	} else {
		customerName = customer.Name
		plan = string(customer.Plan)
	}
	publish(c.notices, true, ticket.CreatedBy, map[string]any{
		"type":   "ticket_returned",
		"ticket": ticketView(ticket, customerName, plan),
	})
}

// 接続が切れた担当者を覚える道具
// 一定時間戻らない人を見つけ、離席にするときに使う
type AgentPresence interface {
	AgentsGoneSince(before time.Time) []string
	StillGone(userID string) bool
	ForgetGone(userID string)
}

// 接続が切れたまま戻らない担当者を離席にする操作
type ReleaseDisconnectedAgents struct {
	users     port.UserRepository
	customers port.CustomerRepository
	statuses  port.AgentStatusRepository
	queue     port.TicketQueue
	presence  AgentPresence
	notices   Notifier
	grace     time.Duration
	audit     *AuditLog
}

// 離席にするまでの猶予時間と、保存先、接続の記録を渡して作る
func NewReleaseDisconnectedAgents(users port.UserRepository, customers port.CustomerRepository, statuses port.AgentStatusRepository, queue port.TicketQueue, presence AgentPresence, notices Notifier, grace time.Duration, audit *AuditLog) *ReleaseDisconnectedAgents {
	return &ReleaseDisconnectedAgents{
		users:     users,
		customers: customers,
		statuses:  statuses,
		queue:     queue,
		presence:  presence,
		notices:   notices,
		grace:     grace,
		audit:     audit,
	}
}

// 接続がすべて切れてから一定時間戻らない担当者を離席にし、対応中を待ちに戻す
// 一人失敗しても、ほかの人の確認は続ける
// 全体としては、確認を一通り終えたら成功を返す
func (r *ReleaseDisconnectedAgents) Execute(ctx context.Context) error {
	//今から猶予時間だけ前より前に切れた人を対象にする
	due := r.presence.AgentsGoneSince(time.Now().Add(-r.grace))
	for _, id := range due {
		if err := r.releaseOne(ctx, id); err != nil {
			//次の確認でもう一度試すので、ここでは止めない
			log.Printf("接続が切れた担当者を離席にできませんでした。次の確認でもう一度試します。id=%s: %v", id, err)
		}
	}
	return nil
}

// 一人分を離席にする
// 途中で接続が戻っていたら、何もしない
func (r *ReleaseDisconnectedAgents) releaseOne(ctx context.Context, id string) error {
	//一覧を取ったあとで戻っていることがあるので、離席にする直前にもう一度確かめる
	if !r.presence.StillGone(id) {
		return nil
	}
	user, err := r.users.FindByID(ctx, id)
	if err != nil {
		//もういない人は、これ以上確認しない
		if errors.Is(err, port.ErrUserNotFound) {
			r.presence.ForgetGone(id)
			log.Printf("接続が切れた担当者が見つからなかったため、離席の確認をやめました。id=%s", id)
			return nil
		}
		return asRule(err)
	}
	//削除済み、または担当者でなくなった人は、離席の対象から外す
	if user.Status == entity.StatusDeleted || user.Role != entity.RoleAgent {
		r.presence.ForgetGone(id)
		return nil
	}
	//利用者を読んでいるあいだに戻ることがあるので、離席にする直前にもう一度確かめる
	if !r.presence.StillGone(id) {
		return nil
	}
	now := time.Now()
	//離席にするときは、対応中があれば担当を外す
	released, err := r.statuses.GoOffline(ctx, id, now, func(ticket entity.Ticket) (int, error) {
		customer, err := r.customers.FindByID(ctx, ticket.CustomerID)
		if err != nil {
			return 0, asRule(err)
		}
		planScore, err := rule.PlanScore(customer)
		if err != nil {
			return 0, asRule(err)
		}
		//担当が外れたので、待ちの点数として計算する
		return rule.PriorityScore(ticket.Severity, planScore, ticket.CreatedAt, now, customer.SLAMinutes, false)
	})
	if err != nil {
		return asRule(err)
	}
	//離席にできたので、切断の記録は消す
	r.presence.ForgetGone(id)
	for _, ticket := range released {
		//待ち順の保存先が遅くても、この確認全体は止めない
		enqueueCtx, cancel := context.WithTimeout(ctx, 3*time.Second)
		err := r.queue.Enqueue(enqueueCtx, ticket.ID, ticket.PriorityScore)
		cancel()
		if err != nil {
			//チケットはすでに待ちに戻してあるので、載せ直しはあとでやり直せる
			log.Printf("待ち順に載せられませんでした。チケットは待ちに戻してあります。id=%s: %v", ticket.ID, err)
		}
		r.notifyReturned(ctx, ticket)
		r.audit.Record(ctx, id, entity.AuditTicketReleased, "ticket", ticket.ID, "接続が切れたまま戻らなかったため、担当を外して待ちに戻しました")
	}
	publish(r.notices, true, "", map[string]any{
		"type":    "agent_status_changed",
		"user_id": id,
		"name":    user.Name,
		"status":  entity.AgentOffline,
	})
	return nil
}

// 待ちに戻したチケットを、担当者と起票した人へ知らせる
func (r *ReleaseDisconnectedAgents) notifyReturned(ctx context.Context, ticket entity.Ticket) {
	customerName := ""
	plan := ""
	customer, err := r.customers.FindByID(ctx, ticket.CustomerID)
	if err != nil {
		//顧客が見つからなくても、知らせ自体は出す
		log.Printf("顧客が見つからないため、待ちに戻した知らせに顧客名を付けられませんでした。id=%s: %v", ticket.ID, err)
	} else {
		customerName = customer.Name
		plan = string(customer.Plan)
	}
	publish(r.notices, true, ticket.CreatedBy, map[string]any{
		"type":   "ticket_returned",
		"ticket": ticketView(ticket, customerName, plan),
	})
}
