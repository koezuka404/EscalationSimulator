package usecase

import (
	"context"
	"errors"
	"log"
	"sort"
	"time"

	"escalator/entity"
	"escalator/output"
	"escalator/port"
	"escalator/rule"
)

// 担当者がいちばん先の対応待ちを引き取る操作
type ClaimNextTicket struct {
	claims  port.ClaimStore
	queue   port.TicketQueue
	current *CurrentUser
	notices Notifier
	scores  *RecalcOpenScores
	locks   PriorityLock
	every   time.Duration
	audit   *AuditLog
}

// 引き取りに必要な保存先、待ち順、点数のやり直しを渡して作る
func NewClaimNextTicket(claims port.ClaimStore, queue port.TicketQueue, current *CurrentUser, notices Notifier, scores *RecalcOpenScores, locks PriorityLock, every time.Duration, audit *AuditLog) *ClaimNextTicket {
	return &ClaimNextTicket{claims: claims, queue: queue, current: current, notices: notices, scores: scores, locks: locks, every: every, audit: audit}
}

// 担当者がいちばん先の対応待ちを引き取る
// 成功したときは、引き取ったチケットを返す
func (c *ClaimNextTicket) Execute(ctx context.Context, authorization string) (entity.Ticket, error) {
	actor, err := c.current.Execute(ctx, authorization)
	if err != nil {
		return entity.Ticket{}, asRule(err)
	}
	//引き取れるのは担当者だけ
	if actor.Role != entity.RoleAgent {
		return entity.Ticket{}, rule.ErrClaimAgent
	}
	ticket, err := c.claims.ClaimNext(ctx, actor.ID, c.queue, func(createdAt time.Time, slaMinutes int, at time.Time) bool {
		_, _, _, late := rule.SLAProgress(createdAt, at, slaMinutes, false)
		return late
	})
	if errors.Is(err, port.ErrQueueMismatch) {
		//待ち順と対応待ちがずれているので、作り直してから失敗を返す
		c.rebuildAfterMismatch(ctx)
		return entity.Ticket{}, rule.ErrQueueUnavailable
	}
	if err != nil {
		return entity.Ticket{}, asRule(err)
	}
	publish(c.notices, true, ticket.CreatedBy, map[string]any{
		"type":          "ticket_claimed",
		"ticket_id":     ticket.ID,
		"title":         ticket.Title,
		"assignee_id":   actor.ID,
		"assignee_name": actor.Name,
	})
	c.audit.Record(ctx, actor.ID, entity.AuditTicketClaimed, "ticket", ticket.ID, "チケットを引き取りました")
	return ticket, nil
}

// 3回担当を付けられなかったとき、対応待ちから待ち順を作り直す
func (c *ClaimNextTicket) rebuildAfterMismatch(ctx context.Context) {
	WithPriorityLock(ctx, c.locks, c.every, "待ち順の作り直しは、別のやり直しの途中だったため飛ばしました", func() {
		if err := c.scores.Rebuild(ctx); err != nil {
			log.Printf("待ち順を作り直せませんでした: %v", err)
		}
	})
}

// 待ち一覧の1件の形。中身は output と同じ
type WaitingTicket = output.WaitingTicket

// 担当者と管理者に、対応待ちを返す操作
type ListWaitingTickets struct {
	tickets   port.TicketRepository
	customers port.CustomerRepository
	current   *CurrentUser
}

// 待ち一覧に必要な保存先を渡して作る
func NewListWaitingTickets(tickets port.TicketRepository, customers port.CustomerRepository, current *CurrentUser) *ListWaitingTickets {
	return &ListWaitingTickets{tickets: tickets, customers: customers, current: current}
}

// 担当者と管理者に、対応待ちを点数の高い順で返す
func (l *ListWaitingTickets) Execute(ctx context.Context, authorization string) ([]WaitingTicket, error) {
	actor, err := l.current.Execute(ctx, authorization)
	if err != nil {
		return nil, asRule(err)
	}
	if actor.Role != entity.RoleAgent && actor.Role != entity.RoleAdmin {
		return nil, rule.ErrQueueForbidden
	}
	open, err := l.tickets.ListOpen(ctx)
	if err != nil {
		return nil, asRule(err)
	}
	customers, err := l.customers.List(ctx)
	if err != nil {
		return nil, asRule(err)
	}
	return arrangeWaiting(open, customers, time.Now()), nil
}

// 対応待ちを点数の高い順に並べ、画面向けの形にする
func arrangeWaiting(open []entity.Ticket, customers []entity.Customer, now time.Time) []WaitingTicket {
	byID := make(map[string]entity.Customer, len(customers))
	for _, customer := range customers {
		byID[customer.ID] = customer
	}
	sort.Slice(open, func(i, j int) bool {
		return rule.WaitingFirst(open[i].PriorityScore, open[i].CreatedAt, open[i].ID, open[j].PriorityScore, open[j].CreatedAt, open[j].ID)
	})
	waiting := make([]WaitingTicket, 0, len(open))
	for i, ticket := range open {
		customer := byID[ticket.CustomerID]
		waited, remaining, overdueMinutes, overdue := rule.SLAProgress(ticket.CreatedAt, now, customer.SLAMinutes, ticket.AssigneeID != "")
		waiting = append(waiting, WaitingTicket{
			Rank:             i + 1,
			ID:               ticket.ID,
			Title:            ticket.Title,
			Severity:         ticket.Severity,
			Plan:             customer.Plan,
			WaitMinutes:      waited,
			PriorityScore:    ticket.PriorityScore,
			RemainingMinutes: remaining,
			Overdue:          overdue,
			OverdueMinutes:   overdueMinutes,
			CustomerName:     customer.Name,
		})
	}
	return waiting
}

// 待ち順の画面に出す担当者1人の形。中身は output と同じ
type SnapshotAgent = output.SnapshotAgent

// 待ち順と稼働をまとめた形。中身は output と同じ
type QueuePicture = output.QueuePicture

// つながった担当者と管理者に、今の待ち順と稼働を返す操作
type QueueSnapshot struct {
	tickets   port.TicketRepository
	customers port.CustomerRepository
	users     port.UserRepository
	statuses  port.AgentStatusRepository
}

// 待ち順のまとめに必要な保存先を渡して作る
func NewQueueSnapshot(tickets port.TicketRepository, customers port.CustomerRepository, users port.UserRepository, statuses port.AgentStatusRepository) *QueueSnapshot {
	return &QueueSnapshot{tickets: tickets, customers: customers, users: users, statuses: statuses}
}

// つながった担当者と管理者に、今の待ち順と稼働を返す
// ログインの確認は、この操作の外側で済んでいる前提
func (s *QueueSnapshot) Execute(ctx context.Context) (QueuePicture, error) {
	open, err := s.tickets.ListOpen(ctx)
	if err != nil {
		return QueuePicture{}, asRule(err)
	}
	customers, err := s.customers.List(ctx)
	if err != nil {
		return QueuePicture{}, asRule(err)
	}
	statuses, err := s.statuses.List(ctx)
	if err != nil {
		return QueuePicture{}, asRule(err)
	}
	ids := make([]string, 0, len(statuses))
	for _, status := range statuses {
		ids = append(ids, status.UserID)
	}
	names, err := s.users.ListNames(ctx, ids)
	if err != nil {
		return QueuePicture{}, asRule(err)
	}
	agents := make([]SnapshotAgent, 0, len(statuses))
	for _, status := range statuses {
		agents = append(agents, SnapshotAgent{
			UserID: status.UserID,
			Name:   names[status.UserID],
			Status: status.Status,
		})
	}
	return QueuePicture{
		Tickets: arrangeWaiting(open, customers, time.Now()),
		Agents:  agents,
	}, nil
}
