package entity

import "time"

// チケットの進み方
type TicketStatus string

const (
	//まだ担当が付いていない。待ち順に並ぶ
	TicketOpen TicketStatus = "open"
	//担当が付いて対応している
	TicketInProgress TicketStatus = "in_progress"
	//対応が終わった
	TicketClosed TicketStatus = "closed"
)

// 問い合わせの種類
type Category string

const (
	CategoryIncident Category = "incident"
	CategoryBug      Category = "bug"
	CategoryQuestion Category = "question"
	CategoryRequest  Category = "request"
	CategoryOther    Category = "other"
)

// 対応メモをチケットの記録と区別するための種類
const WorkNoteKind = "work_note"

// 担当者や管理者がチケットに残すメモ
type WorkNote struct {
	ID       string
	TicketID string
	//書いた人
	UserID    string
	Body      string
	CreatedAt time.Time
}

// 緊急度を変えた記録
type SeverityChange struct {
	FromSeverity int
	ToSeverity   int
	Reason       string
	//変えた人
	ChangedBy string
	CreatedAt time.Time
}

// 1件の問い合わせ
type Ticket struct {
	ID string
	//どの顧客の問い合わせか
	CustomerID string
	//起票した申請者
	CreatedBy   string
	Title       string
	Description string
	//緊急度。1から4
	Severity int
	Category Category
	Status   TicketStatus
	//担当者。待ちのときは空
	AssigneeID string
	//待ち順に使う点数。大きいほど先
	PriorityScore int
	CreatedAt     time.Time
	//いまの担当が付いた時刻。待ちに戻るとゼロに戻る
	ClaimedAt time.Time
	//初めて担当が付いた時刻。待ちに戻しても残す
	FirstClaimedAt time.Time
	//目標時間を過ぎてから初めて担当が付いた時刻
	OverdueClaimedAt time.Time
	ClosedAt         time.Time
	//完了したときのコメント
	CloseComment string
	//目標時間を過ぎた知らせを出した時刻。二重に出さないために残す
	SlaNotifiedAt time.Time
}
