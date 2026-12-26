package usecase

import (
	"context"
	"log"
	"time"

	"escalator/entity"
	"escalator/port"
	"escalator/rule"
)

// 管理者が担当者を登録する操作
type CreateAgent struct {
	users    port.UserRepository
	current  *CurrentUser
	password port.PasswordHasher
}

// 担当者の登録に必要な保存先と、パスワードのハッシュ化を渡して作る
func NewCreateAgent(users port.UserRepository, current *CurrentUser, password port.PasswordHasher) *CreateAgent {
	return &CreateAgent{users: users, current: current, password: password}
}

// 管理者が担当者を登録する
// 成功したときは、保存した担当者を返す
func (c *CreateAgent) Execute(ctx context.Context, authorization, name, email, password string) (entity.User, error) {
	actor, err := c.current.Execute(ctx, authorization)
	if err != nil {
		return entity.User{}, asRule(err)
	}
	if actor.Role != entity.RoleAdmin {
		return entity.User{}, rule.ErrForbidden
	}
	user, err := rule.NewAgent(name, email, password)
	if err != nil {
		return entity.User{}, asRule(err)
	}
	//保存するのは生のパスワードではなく、ハッシュだけ
	hash, err := c.password.Hash(password)
	if err != nil {
		return entity.User{}, asRule(err)
	}
	user.PasswordHash = hash
	saved, err := c.users.SaveAgent(ctx, user)
	if err != nil {
		return entity.User{}, asRule(err)
	}
	return saved, nil
}

// 管理者が利用者の一覧を取る操作
type ListUsers struct {
	users   port.UserRepository
	current *CurrentUser
}

// 一覧に必要な保存先と、今の利用者の確認を渡して作る
func NewListUsers(users port.UserRepository, current *CurrentUser) *ListUsers {
	return &ListUsers{users: users, current: current}
}

// 管理者が利用者の一覧を取る
func (l *ListUsers) Execute(ctx context.Context, authorization string) ([]entity.User, error) {
	actor, err := l.current.Execute(ctx, authorization)
	if err != nil {
		return nil, asRule(err)
	}
	if actor.Role != entity.RoleAdmin {
		return nil, rule.ErrForbidden
	}
	return l.users.List(ctx)
}

// 管理者が利用者を停止する操作
type SuspendUser struct {
	users   port.UserRepository
	current *CurrentUser
	screens ScreenConnection
	audit   *AuditLog
}

// 停止に必要な保存先と、画面の接続を渡して作る
func NewSuspendUser(users port.UserRepository, current *CurrentUser, screens ScreenConnection, audit *AuditLog) *SuspendUser {
	return &SuspendUser{users: users, current: current, screens: screens, audit: audit}
}

// 管理者だけが利用者を停止し、その人の画面の接続を切る
// 成功したときは、停止した利用者を返す
func (s *SuspendUser) Execute(ctx context.Context, authorization, userID string) (entity.User, error) {
	actor, err := s.current.Execute(ctx, authorization)
	if err != nil {
		return entity.User{}, asRule(err)
	}
	if actor.Role != entity.RoleAdmin {
		return entity.User{}, rule.ErrForbidden
	}
	user, err := s.users.FindByID(ctx, userID)
	if err != nil {
		return entity.User{}, asRule(err)
	}
	//自分自身は停止できない。管理者がいなくなるのを防ぐ
	if actor.ID == user.ID {
		return entity.User{}, rule.ErrSuspendSelf
	}
	suspended, err := rule.Suspend(user)
	if err != nil {
		return entity.User{}, asRule(err)
	}
	if err := s.users.UpdateStatus(ctx, suspended); err != nil {
		return entity.User{}, asRule(err)
	}
	if s.screens != nil {
		s.screens.CloseUser(suspended.ID)
		log.Printf("利用者を停止したため、その人の画面の接続を切りました。user_id=%s", suspended.ID)
		s.audit.Record(ctx, actor.ID, entity.AuditConnectionClosed, "user", suspended.ID, "画面の接続を切りました")
	}
	return suspended, nil
}

// 管理者が停止中の利用者を利用中に戻す操作
type ResumeUser struct {
	users   port.UserRepository
	current *CurrentUser
}

// 再開に必要な保存先を渡して作る
func NewResumeUser(users port.UserRepository, current *CurrentUser) *ResumeUser {
	return &ResumeUser{users: users, current: current}
}

// 管理者だけが、停止中の利用者を利用中に戻す
// 成功したときは、利用中に戻した利用者を返す
func (r *ResumeUser) Execute(ctx context.Context, authorization, userID string) (entity.User, error) {
	actor, err := r.current.Execute(ctx, authorization)
	if err != nil {
		return entity.User{}, asRule(err)
	}
	if actor.Role != entity.RoleAdmin {
		return entity.User{}, rule.ErrForbidden
	}
	user, err := r.users.FindByID(ctx, userID)
	if err != nil {
		return entity.User{}, asRule(err)
	}
	resumed, err := rule.Resume(user)
	if err != nil {
		return entity.User{}, asRule(err)
	}
	if err := r.users.UpdateStatus(ctx, resumed); err != nil {
		return entity.User{}, asRule(err)
	}
	return resumed, nil
}

// 管理者が申請者を顧客に結びつける操作
type LinkApplicant struct {
	users     port.UserRepository
	customers port.CustomerRepository
	current   *CurrentUser
	audit     *AuditLog
}

// 結びつけに必要な保存先を渡して作る
func NewLinkApplicant(users port.UserRepository, customers port.CustomerRepository, current *CurrentUser, audit *AuditLog) *LinkApplicant {
	return &LinkApplicant{users: users, customers: customers, current: current, audit: audit}
}

// 管理者だけが、申請者を顧客に結びつける
// 同じ顧客なら、何も変えずに今の利用者を返す
func (l *LinkApplicant) Execute(ctx context.Context, authorization, userID, customerID string) (entity.User, error) {
	actor, err := l.current.Execute(ctx, authorization)
	if err != nil {
		return entity.User{}, asRule(err)
	}
	if actor.Role != entity.RoleAdmin {
		return entity.User{}, rule.ErrForbidden
	}
	user, err := l.users.FindByID(ctx, userID)
	if err != nil {
		return entity.User{}, asRule(err)
	}
	linked, err := rule.LinkCustomer(user, customerID)
	if err != nil {
		return entity.User{}, asRule(err)
	}
	//いない顧客には結びつけない
	if _, err := l.customers.FindByID(ctx, customerID); err != nil {
		return entity.User{}, asRule(err)
	}
	//版が変わっていなければ、所属は同じなので保存しない
	if linked.AuthVersion == user.AuthVersion {
		return user, nil
	}
	if err := l.users.UpdateCustomer(ctx, linked); err != nil {
		return entity.User{}, asRule(err)
	}
	l.audit.Record(ctx, actor.ID, entity.AuditCustomerChanged, "user", linked.ID, "申請者の所属顧客を変更しました")
	return linked, nil
}

// 管理者が停止中の利用者を削除する操作
type DeleteUser struct {
	users     port.UserRepository
	customers port.CustomerRepository
	statuses  port.AgentStatusRepository
	queue     port.TicketQueue
	current   *CurrentUser
	notices   Notifier
	audit     *AuditLog
}

// 削除に必要な保存先、待ち順、知らせを渡して作る
func NewDeleteUser(users port.UserRepository, customers port.CustomerRepository, statuses port.AgentStatusRepository, queue port.TicketQueue, current *CurrentUser, notices Notifier, audit *AuditLog) *DeleteUser {
	return &DeleteUser{users: users, customers: customers, statuses: statuses, queue: queue, current: current, notices: notices, audit: audit}
}

// 管理者だけが停止中の利用者を削除する
// 担当者なら、先に対応中を待ちへ戻す
func (d *DeleteUser) Execute(ctx context.Context, authorization, userID string) (entity.User, error) {
	actor, err := d.current.Execute(ctx, authorization)
	if err != nil {
		return entity.User{}, asRule(err)
	}
	if actor.Role != entity.RoleAdmin {
		return entity.User{}, rule.ErrForbidden
	}
	user, err := d.users.FindByID(ctx, userID)
	if err != nil {
		return entity.User{}, asRule(err)
	}
	deleted, err := rule.Delete(user)
	if err != nil {
		return entity.User{}, asRule(err)
	}
	var released []entity.Ticket
	//担当者でなければ、戻す対応中は無い
	if user.Role == entity.RoleAgent {
		released, err = d.returnOpenWork(ctx, user)
		if err != nil {
			return entity.User{}, asRule(err)
		}
	}
	if err := d.users.MarkDeleted(ctx, deleted); err != nil {
		return entity.User{}, asRule(err)
	}
	for _, ticket := range released {
		d.audit.Record(ctx, actor.ID, entity.AuditTicketReleased, "ticket", ticket.ID, "利用者を削除するため、担当を外して待ちに戻しました")
	}
	return deleted, nil
}

// 担当者を離席にし、対応中を待ちに戻す
func (d *DeleteUser) returnOpenWork(ctx context.Context, user entity.User) ([]entity.Ticket, error) {
	now := time.Now()
	released, err := d.statuses.GoOffline(ctx, user.ID, now, func(ticket entity.Ticket) (int, error) {
		customer, err := d.customers.FindByID(ctx, ticket.CustomerID)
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
		return nil, asRule(err)
	}
	for _, ticket := range released {
		enqueueCtx, cancel := context.WithTimeout(ctx, 3*time.Second)
		err := d.queue.Enqueue(enqueueCtx, ticket.ID, ticket.PriorityScore)
		cancel()
		if err != nil {
			log.Printf("待ち順に載せられませんでした。チケットは待ちに戻してあります。id=%s: %v", ticket.ID, err)
		}
		d.notifyReturned(ctx, ticket)
	}
	return released, nil
}

// 待ちに戻したチケットを、担当者と起票した人へ知らせる
func (d *DeleteUser) notifyReturned(ctx context.Context, ticket entity.Ticket) {
	customerName := ""
	plan := ""
	customer, err := d.customers.FindByID(ctx, ticket.CustomerID)
	if err != nil {
		log.Printf("顧客が見つからないため、待ちに戻した知らせに顧客名を付けられませんでした。id=%s: %v", ticket.ID, err)
	} else {
		customerName = customer.Name
		plan = string(customer.Plan)
	}
	publish(d.notices, true, ticket.CreatedBy, map[string]any{
		"type":   "ticket_returned",
		"ticket": ticketView(ticket, customerName, plan),
	})
}

// 管理者が利用者の役割を変える操作
type ChangeRole struct {
	users     port.UserRepository
	customers port.CustomerRepository
	statuses  port.AgentStatusRepository
	queue     port.TicketQueue
	current   *CurrentUser
	notices   Notifier
	audit     *AuditLog
}

// 役割の変更に必要な保存先、待ち順、知らせを渡して作る
func NewChangeRole(users port.UserRepository, customers port.CustomerRepository, statuses port.AgentStatusRepository, queue port.TicketQueue, current *CurrentUser, notices Notifier, audit *AuditLog) *ChangeRole {
	return &ChangeRole{
		users:     users,
		customers: customers,
		statuses:  statuses,
		queue:     queue,
		current:   current,
		notices:   notices,
		audit:     audit,
	}
}

// 管理者だけが利用者の役割を変え、担当者を申請者にするときは対応中を先に待ちへ戻す
// 成功したときは、役割を変えた利用者を返す
func (c *ChangeRole) Execute(ctx context.Context, authorization, userID, role, customerID string) (entity.User, error) {
	actor, err := c.current.Execute(ctx, authorization)
	if err != nil {
		return entity.User{}, asRule(err)
	}
	if actor.Role != entity.RoleAdmin {
		return entity.User{}, rule.ErrForbidden
	}
	user, err := c.users.FindByID(ctx, userID)
	if err != nil {
		return entity.User{}, asRule(err)
	}
	//自分の役割は変えられない。管理者がいなくなるのを防ぐ
	if actor.ID == user.ID {
		return entity.User{}, rule.ErrChangeOwnRole
	}
	changed, err := rule.ChangeRole(user, entity.Role(role), customerID)
	if err != nil {
		return entity.User{}, asRule(err)
	}
	//申請者にするときは、結びつける顧客がいるかを確かめる
	if changed.Role == entity.RoleApplicant {
		if _, err := c.customers.FindByID(ctx, changed.CustomerID); err != nil {
			return entity.User{}, asRule(err)
		}
	}
	var released []entity.Ticket
	//担当者から申請者になるときだけ、対応中を待ちへ戻す
	if user.Role == entity.RoleAgent && changed.Role == entity.RoleApplicant {
		released, err = c.returnOpenWork(ctx, user)
		if err != nil {
			return entity.User{}, asRule(err)
		}
	}
	if err := c.users.UpdateRole(ctx, changed); err != nil {
		return entity.User{}, asRule(err)
	}
	c.audit.Record(ctx, actor.ID, entity.AuditRoleChanged, "user", changed.ID, "役割を"+roleLabel(user.Role)+"から"+roleLabel(changed.Role)+"にしました")
	for _, ticket := range released {
		c.audit.Record(ctx, actor.ID, entity.AuditTicketReleased, "ticket", ticket.ID, "役割を変えるため、担当を外して待ちに戻しました")
	}
	return changed, nil
}

// 記録に残す役割の日本語を返す
func roleLabel(role entity.Role) string {
	switch role {
	case entity.RoleApplicant:
		return "申請者"
	case entity.RoleAgent:
		return "担当者"
	case entity.RoleAdmin:
		return "管理者"
	default:
		return string(role)
	}
}

// 担当者を離席にし、対応中を待ちに戻す
func (c *ChangeRole) returnOpenWork(ctx context.Context, user entity.User) ([]entity.Ticket, error) {
	now := time.Now()
	released, err := c.statuses.GoOffline(ctx, user.ID, now, func(ticket entity.Ticket) (int, error) {
		customer, err := c.customers.FindByID(ctx, ticket.CustomerID)
		if err != nil {
			return 0, asRule(err)
		}
		planScore, err := rule.PlanScore(customer)
		if err != nil {
			return 0, asRule(err)
		}
		return rule.PriorityScore(ticket.Severity, planScore, ticket.CreatedAt, now, customer.SLAMinutes, false)
	})
	if err != nil {
		return nil, asRule(err)
	}
	for _, ticket := range released {
		enqueueCtx, cancel := context.WithTimeout(ctx, 3*time.Second)
		err := c.queue.Enqueue(enqueueCtx, ticket.ID, ticket.PriorityScore)
		cancel()
		if err != nil {
			log.Printf("待ち順に載せられませんでした。チケットは待ちに戻してあります。id=%s: %v", ticket.ID, err)
		}
		c.notifyReturned(ctx, ticket)
	}
	return released, nil
}

// 待ちに戻したチケットを、担当者と起票した人へ知らせる
func (c *ChangeRole) notifyReturned(ctx context.Context, ticket entity.Ticket) {
	customerName := ""
	plan := ""
	customer, err := c.customers.FindByID(ctx, ticket.CustomerID)
	if err != nil {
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
