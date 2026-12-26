package redis

import (
	"context"
	"fmt"
	"math"
	"time"

	"github.com/google/uuid"
	goredis "github.com/redis/go-redis/v9"
)

// 待ち順を置く Redis のキー
// 中身は点数つきの集合で、点数が高いチケットほど先に取り出される
const ticketQueueKey = "queue:tickets"

// ロックを外すときに Redis へ渡す手順
// キーの値が自分の合言葉と同じときだけ消す
// 期限切れのあと別の処理が同じキーを取っていても、他人のロックは消さない
const unlockScript = `
if redis.call("get", KEYS[1]) == ARGV[1] then
	return redis.call("del", KEYS[1])
else
	return 0
end`

// 待ち順を空にしてから、渡されたチケットを載せ直す手順
// 削除と載せ直しを1回の処理にまとめるので、途中の空の待ち順を他から見られない
// ARGV は「点数、チケットID、点数、チケットID...」の順で渡す
const replaceQueueScript = `
redis.call("DEL", KEYS[1])
local i = 1
while i < #ARGV do
	redis.call("ZADD", KEYS[1], ARGV[i], ARGV[i + 1])
	i = i + 2
end
return 0
`

// 待ち順の保存先への接続を持つ
type TicketOrder struct {
	client *goredis.Client
}

// 待ち順の保存先へつなぐ
// rawURL は Redis の接続先。つながったら TicketOrder を返す
// URL が読めない、または3秒以内に応答がないときはエラーを返す
func Open(rawURL string) (*TicketOrder, error) {
	opt, err := goredis.ParseURL(rawURL)
	if err != nil {
		return nil, fmt.Errorf("待ち順の保存先に接続できませんでした: %w", err)
	}
	client := goredis.NewClient(opt)
	//応答確認が長引かないよう、3秒で打ち切る
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	if err := client.Ping(ctx).Err(); err != nil {
		//つながらなかった接続は残さない
		_ = client.Close()
		return nil, fmt.Errorf("待ち順の保存先に接続できませんでした: %w", err)
	}
	return &TicketOrder{client: client}, nil
}

// 待ち順の保存先との接続を閉じる
// アプリを止めるときに呼ぶ
func (o *TicketOrder) Close() error {
	return o.client.Close()
}

// 待ち順の保存先が応答するか確かめる
// 健康診断などで使う。応答すれば nil、応答しなければエラーを返す
func (o *TicketOrder) Ping(ctx context.Context) error {
	return o.client.Ping(ctx).Err()
}

// チケットのIDと点数を待ち順へ載せる
// 同じチケットがすでにあれば、点数だけ新しい値に差し替える
func (o *TicketOrder) Enqueue(ctx context.Context, ticketID string, score int) error {
	return o.client.ZAdd(ctx, ticketQueueKey, goredis.Z{
		Score:  float64(score),
		Member: ticketID,
	}).Err()
}

// 点数がいちばん高い1件を取り待ち順から消す
// 取れたときはチケットID、点数、true、nil を返す
// 待ち順が空のときは空文字、0、false、nil を返す
// 保存先の失敗はエラーとして返す
func (o *TicketOrder) PopMax(ctx context.Context) (string, int, bool, error) {
	values, err := o.client.ZPopMax(ctx, ticketQueueKey, 1).Result()
	//キーが無いときは Redis が Nil を返す。待ち順が空なのと同じ扱いにする
	if err == goredis.Nil {
		return "", 0, false, nil
	}
	if err != nil {
		return "", 0, false, err
	}
	//取り出せる件が無かったときも、空と同じ
	if len(values) == 0 {
		return "", 0, false, nil
	}
	id, ok := values[0].Member.(string)
	//ID が文字列でない、または空なら、待ち順の中身が壊れている
	if !ok || id == "" {
		return "", 0, false, goredis.Nil
	}
	//Redis の点数は小数なので、いちばん近い整数に戻して返す
	return id, int(math.Round(values[0].Score)), true, nil
}

// 待ち順からチケットを外す
// 対応中になった、閉じた、などのときに呼ぶ。無くてもエラーにはしない
func (o *TicketOrder) Remove(ctx context.Context, ticketID string) error {
	return o.client.ZRem(ctx, ticketQueueKey, ticketID).Err()
}

// 待ち順を空にして、渡されたチケットだけを載せる
// ticketIDs と scores は同じ位置どうしが1件分
// 件数が違うときは載せ替えず、エラーを返す
func (o *TicketOrder) Replace(ctx context.Context, ticketIDs []string, scores []int) error {
	if len(ticketIDs) != len(scores) {
		return fmt.Errorf("待ち順に載せる件数と点数が合いません")
	}
	//Lua へ渡すため、点数とチケットIDを交互に並べる
	args := make([]any, 0, len(ticketIDs)*2)
	for i, ticketID := range ticketIDs {
		args = append(args, scores[i], ticketID)
	}
	return o.client.Eval(ctx, replaceQueueScript, []string{ticketQueueKey}, args...).Err()
}

// 一定時間だけロックを取る取れなければ何もしない
// 取れたときは合言葉、true、nil を返す。Unlock に同じ合言葉を渡す
// すでに他が持っているときは空文字、false、nil を返す
// ttl が過ぎるとロックは自動で外れるので、処理が止まっても永久には残らない
func (o *TicketOrder) TryLock(ctx context.Context, key string, ttl time.Duration) (string, bool, error) {
	//自分のロックだと後で見分けるための合言葉
	token := uuid.NewString()
	//キーがまだ無いときだけ書き込む。すでにあれば取れない
	ok, err := o.client.SetNX(ctx, key, token, ttl).Result()
	if err != nil {
		return "", false, err
	}
	if !ok {
		return "", false, nil
	}
	return token, true, nil
}

// 自分のロックだけ外す
// key と token が、取ったときの組と一致するときだけ消す
func (o *TicketOrder) Unlock(ctx context.Context, key, token string) error {
	return o.client.Eval(ctx, unlockScript, []string{key}, token).Err()
}
