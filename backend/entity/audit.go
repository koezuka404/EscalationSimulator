package entity

import "time"

const (
	AuditLogin  = "login"
	AuditLogout = "logout"
	//古い再ログイン用トークンがもう一度使われた
	AuditRefreshReused = "refresh_reused"
	//失敗が続いてログインを止めた
	AuditLoginLocked     = "login_locked"
	AuditTicketCreated   = "ticket_created"
	AuditTicketClaimed   = "ticket_claimed"
	AuditSeverityChanged = "severity_changed"
	AuditTicketClosed    = "ticket_closed"
	AuditTicketReleased  = "ticket_released"
	AuditCustomerChanged = "customer_changed"
	AuditRoleChanged     = "role_changed"
	AuditDemoStarted     = "demo_started"
	AuditDemoStopped     = "demo_stopped"
	//短時間に操作が多すぎて止めた
	AuditRateLimited = "rate_limited"
	//画面との接続を切った
	AuditConnectionClosed = "connection_closed"
)

// 誰が何をしたかの記録。あとから操作を追うために残す
type AuditEntry struct {
	ID string
	//操作した利用者。いないときは空のことがある
	UserID string
	//上の定数のどれか
	Action string
	//対象の種類。チケットや利用者など
	TargetType string
	//対象の番号
	TargetID string
	//操作した接続元
	IPAddress string
	//補足。理由など
	Details   string
	CreatedAt time.Time
}
