package usecase

import (
	"context"
	"errors"
	"time"

	"escalator/entity"
	"escalator/output"
	"escalator/port"
	"escalator/rule"
)

// 申請者の自分の起票1件の形。中身は output と同じ
type MyTicket = output.MyTicket

// 申請者に、自分の起票を返す操作
type ListMyTickets struct {
	tickets   port.TicketRepository
	customers port.CustomerRepository
	users     port.UserRepository
	current   *CurrentUser
}

// 自分の起票を集めるのに必要な保存先を渡して作る
func NewListMyTickets(tickets port.TicketRepository, customers port.CustomerRepository, users port.UserRepository, current *CurrentUser) *ListMyTickets {
	return &ListMyTickets{tickets: tickets, customers: customers, users: users, current: current}
}

// 申請者に、自分の起票を更新が新しい順で返す
func (l *ListMyTickets) Execute(ctx context.Context, authorization string) ([]MyTicket, error) {
	actor, err := l.current.Execute(ctx, authorization)
	if err != nil {
		return nil, asRule(err)
	}
	if actor.Role != entity.RoleApplicant {
		return nil, rule.ErrMyTicketsForbidden
	}
	tickets, err := l.tickets.ListByCreator(ctx, actor.ID)
	if err != nil {
		return nil, asRule(err)
	}
	customers, err := l.customers.List(ctx)
	if err != nil {
		return nil, asRule(err)
	}
	byCustomer := make(map[string]entity.Customer, len(customers))
	for _, customer := range customers {
		byCustomer[customer.ID] = customer
	}
	names, err := l.users.ListNames(ctx, assigneeIDs(tickets))
	if err != nil {
		return nil, asRule(err)
	}
	now := time.Now()
	mine := make([]MyTicket, 0, len(tickets))
	for _, ticket := range tickets {
		customer := byCustomer[ticket.CustomerID]
		//担当が付いたあとは、超過としては扱わない
		_, remaining, overdueMinutes, overdue := rule.SLAProgress(ticket.CreatedAt, now, customer.SLAMinutes, ticket.AssigneeID != "")
		if remaining < 0 {
			remaining = 0
		}
		mine = append(mine, MyTicket{
			ID:               ticket.ID,
			Title:            ticket.Title,
			Severity:         ticket.Severity,
			Status:           ticket.Status,
			CreatedAt:        ticket.CreatedAt,
			RemainingMinutes: remaining,
			Overdue:          overdue,
			OverdueMinutes:   overdueMinutes,
			AssigneeName:     names[ticket.AssigneeID],
		})
	}
	return mine, nil
}

// チケットの担当者番号を、重複なく集める
// まだ担当が付いていないチケットは入れない
func assigneeIDs(tickets []entity.Ticket) []string {
	seen := make(map[string]struct{}, len(tickets))
	ids := make([]string, 0, len(tickets))
	for _, ticket := range tickets {
		if ticket.AssigneeID == "" {
			continue
		}
		if _, ok := seen[ticket.AssigneeID]; ok {
			continue
		}
		seen[ticket.AssigneeID] = struct{}{}
		ids = append(ids, ticket.AssigneeID)
	}
	return ids
}

// 緊急度の変更履歴1件の形。中身は output と同じ
type SeverityChange = output.SeverityChange

// 対応メモ1件の形。中身は output と同じ
type WorkNote = output.WorkNote

// チケット詳細の形。中身は output と同じ
type TicketDetail = output.TicketDetail

// 見られる人に、チケットの詳細を返す操作
type ShowTicket struct {
	tickets   port.TicketRepository
	customers port.CustomerRepository
	users     port.UserRepository
	current   *CurrentUser
}

// 詳細を集めるのに必要な保存先を渡して作る
func NewShowTicket(tickets port.TicketRepository, customers port.CustomerRepository, users port.UserRepository, current *CurrentUser) *ShowTicket {
	return &ShowTicket{tickets: tickets, customers: customers, users: users, current: current}
}

// 見られる人に、チケットの詳細、対応メモ、緊急度の変更履歴を返す
func (s *ShowTicket) Execute(ctx context.Context, authorization, ticketID string) (TicketDetail, error) {
	actor, err := s.current.Execute(ctx, authorization)
	if err != nil {
		return TicketDetail{}, asRule(err)
	}
	ticket, err := s.tickets.FindByID(ctx, ticketID)
	if err != nil {
		return TicketDetail{}, asRule(err)
	}
	if err := rule.CanViewTicket(actor.Role, actor.ID, ticket); err != nil {
		return TicketDetail{}, asRule(err)
	}
	customer, err := s.customers.FindByID(ctx, ticket.CustomerID)
	//顧客が見つからないときは、名前とプランを空のまま詳細を返す
	//それ以外の保存先の失敗だけ、ここで止める
	if err != nil && !errors.Is(err, port.ErrCustomerNotFound) {
		return TicketDetail{}, asRule(err)
	}
	changes, err := s.tickets.ListSeverityChanges(ctx, ticket.ID)
	if err != nil {
		return TicketDetail{}, asRule(err)
	}
	notes, err := s.tickets.ListWorkNotes(ctx, ticket.ID)
	if err != nil {
		return TicketDetail{}, asRule(err)
	}
	names, err := s.users.ListNames(ctx, detailNameIDs(ticket.AssigneeID, changes, notes))
	if err != nil {
		return TicketDetail{}, asRule(err)
	}
	shownNotes := make([]WorkNote, 0, len(notes))
	for _, note := range notes {
		shownNotes = append(shownNotes, WorkNote{
			ID:         note.ID,
			Body:       note.Body,
			AuthorName: names[note.UserID],
			CreatedAt:  note.CreatedAt,
		})
	}
	shown := make([]SeverityChange, 0, len(changes))
	for _, change := range changes {
		shown = append(shown, SeverityChange{
			FromSeverity:  change.FromSeverity,
			ToSeverity:    change.ToSeverity,
			Reason:        change.Reason,
			ChangedByName: names[change.ChangedBy],
			CreatedAt:     change.CreatedAt,
		})
	}
	return TicketDetail{
		Ticket:          ticket,
		CustomerName:    customer.Name,
		Plan:            customer.Plan,
		AssigneeName:    names[ticket.AssigneeID],
		WorkNotes:       shownNotes,
		SeverityChanges: shown,
	}, nil
}

// 詳細に出す名前を取るための番号を、重複なく集める
func detailNameIDs(assigneeID string, changes []entity.SeverityChange, notes []entity.WorkNote) []string {
	seen := make(map[string]struct{}, len(changes)+len(notes)+1)
	ids := make([]string, 0, len(changes)+len(notes)+1)
	if assigneeID != "" {
		seen[assigneeID] = struct{}{}
		ids = append(ids, assigneeID)
	}
	for _, note := range notes {
		if note.UserID == "" {
			continue
		}
		if _, ok := seen[note.UserID]; ok {
			continue
		}
		seen[note.UserID] = struct{}{}
		ids = append(ids, note.UserID)
	}
	for _, change := range changes {
		if change.ChangedBy == "" {
			continue
		}
		if _, ok := seen[change.ChangedBy]; ok {
			continue
		}
		seen[change.ChangedBy] = struct{}{}
		ids = append(ids, change.ChangedBy)
	}
	return ids
}

// 検索結果1件の形。中身は output と同じ
type FoundTicket = output.FoundTicket

// 管理者に、条件に合うチケットを返す操作
type SearchTickets struct {
	tickets   port.TicketRepository
	customers port.CustomerRepository
	users     port.UserRepository
	current   *CurrentUser
}

// 検索に必要な保存先を渡して作る
func NewSearchTickets(tickets port.TicketRepository, customers port.CustomerRepository, users port.UserRepository, current *CurrentUser) *SearchTickets {
	return &SearchTickets{tickets: tickets, customers: customers, users: users, current: current}
}

// 管理者に、条件に合うチケットを更新が新しい順で返す
// 状態、緊急度、顧客、担当者が空や0なら、その条件では絞らない
func (s *SearchTickets) Execute(ctx context.Context, authorization, status string, severity int, customerID, assigneeID string) ([]FoundTicket, error) {
	actor, err := s.current.Execute(ctx, authorization)
	if err != nil {
		return nil, asRule(err)
	}
	if actor.Role != entity.RoleAdmin {
		return nil, rule.ErrForbidden
	}
	filter := port.TicketFilter{CustomerID: customerID, AssigneeID: assigneeID}
	if status != "" {
		parsed, err := rule.ParseTicketStatus(status)
		if err != nil {
			return nil, asRule(err)
		}
		filter.Status = string(parsed)
	}
	if severity != 0 {
		if severity < 1 || severity > 4 {
			return nil, rule.ErrInvalidSeverity
		}
		filter.Severity = severity
	}
	tickets, err := s.tickets.Search(ctx, filter)
	if err != nil {
		return nil, asRule(err)
	}
	customers, err := s.customers.List(ctx)
	if err != nil {
		return nil, asRule(err)
	}
	byCustomer := make(map[string]entity.Customer, len(customers))
	for _, customer := range customers {
		byCustomer[customer.ID] = customer
	}
	names, err := s.users.ListNames(ctx, assigneeIDs(tickets))
	if err != nil {
		return nil, asRule(err)
	}
	now := time.Now()
	found := make([]FoundTicket, 0, len(tickets))
	for _, ticket := range tickets {
		customer := byCustomer[ticket.CustomerID]
		_, remaining, overdueMinutes, overdue := rule.SLAProgress(ticket.CreatedAt, now, customer.SLAMinutes, ticket.AssigneeID != "")
		if remaining < 0 {
			remaining = 0
		}
		found = append(found, FoundTicket{
			ID:               ticket.ID,
			Title:            ticket.Title,
			Severity:         ticket.Severity,
			Status:           ticket.Status,
			CustomerID:       ticket.CustomerID,
			CustomerName:     customer.Name,
			Plan:             customer.Plan,
			AssigneeID:       ticket.AssigneeID,
			AssigneeName:     names[ticket.AssigneeID],
			PriorityScore:    ticket.PriorityScore,
			CreatedAt:        ticket.CreatedAt,
			RemainingMinutes: remaining,
			Overdue:          overdue,
			OverdueMinutes:   overdueMinutes,
		})
	}
	return found, nil
}
