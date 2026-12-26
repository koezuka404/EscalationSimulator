package job

import (
	"context"
	"time"
)

// 接続が切れたままの担当者を離席にする処理
type disconnectedRelease interface {
	Execute(ctx context.Context) error
}

// 一定間隔で、接続が切れたままの担当者を確認する定期処理
// every ごとに release.Execute を呼ぶ
type ReleaseDisconnectedAgent struct {
	release disconnectedRelease
	every   time.Duration
}

// 離席にする定期処理を用意する
func NewReleaseDisconnectedAgent(release disconnectedRelease, every time.Duration) *ReleaseDisconnectedAgent {
	return &ReleaseDisconnectedAgent{release: release, every: every}
}

// 一定間隔で、接続が切れたままの担当者を離席にする
// ctx が終わるまで every ごとに確認する
// 確認の失敗はここでは扱わず、次の間隔でもう一度試す
func (j *ReleaseDisconnectedAgent) Run(ctx context.Context) {
	ticker := time.NewTicker(j.every)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			//止める合図と間隔が同時に来たときは、確認せずに終わる
			if ctx.Err() != nil {
				return
			}
			_ = j.release.Execute(ctx)
		}
	}
}
