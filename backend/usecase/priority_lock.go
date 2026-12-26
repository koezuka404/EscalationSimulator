package usecase

import (
	"context"
	"log"
	"time"
)

// 点数のやり直しが同時に走らないように使う鍵の名前
const PriorityLockKey = "lock:recalc_priority"

// 先に取れた人だけが処理できるようにする鍵
// TryLock は取れたら token と true、取れなければ false を返す
type PriorityLock interface {
	TryLock(ctx context.Context, key string, ttl time.Duration) (token string, ok bool, err error)
	Unlock(ctx context.Context, key, token string) error
}

// 点数のやり直しが重ならないように、先に取れたときだけ実行する
// 取れなかったときは run を呼ばず、missed が空でなければその文を記録する
func WithPriorityLock(ctx context.Context, locks PriorityLock, every time.Duration, missed string, run func()) {
	//すでに止まっている操作では、鍵を取りに行かない
	if ctx.Err() != nil {
		return
	}
	token, ok, err := locks.TryLock(ctx, PriorityLockKey, every)
	if err != nil {
		log.Printf("点数のやり直しを始められませんでした: %v", err)
		return
	}
	if !ok {
		//別のやり直しが鍵を持っているので、今回は飛ばす
		if missed != "" {
			log.Printf("%s", missed)
		}
		return
	}
	defer func() {
		//元の操作が止まっていても、鍵は戻す
		//戻しに失敗しても、鍵には期限があるので、しばらくしてから次が始まる
		unlockCtx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		defer cancel()
		if err := locks.Unlock(unlockCtx, PriorityLockKey, token); err != nil {
			log.Printf("点数のやり直しを終えても、次をすぐ始められる状態に戻せませんでした。次のやり直しは、しばらくしてから始まります: %v", err)
		}
	}()
	run()
}
