package entity

import "time"

// 再ログインに使う記録。生のトークンは持たず、ハッシュだけを保存する
type Session struct {
	//この記録の番号
	ID string
	//誰のログインか
	UserID string
	//再ログイン用トークンのハッシュ。照合に使う
	TokenHash string
	//同じログインから続く再ログインをまとめる番号。使い回しを見つけるときに使う
	FamilyID string
	//この再ログインが使えなくなる時刻
	ExpiresAt time.Time
}
