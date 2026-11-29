package redis

import (
	"context"
	"fmt"
	"math"
	"time"

	"github.com/google/uuid"
	goredis "github.com/redis/go-redis/v9"
)

const ticketQueueKey = "queue:tickets"

const unlockScript = `
if redis.call("get", KEYS[1]) == ARGV[1] then
	return redis.call("del", KEYS[1])
else
	return 0
end`

const replaceQueueScript = `
redis.call("DEL", KEYS[1])
local i = 1
while i < #ARGV do
	redis.call("ZADD", KEYS[1], ARGV[i], ARGV[i + 1])
	i = i + 2
end
return 0
`

type TicketOrder struct {
	client *goredis.Client
}

//待ち順の保存先へつなぐ
func Open(rawURL string) (*TicketOrder, error) {
	opt, err := goredis.ParseURL(rawURL)
	if err != nil {
		return nil, fmt.Errorf("待ち順の保存先に接続できませんでした: %w", err)
	}
	client := goredis.NewClient(opt)
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	if err := client.Ping(ctx).Err(); err != nil {
		_ = client.Close()
		return nil, fmt.Errorf("待ち順の保存先に接続できませんでした: %w", err)
	}
	return &TicketOrder{client: client}, nil
}

func (o *TicketOrder) Close() error {
	return o.client.Close()
}

//待ち順の保存先が応答するか確かめる
func (o *TicketOrder) Ping(ctx context.Context) error {
	return o.client.Ping(ctx).Err()
}

//チケットのIDと点数を待ち順へ載せる
func (o *TicketOrder) Enqueue(ctx context.Context, ticketID string, score int) error {
	return o.client.ZAdd(ctx, ticketQueueKey, goredis.Z{
		Score:  float64(score),
		Member: ticketID,
	}).Err()
}

//点数がいちばん高い1件を取り待ち順から消す
func (o *TicketOrder) PopMax(ctx context.Context) (string, int, bool, error) {
	values, err := o.client.ZPopMax(ctx, ticketQueueKey, 1).Result()
	if err == goredis.Nil {
		return "", 0, false, nil
	}
	if err != nil {
		return "", 0, false, err
	}
	if len(values) == 0 {
		return "", 0, false, nil
	}
	id, ok := values[0].Member.(string)
	if !ok || id == "" {
		return "", 0, false, goredis.Nil
	}
	return id, int(math.Round(values[0].Score)), true, nil
}

//待ち順からチケットを外す
func (o *TicketOrder) Remove(ctx context.Context, ticketID string) error {
	return o.client.ZRem(ctx, ticketQueueKey, ticketID).Err()
}

//待ち順を空にして、渡されたチケットだけを載せる
func (o *TicketOrder) Replace(ctx context.Context, ticketIDs []string, scores []int) error {
	if len(ticketIDs) != len(scores) {
		return fmt.Errorf("待ち順に載せる件数と点数が合いません")
	}
	args := make([]any, 0, len(ticketIDs)*2)
	for i, ticketID := range ticketIDs {
		args = append(args, scores[i], ticketID)
	}
	return o.client.Eval(ctx, replaceQueueScript, []string{ticketQueueKey}, args...).Err()
}

//一定時間だけロックを取る取れなければ何もしない
func (o *TicketOrder) TryLock(ctx context.Context, key string, ttl time.Duration) (string, bool, error) {
	token := uuid.NewString()
	ok, err := o.client.SetNX(ctx, key, token, ttl).Result()
	if err != nil {
		return "", false, err
	}
	if !ok {
		return "", false, nil
	}
	return token, true, nil
}

//自分のロックだけ外す
func (o *TicketOrder) Unlock(ctx context.Context, key, token string) error {
	return o.client.Eval(ctx, unlockScript, []string{key}, token).Err()
}
