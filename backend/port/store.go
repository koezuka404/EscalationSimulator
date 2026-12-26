package port

import (
	"context"
	"time"

	"escalator/entity"
)

// 顧客の保存と読み出し。実装は repository にある
type CustomerRepository interface {
	Save(ctx context.Context, customer entity.Customer) (entity.Customer, error)
	FindByID(ctx context.Context, id string) (entity.Customer, error)
	List(ctx context.Context) ([]entity.Customer, error)
	Update(ctx context.Context, customer entity.Customer) error
}

// 利用者の保存と読み出し
type UserRepository interface {
	Save(ctx context.Context, user entity.User) (entity.User, error)
	//担当者を保存し、稼働も待機中で作る
	SaveAgent(ctx context.Context, user entity.User) (entity.User, error)
	FindByID(ctx context.Context, id string) (entity.User, error)
	FindByEmail(ctx context.Context, email string) (entity.User, error)
	//失敗回数や停止時刻など、ログインの状態だけを更新する
	UpdateLoginState(ctx context.Context, user entity.User) error
	UpdateCustomer(ctx context.Context, user entity.User) error
	UpdateStatus(ctx context.Context, user entity.User) error
	UpdateRole(ctx context.Context, user entity.User) error
	//削除済みにし、メールアドレスも使えなくする
	MarkDeleted(ctx context.Context, user entity.User) error
	//認証の版を1つ増やす。古いログイン用トークンを使えなくする
	BumpAuthVersion(ctx context.Context, id string) error
	//番号から名前を引く。画面に担当者名を出すときに使う
	ListNames(ctx context.Context, ids []string) (map[string]string, error)
	ListApplicants(ctx context.Context) ([]entity.User, error)
	List(ctx context.Context) ([]entity.User, error)
	Count(ctx context.Context) (int, error)
}

// 再ログイン用の記録
type SessionRepository interface {
	Save(ctx context.Context, session entity.Session) error
	//このハッシュの再ログインを使えなくする
	RevokeByHash(ctx context.Context, tokenHash string) error
	FindUserIDByHash(ctx context.Context, tokenHash string) (string, error)
	//古いハッシュを新しい記録に入れ替える
	//すでに使われたハッシュなら reused が true になる
	Rotate(ctx context.Context, oldHash string, next entity.Session, now time.Time) (userID string, reused bool, err error)
}

// チケットと、そのメモと緊急度の履歴
type TicketRepository interface {
	Save(ctx context.Context, ticket entity.Ticket) (entity.Ticket, error)
	FindByID(ctx context.Context, id string) (entity.Ticket, error)
	//まだ担当が付いていないチケット
	ListOpen(ctx context.Context) ([]entity.Ticket, error)
	//現場の数字を出すために、指定時刻以降のチケットを読む
	ListForDashboard(ctx context.Context, since time.Time) ([]entity.Ticket, error)
	ListByCreator(ctx context.Context, createdBy string) ([]entity.Ticket, error)
	Search(ctx context.Context, filter TicketFilter) ([]entity.Ticket, error)
	ListSeverityChanges(ctx context.Context, ticketID string) ([]entity.SeverityChange, error)
	AddWorkNote(ctx context.Context, ticketID, userID, body string, createdAt time.Time) (entity.WorkNote, error)
	ListWorkNotes(ctx context.Context, ticketID string) ([]entity.WorkNote, error)
	Close(ctx context.Context, id, comment string, closedAt time.Time) (entity.Ticket, error)
	UpdateSeverity(ctx context.Context, id string, severity, score int, reason, changedBy string, now time.Time) (entity.Ticket, error)
	//待ちのチケットの点数だけを更新する。待ちでなければ false
	UpdateOpenScore(ctx context.Context, id string, score int, now time.Time) (bool, error)
	//目標時間を過ぎた知らせを出した印を付ける。すでに付いていれば false
	MarkSLANotified(ctx context.Context, id string, at time.Time) (bool, error)
	//担当を外して待ちに戻す
	Release(ctx context.Context, id string, score int, now time.Time) (entity.Ticket, error)
}

// 管理者の検索条件。空や0は「その条件では絞らない」
type TicketFilter struct {
	Status     string
	Severity   int
	CustomerID string
	AssigneeID string
}

// 待ち順。点数が大きいチケットを先に取り出す
type TicketQueue interface {
	Enqueue(ctx context.Context, ticketID string, score int) error
	//いちばん点数の高いチケットを取り出す。空なら ok が false
	PopMax(ctx context.Context) (ticketID string, score int, ok bool, err error)
	Remove(ctx context.Context, ticketID string) error
	//待ち順を、渡したチケットと点数で作り直す
	Replace(ctx context.Context, ticketIDs []string, scores []int) error
}

// 担当者1人の稼働
type AgentStatusView struct {
	UserID string
	Status string
}

type AgentStatusRepository interface {
	GoAvailable(ctx context.Context, agentID string, now time.Time) error
	//離席にする。持っていたチケットは待ちに戻し、その一覧を返す
	GoOffline(ctx context.Context, agentID string, now time.Time, scoreOf func(entity.Ticket) (int, error)) ([]entity.Ticket, error)
	List(ctx context.Context) ([]AgentStatusView, error)
}

type DemoRepository interface {
	Start(ctx context.Context, run entity.DemoRun) (entity.DemoRun, error)
	//作った件数を1つ増やす
	AddGenerated(ctx context.Context, id string) (entity.DemoRun, error)
	//止めるか完了にする。すでに終わっていれば false
	Finish(ctx context.Context, id, status string, at time.Time) (entity.DemoRun, bool, error)
	StopRunning(ctx context.Context, at time.Time) (entity.DemoRun, error)
	//前回の起動で残った実行中のデモを止める
	CloseInterrupted(ctx context.Context, at time.Time) error
}

// 待ち順の先頭を、空いている担当者に渡す
type ClaimStore interface {
	ClaimNext(ctx context.Context, agentID string, queue TicketQueue, overdue func(createdAt time.Time, slaMinutes int, now time.Time) bool) (entity.Ticket, error)
}

type AuditRepository interface {
	Save(ctx context.Context, entry entity.AuditEntry) error
}

type RequestLogRepository interface {
	Save(ctx context.Context, entry entity.RequestLogEntry) error
}

type ConnectionLogRepository interface {
	Save(ctx context.Context, entry entity.ConnectionLogEntry) error
}

type LoginAttemptRepository interface {
	Find(ctx context.Context, email, ip string) (entity.LoginAttempt, error)
	Save(ctx context.Context, attempt entity.LoginAttempt) error
}

// パスワードをハッシュにし、入力と照合する
type PasswordHasher interface {
	Hash(password string) (string, error)
	Matches(hash, password string) bool
}

// 短い期限のログイン用トークンを作る
type TokenIssuer interface {
	Issue(userID string, authVersion int, now time.Time) (string, time.Time, error)
}

// ログイン用トークンを読み、利用者と認証の版を返す
type TokenVerifier interface {
	Parse(raw string) (userID string, authVersion int, err error)
}

// 再ログイン用の印を作り、保存用のハッシュにする
type SecretTokens interface {
	New() (raw, hash string, err error)
	Hash(raw string) string
}
