package entity

import "time"

const (
	//デモが問い合わせを作り続けている
	DemoRunning = "running"
	//管理者が途中で止めた
	DemoStopped = "stopped"
	//決めた件数を作り終えた
	DemoCompleted = "completed"
	//種類を均等に出す
	DemoEven = "even"
	//障害を多めに出す
	DemoIncident = "incident"
)

// 管理者が始めるデモの1回分。件数と間隔を決めて問い合わせを作る
type DemoRun struct {
	ID string
	//始めた管理者
	StartedBy string
	//作る件数
	TotalCount int
	//次の1件までの間隔。秒
	IntervalSec int
	//均等か障害多めか
	Distribution string
	//実行中、停止、完了のどれか
	Status string
	//すでに作った件数
	GeneratedCount int
	StartedAt      time.Time
	//止めた時刻。まだ動いていればゼロ
	StoppedAt time.Time
}
