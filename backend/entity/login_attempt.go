package entity

import "time"

// メールアドレスと接続元ごとのログイン失敗。続けて失敗したときに一時的に止めるために使う
type LoginAttempt struct {
	ID string
	//試したメールアドレス
	Email string
	//試した接続元
	IPAddress string
	//続けて失敗した回数
	FailedCount int
	//この時刻まではログインを受け付けない。ゼロなら止まっていない
	LockedUntil time.Time
	//最後に失敗した時刻
	LastFailedAt time.Time
	CreatedAt    time.Time
	UpdatedAt    time.Time
}
