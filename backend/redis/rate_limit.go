package redis

import (
	"context"
	"time"

	goredis "github.com/redis/go-redis/v9"
)

// 回数制限の記録を置く Redis のキーの先頭
// このあとに、接続元や利用者など数える単位の名前が続く
const limitKeyPrefix = "limit:"

// 残回数を1つ減らし、受け付けてよいかを返す手順
// キーごとに「今の残り」と「最後に数えた時刻」を持つ
// 時間が経つと残りが戻り、上限を超えては増えない
// 戻り値は 1 なら受け付ける、0 なら今は受け付けない
const takeScript = `
local capacity = tonumber(ARGV[1])
local refill = tonumber(ARGV[2])
local now_ms = tonumber(ARGV[3])
local state = redis.call("HMGET", KEYS[1], "tokens", "ts")
local tokens = tonumber(state[1])
local ts = tonumber(state[2])
if tokens == nil or ts == nil then
	tokens = capacity
	ts = now_ms
end
local elapsed = now_ms - ts
if elapsed < 0 then
	elapsed = 0
end
tokens = math.min(capacity, tokens + (elapsed / 1000) * refill)
local allowed = 0
if tokens >= 1 then
	tokens = tokens - 1
	allowed = 1
end
redis.call("HSET", KEYS[1], "tokens", tostring(tokens), "ts", tostring(now_ms))
local ttl = 120
if refill > 0 then
	ttl = math.ceil(capacity / refill) + 60
end
if ttl < 120 then
	ttl = 120
end
redis.call("EXPIRE", KEYS[1], ttl)
return allowed
`

// 回数制限の保存先への接続を持つ
type Gate struct {
	client *goredis.Client
}

// 回数制限の保存先を、待ち順と同じ接続にする
// Redis への接続を増やさず、待ち順と同じ TicketOrder を使う
func NewGate(order *TicketOrder) *Gate {
	return &Gate{client: order.client}
}

// 残回数を1つ減らし、残っていれば受け付ける
// key は数える単位。capacity は持てる回数の上限。perSecond は1秒あたり戻る回数
// 受け付けてよければ true、今は受け付けなければ false を返す
// 保存先の失敗はエラーとして返す
func (g *Gate) Take(ctx context.Context, key string, capacity int, perSecond float64) (bool, error) {
	//Lua の中で残りを戻してから1つ減らす。複数サーバーから同時に来ても数がずれない
	result, err := g.client.Eval(ctx, takeScript, []string{limitKeyPrefix + key}, capacity, perSecond, time.Now().UnixMilli()).Int()
	if err != nil {
		return false, err
	}
	return result == 1, nil
}
