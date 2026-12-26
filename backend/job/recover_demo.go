package job

import "context"

// 前回の起動で残ったデモを止める処理
type demoRecovery interface {
	Recover(ctx context.Context) error
}

// 前回の起動で残ったデモを止める
// 起動の最初に1回だけ呼ぶ。止められなければエラーを返す
func RecoverDemo(ctx context.Context, demo demoRecovery) error {
	return demo.Recover(ctx)
}
