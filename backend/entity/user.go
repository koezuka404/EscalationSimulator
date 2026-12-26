package entity

import "time"

// 利用者の役割。画面でできることが変わる
type Role string

const (
	//問い合わせを出す人
	RoleApplicant Role = "applicant"
	//問い合わせを担当する人
	RoleAgent Role = "agent"
	//利用者と顧客と全体のチケットを管理する人
	RoleAdmin Role = "admin"
)

// アカウントの状態
type AccountStatus string

const (
	//ログインして使える
	StatusActive AccountStatus = "active"
	//管理者が止めた。ログインできない
	StatusSuspended AccountStatus = "suspended"
	//削除済み。一覧には出さない
	StatusDeleted AccountStatus = "deleted"
)

// ログインする人
type User struct {
	ID    string
	Email string
	//パスワードそのものではなく、照合用のハッシュ
	PasswordHash string
	Name         string
	Role         Role
	//申請者が所属する顧客。担当者と管理者は空のことがある
	CustomerID string
	Status     AccountStatus
	//ログインを無効にする番号。役割や状態が変わると増える
	AuthVersion int
	//続けてログインに失敗した回数
	FailedLoginCount int
	//この時刻まではログインを受け付けない。ゼロなら止まっていない
	LockedUntil time.Time
}
