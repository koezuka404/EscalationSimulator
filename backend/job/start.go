package job

import (
	"context"
	"fmt"
	"sync"
)

// 前回のデモを止め、定期処理を始める
// 先に RecoverDemo を呼び、前回の起動で残ったデモを止めた状態にする
// そのあと、点数のやり直しと、接続が切れた担当者の確認を別々の流れで始める
// 戻り値の関数を呼ぶと、2つの定期処理が終わるまで待つ
// デモを止められなかったときは定期処理を始めず、エラーを返す
func Start(ctx context.Context, demo demoRecovery, recalc *RecalcPriority, release *ReleaseDisconnectedAgent) (func(), error) {
	if err := RecoverDemo(ctx, demo); err != nil {
		return nil, fmt.Errorf("前回のデモを止めた状態にできませんでした: %w", err)
	}
	var group sync.WaitGroup
	group.Add(2)
	go func() {
		defer group.Done()
		recalc.Run(ctx)
	}()
	go func() {
		defer group.Done()
		release.Run(ctx)
	}()
	return group.Wait, nil
}
