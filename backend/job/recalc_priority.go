package job

import (
	"context"
	"log"
	"time"

	"escalator/usecase"
)

// 対応待ちの点数をやり直す処理
// Rebuild は待ち順を作り直し、Execute は今の待ち順の点数だけを直す
type openScores interface {
	Rebuild(ctx context.Context) error
	Execute(ctx context.Context) error
}

// 現場の数字をまとめて画面へ知らせる処理
type DashboardSummary interface {
	Publish(ctx context.Context, notices usecase.Notifier)
}

// 起動時と一定間隔で、待ち順の点数をやり直す定期処理
// locks は、複数のサーバーや操作が同時にやり直さないための鍵
type RecalcPriority struct {
	recalc    openScores
	dashboard DashboardSummary
	notices   usecase.Notifier
	locks     usecase.PriorityLock
	every     time.Duration
}

// 点数をやり直す定期処理を用意する
func NewRecalcPriority(recalc openScores, dashboard DashboardSummary, notices usecase.Notifier, locks usecase.PriorityLock, every time.Duration) *RecalcPriority {
	return &RecalcPriority{recalc: recalc, dashboard: dashboard, notices: notices, locks: locks, every: every}
}

// 起動時に待ち順を作り直し、その後は一定間隔で点数をやり直す
// 最初に rebuild で待ち順を今の対応待ちだけにする
// そのあと ctx が終わるまで every ごとに runOnce を呼ぶ
func (j *RecalcPriority) Run(ctx context.Context) {
	j.rebuild(ctx)
	ticker := time.NewTicker(j.every)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			j.runOnce(ctx)
		}
	}
}

// 他で実行中なら飛ばし、対応待ちだけを待ち順へ載せ直す
// 起動直後は、前回の待ち順が残っていることがあるので作り直す
// 作り直したあとは、現場の数字も画面へ知らせる
func (j *RecalcPriority) rebuild(ctx context.Context) {
	j.withLock(ctx, "待ち順の作り直しは、別のやり直しの途中だったため飛ばしました", func() {
		if err := j.recalc.Rebuild(ctx); err != nil {
			log.Printf("待ち順を作り直せませんでした: %v", err)
		}
		if j.dashboard != nil {
			j.dashboard.Publish(ctx, j.notices)
		}
	})
}

// 他で実行中なら飛ばし、対応待ちの点数をやり直し、現場の数字をまとめる
// 待ち時間は時間とともに増えるので、点数を今の時刻で付け直す
func (j *RecalcPriority) runOnce(ctx context.Context) {
	j.withLock(ctx, "", func() {
		if err := j.recalc.Execute(ctx); err != nil {
			log.Printf("対応待ちの点数をやり直せませんでした: %v", err)
		}
		if j.dashboard != nil {
			j.dashboard.Publish(ctx, j.notices)
		}
	})
}

// 点数のやり直しが重ならないように、鍵を取れたときだけ run を実行する
// missed が空でなければ、鍵が取れなかったときにその文を記録する
func (j *RecalcPriority) withLock(ctx context.Context, missed string, run func()) {
	usecase.WithPriorityLock(ctx, j.locks, j.every, missed, run)
}
