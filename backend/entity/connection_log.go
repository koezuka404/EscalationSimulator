package entity

import "time"

const (
	//画面との接続が始まった
	ConnectionOpened = "connected"
	//画面との接続が終わった
	ConnectionClosed = "disconnected"
	//サーバー側から接続を切った
	ConnectionForcedOff = "forced_close"
)

// 画面との接続の開始と終了の記録
type ConnectionLogEntry struct {
	ID string
	//接続した利用者
	UserID string
	//この接続の番号
	ConnectionID string
	//開始、終了、強制終了のどれか
	EventType string
	//切った理由。普通の終了なら空のことがある
	Reason string
	//接続元
	IPAddress string
	CreatedAt time.Time
}
