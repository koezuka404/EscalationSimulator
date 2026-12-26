package websocket

import "context"

// 画面への配信と、他のサーバーからの知らせを始め、停止で画面を切る
// hub.Run は別の流れで動かし、この関数は ctx が終わるまで待つ
// remote が無いときは、このサーバーの画面だけを扱う
// 停止したらつながっている画面を切り、配信を止めてから戻る
func Serve(ctx context.Context, hub *Hub, remote *RemoteNotices) {
	go hub.Run()
	if remote != nil {
		remote.Run(ctx)
	}
	<-ctx.Done()
	hub.Close()
}
