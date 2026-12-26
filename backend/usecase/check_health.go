package usecase

import (
	"context"
	"errors"
	"time"
)

var (
	ErrHealthDatabase = errors.New("データベースに接続できませんでした。しばらくしてから、もう一度試してください")
	ErrHealthQueue    = errors.New("待ち順の保存先に接続できませんでした。しばらくしてから、もう一度試してください")
	ErrHealthBoth     = errors.New("データベースと待ち順の保存先に接続できませんでした。しばらくしてから、もう一度試してください")
)

// 応答するかを確かめる相手。データベースと待ち順の保存先がこれを満たす
type Pinger interface {
	Ping(ctx context.Context) error
}

// データベースと待ち順の保存先が応答するか確かめる操作
type CheckHealth struct {
	database Pinger
	queue    Pinger
}

// 確かめる相手を渡して作る
func NewCheckHealth(database, queue Pinger) *CheckHealth {
	return &CheckHealth{database: database, queue: queue}
}

// データベースと待ち順の保存先が応答するか確かめる
// 両方だめなら ErrHealthBoth、片方だけならその側の失敗、両方応答すれば nil を返す
func (c *CheckHealth) Execute(ctx context.Context) error {
	dbErr := ping(ctx, c.database)
	queueErr := ping(ctx, c.queue)
	switch {
	case dbErr != nil && queueErr != nil:
		return ErrHealthBoth
	case dbErr != nil:
		return ErrHealthDatabase
	case queueErr != nil:
		return ErrHealthQueue
	default:
		return nil
	}
}

// 相手が3秒以内に応答するかを見る
// 元の操作が先に止まっていても、この確認だけは3秒まで待つ
func ping(ctx context.Context, target Pinger) error {
	pingCtx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	return target.Ping(pingCtx)
}
