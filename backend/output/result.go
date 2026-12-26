package output

import (
	"time"

	"escalator/entity"
)

// ログインと再ログインの結果。画面へ返す前の形
type LoginResult struct {
	//短い期限のログイン用トークン
	AccessToken string
	ExpiresAt   time.Time
	//Cookie に入れる再ログイン用トークン
	RefreshToken string
	//Cookie に入れる、なりすまし防止の印
	CSRFToken string
	User      entity.User
}

// 稼働を切り替えた結果
type AgentStatus struct {
	UserID string
	Status entity.AgentAvailability
}

// 申請者の一覧に出すチケット1件
type MyTicket struct {
	ID        string
	Title     string
	Severity  int
	Status    entity.TicketStatus
	CreatedAt time.Time
	//目標時間までの残り。分
	RemainingMinutes int
	Overdue          bool
	OverdueMinutes   int
	//担当者の名前。まだいなければ空
	AssigneeName string
}

// 詳細画面に出す緊急度の変更
type SeverityChange struct {
	FromSeverity  int
	ToSeverity    int
	Reason        string
	ChangedByName string
	CreatedAt     time.Time
}

// 詳細画面に出す対応メモ
type WorkNote struct {
	ID         string
	Body       string
	AuthorName string
	CreatedAt  time.Time
}

// チケットの詳細。本文に加えて、顧客名とメモと緊急度の履歴を持つ
type TicketDetail struct {
	Ticket          entity.Ticket
	CustomerName    string
	Plan            entity.Plan
	AssigneeName    string
	WorkNotes       []WorkNote
	SeverityChanges []SeverityChange
}

// 管理者の検索結果の1件
type FoundTicket struct {
	ID               string
	Title            string
	Severity         int
	Status           entity.TicketStatus
	CustomerID       string
	CustomerName     string
	Plan             entity.Plan
	AssigneeID       string
	AssigneeName     string
	PriorityScore    int
	CreatedAt        time.Time
	RemainingMinutes int
	Overdue          bool
	OverdueMinutes   int
}

// メモを保存した直後に返す形
type SavedWorkNote struct {
	ID         string
	TicketID   string
	Body       string
	AuthorName string
	CreatedAt  time.Time
}

// 待ち順の1件。順位と点数と残り時間を持つ
type WaitingTicket struct {
	//待ち順の何番目か。1から始まる
	Rank     int
	ID       string
	Title    string
	Severity int
	Plan     entity.Plan
	//作られてからの待ち時間。分
	WaitMinutes      int
	PriorityScore    int
	RemainingMinutes int
	Overdue          bool
	OverdueMinutes   int
	CustomerName     string
}

// 待ち順の画面に出す担当者
type SnapshotAgent struct {
	UserID string
	Name   string
	Status string
}

// 待ち順と担当者の稼働をまとめたもの
type QueuePicture struct {
	Tickets []WaitingTicket
	Agents  []SnapshotAgent
}

// 現場の数字
type Dashboard struct {
	WaitingCount    int
	InProgressCount int
	//完了までの平均。分
	AverageHandleMinutes int
	//初めて担当が付くまでの平均。分
	AverageFirstResponseMinutes int
	//目標時間を過ぎている件数
	OverdueCount int
	//目標時間を24時間以上過ぎている件数
	Overdue24hCount int
	AvailableCount  int
	BusyCount       int
	OfflineCount    int
}

// 画面へ送る知らせの宛先と中身
type Message struct {
	//担当者と管理者へ送る
	Staff bool
	//管理者だけに送る
	Admins bool
	//この申請者に送る。空なら申請者個人には送らない
	ApplicantID string
	//この利用者に送る
	UserID string
	Body   []byte
}

// 現場の数字が変わったことを知らせる中身を作る
func DashboardMessage(numbers Dashboard) map[string]any {
	return map[string]any{
		"type":      "dashboard_updated",
		"dashboard": dashboardPayload(numbers),
	}
}

// 画面が読む名前に合わせて、現場の数字を並べる
func dashboardPayload(numbers Dashboard) map[string]any {
	return map[string]any{
		"waiting_count":                  numbers.WaitingCount,
		"in_progress_count":              numbers.InProgressCount,
		"average_handle_minutes":         numbers.AverageHandleMinutes,
		"average_first_response_minutes": numbers.AverageFirstResponseMinutes,
		"overdue_count":                  numbers.OverdueCount,
		"overdue_24h_count":              numbers.Overdue24hCount,
		"available_count":                numbers.AvailableCount,
		"busy_count":                     numbers.BusyCount,
		"offline_count":                  numbers.OfflineCount,
	}
}
