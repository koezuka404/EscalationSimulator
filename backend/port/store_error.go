package port

import "errors"

// 保存先が返す失敗。画面向けの日本語は、このあと rule のエラーに置き換える
var (
	//待ちのチケットではない
	ErrNotWaiting = errors.New("not waiting")
	//担当者がすでに別のチケットを持っている
	ErrAgentBusy = errors.New("agent busy")
	//待ち順の保存先が使えない
	ErrQueueUnavailable = errors.New("queue unavailable")
	//待ち順が空
	ErrQueueEmpty = errors.New("queue empty")
	//待ち順とチケットの中身が食い違っている
	ErrQueueMismatch    = errors.New("queue mismatch")
	ErrDemoRunning      = errors.New("demo running")
	ErrDemoNotRunning   = errors.New("demo not running")
	ErrCustomerNotFound = errors.New("customer not found")
	ErrEmailTaken       = errors.New("email taken")
	ErrUserNotFound     = errors.New("user not found")
	ErrTicketNotFound   = errors.New("ticket not found")
	//完了したチケットの緊急度は変えられない
	ErrSeverityClosed = errors.New("severity closed")
	//緊急度が今と同じ
	ErrSeveritySame = errors.New("severity same")
	//完了したチケットにはメモを書けない
	ErrWorkNoteClosed = errors.New("work note closed")
	//対応中のチケットがあるので待機中にできない
	ErrCannotBecomeAvailable = errors.New("cannot become available")
	ErrInvalidRefresh        = errors.New("invalid refresh")
	//対応中ではない
	ErrNotInProgress = errors.New("not in progress")
)
