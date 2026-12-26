package redis

import (
	"context"
	"log"
	"time"

	"github.com/google/uuid"
	goredis "github.com/redis/go-redis/v9"
)

// 他のサーバーと知らせをやり取りする窓口
// origin はこの起動ごとの印で、自分が送った知らせを自分で受け取らないために使う
type Bus struct {
	client *goredis.Client
	origin string
}

// 待ち順と同じ接続で、他のサーバーとの知らせの窓口を作る
// 起動のたびに新しい origin を付けるので、再起動後も自分の知らせと見分けられる
func NewBus(order *TicketOrder) *Bus {
	return &Bus{client: order.client, origin: uuid.NewString()}
}

// この起動の印を返す
// 受け取った知らせが自分から出たものかを見るときに使う
func (b *Bus) Origin() string {
	return b.origin
}

// 他のサーバーへ知らせの中身を渡す
// channel は届け先の名前。payload は知らせの中身
// 3秒以内に渡せなければエラーを返す
func (b *Bus) Publish(ctx context.Context, channel string, payload []byte) error {
	pubCtx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	return b.client.Publish(pubCtx, channel, payload).Err()
}

// 他のサーバーからの知らせを受け取る
// channels で指定した名前の知らせが届くたびに on を呼ぶ
// ctx が終わるまで動き続け、途中で購読が切れてもつなぎ直す
func (b *Bus) Listen(ctx context.Context, channels []string, on func(channel string, payload []byte)) {
	for {
		//停止の合図が来ていたら、つなぎ直しをやめる
		if ctx.Err() != nil {
			return
		}
		sub := b.client.Subscribe(ctx, channels...)
		//購読が本当に始まったかを、最初の応答で確かめる
		if _, err := sub.Receive(ctx); err != nil {
			log.Printf("他のサーバーからの知らせを受け始められませんでした: %v", err)
			_ = sub.Close()
			//少し待ってからやり直す。待っているあいだに停止したら終わる
			if !wait(ctx, 3*time.Second) {
				return
			}
			continue
		}
		messages := sub.Channel()
		stopped := false
		for !stopped {
			select {
			case <-ctx.Done():
				_ = sub.Close()
				return
			case message, ok := <-messages:
				//受け取り口が閉じたら、この購読を捨てて外側の繰り返しでつなぎ直す
				if !ok {
					_ = sub.Close()
					stopped = true
					break
				}
				on(message.Channel, []byte(message.Payload))
			}
		}
	}
}

// 指定した時間だけ待つ
// 待ち終われば true、途中で ctx が終われば false を返す
func wait(ctx context.Context, delay time.Duration) bool {
	timer := time.NewTimer(delay)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return false
	case <-timer.C:
		return true
	}
}
