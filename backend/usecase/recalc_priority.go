package usecase

import (
	"context"
	"log"
	"time"

	"escalator/entity"
	"escalator/port"
	"escalator/rule"
)

// 対応待ちの点数を今の時刻でやり直す操作
type RecalcOpenScores struct {
	tickets   port.TicketRepository
	customers port.CustomerRepository
	queue     port.TicketQueue
	notices   Notifier
}

// 点数のやり直しに必要な保存先と知らせを渡して作る
func NewRecalcOpenScores(tickets port.TicketRepository, customers port.CustomerRepository, queue port.TicketQueue, notices Notifier) *RecalcOpenScores {
	return &RecalcOpenScores{tickets: tickets, customers: customers, queue: queue, notices: notices}
}

// 対応待ちの点数を今の時刻でやり直し、待ち順も同じ点数にする
// 1件失敗しても、ほかのチケットのやり直しは続ける
func (r *RecalcOpenScores) Execute(ctx context.Context) error {
	open, byID, err := r.openTickets(ctx)
	if err != nil {
		return asRule(err)
	}
	now := time.Now()
	for _, ticket := range open {
		score, ok := r.refreshOpen(ctx, ticket, byID, now)
		if !ok {
			continue
		}
		//点数は保存済みなので、待ち順の直しが失敗してもチケットの点数は残る
		enqueueCtx, cancel := context.WithTimeout(ctx, 3*time.Second)
		err = r.queue.Enqueue(enqueueCtx, ticket.ID, score)
		cancel()
		if err != nil {
			log.Printf("待ち順の点数を直せませんでした。点数は保存してあります。id=%s: %v", ticket.ID, err)
		}
	}
	return nil
}

// 待ち順を空にして、今の対応待ちだけを載せ直す
func (r *RecalcOpenScores) Rebuild(ctx context.Context) error {
	open, byID, err := r.openTickets(ctx)
	if err != nil {
		return asRule(err)
	}
	now := time.Now()
	ids := make([]string, 0, len(open))
	scores := make([]int, 0, len(open))
	for _, ticket := range open {
		score, ok := r.refreshOpen(ctx, ticket, byID, now)
		if !ok {
			continue
		}
		ids = append(ids, ticket.ID)
		scores = append(scores, score)
	}
	//載せ直しはまとめて行うので、途中まで載せた状態を残さない
	replaceCtx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	if err := r.queue.Replace(replaceCtx, ids, scores); err != nil {
		return asRule(err)
	}
	log.Printf("待ち順を対応待ちから作り直しました。件数=%d", len(ids))
	return nil
}

// 対応待ちの一覧と、顧客を番号で引ける表を返す
func (r *RecalcOpenScores) openTickets(ctx context.Context) ([]entity.Ticket, map[string]entity.Customer, error) {
	open, err := r.tickets.ListOpen(ctx)
	if err != nil {
		return nil, nil, asRule(err)
	}
	customers, err := r.customers.List(ctx)
	if err != nil {
		return nil, nil, asRule(err)
	}
	//チケットごとに顧客を探し直さないよう、先に番号で引ける表にする
	byID := make(map[string]entity.Customer, len(customers))
	for _, customer := range customers {
		byID[customer.ID] = customer
	}
	return open, byID, nil
}

// 1件の対応待ちの点数を今の時刻で保存する
// 保存できたときは新しい点数と true、できなかったときは false を返す
func (r *RecalcOpenScores) refreshOpen(ctx context.Context, ticket entity.Ticket, byID map[string]entity.Customer, now time.Time) (int, bool) {
	customer, ok := byID[ticket.CustomerID]
	if !ok {
		log.Printf("顧客が見つからないため、点数をやり直せませんでした。id=%s", ticket.ID)
		return 0, false
	}
	planScore, err := rule.PlanScore(customer)
	if err != nil {
		log.Printf("点数を計算できませんでした。id=%s: %v", ticket.ID, err)
		return 0, false
	}
	score, err := rule.PriorityScore(ticket.Severity, planScore, ticket.CreatedAt, now, customer.SLAMinutes, false)
	if err != nil {
		log.Printf("点数を計算できませんでした。id=%s: %v", ticket.ID, err)
		return 0, false
	}
	saved, err := r.tickets.UpdateOpenScore(ctx, ticket.ID, score, now)
	if err != nil {
		log.Printf("対応待ちの点数を保存できませんでした。id=%s: %v", ticket.ID, err)
		return 0, false
	}
	//保存のあいだに対応中や完了になったチケットは、待ち順の点数を直さない
	if !saved {
		return 0, false
	}
	_, _, overdueMinutes, overdue := rule.SLAProgress(ticket.CreatedAt, now, customer.SLAMinutes, false)
	//初めて約束時間を過ぎたときだけ知らせる
	//すでに知らせたチケットは、SlaNotifiedAt が入っている
	if overdue && ticket.SlaNotifiedAt.IsZero() {
		marked, err := r.tickets.MarkSLANotified(ctx, ticket.ID, now)
		if err != nil {
			log.Printf("約束時間を過ぎた印を付けられませんでした。id=%s: %v", ticket.ID, err)
		} else if marked {
			//印を付けられたときだけ知らせる。同時に別の処理が先に付けたときは送らない
			publish(r.notices, true, ticket.CreatedBy, map[string]any{
				"type":            "sla_overdue",
				"ticket_id":       ticket.ID,
				"title":           ticket.Title,
				"severity":        ticket.Severity,
				"priority_score":  score,
				"overdue_minutes": overdueMinutes,
			})
		}
	}
	return score, true
}
