package websocket

import (
	"context"
	"encoding/json"
	"log"
	"strings"

	"escalator/entity"
	"escalator/output"
)

// 他のサーバーへ渡す知らせの入れ物
// origin は送ったサーバーの印。受け取った側は自分の印と同じなら捨てる
type envelope struct {
	Origin      string          `json:"origin"`
	Staff       bool            `json:"staff"`
	Admins      bool            `json:"admins"`
	ApplicantID string          `json:"applicant_id"`
	UserID      string          `json:"user_id"`
	Body        json.RawMessage `json:"body"`
}

// 他のサーバーと知らせをやり取りするために必要な操作
type NoticeBus interface {
	Origin() string
	Publish(ctx context.Context, channel string, payload []byte) error
	Listen(ctx context.Context, channels []string, on func(channel string, payload []byte))
}

// このサーバーの画面と、他のサーバーの画面の両方へ知らせを届ける
// prefix は Redis のチャンネル名の先頭。空なら他のサーバーへは渡さない
type RemoteNotices struct {
	hub    *Hub
	bus    NoticeBus
	prefix string
}

// 他のサーバーとの知らせの受け渡しを用意する
// prefix の前後の空白を削り、末尾に : が無ければ足す
// こうすると "escalator:notify" と "escalator:notify:" が同じチャンネル名になる
func NewRemoteNotices(hub *Hub, bus NoticeBus, prefix string) *RemoteNotices {
	prefix = strings.TrimSpace(prefix)
	if prefix != "" && !strings.HasSuffix(prefix, ":") {
		prefix += ":"
	}
	return &RemoteNotices{hub: hub, bus: bus, prefix: prefix}
}

// このサーバーの画面へ届け、他のサーバーへも渡す
// まずこのサーバーにつながっている画面へ送り、そのあと Redis 経由で他へ渡す
// bus が無い、または prefix が空なら、このサーバーの画面だけで終わる
func (r *RemoteNotices) Send(message output.Message) {
	r.hub.Send(message)
	if r.bus == nil || r.prefix == "" {
		return
	}
	payload, err := json.Marshal(envelope{
		Origin:      r.bus.Origin(),
		Staff:       message.Staff,
		Admins:      message.Admins,
		ApplicantID: message.ApplicantID,
		UserID:      message.UserID,
		Body:        message.Body,
	})
	if err != nil {
		log.Printf("他のサーバーへ渡す知らせを作れませんでした: %v", err)
		return
	}
	//届け先の役割ごとにチャンネルを分けて渡す
	for _, channel := range noticeChannels(r.prefix, message) {
		if err := r.bus.Publish(context.Background(), channel, payload); err != nil {
			log.Printf("他のサーバーへ知らせを渡せませんでした: %v", err)
		}
	}
}

// 他のサーバーの知らせを、このサーバーの画面へ届ける
// 申請者、担当者、管理者の3つのチャンネルを購読する
// bus が無い、または prefix が空なら何もしない
func (r *RemoteNotices) Run(ctx context.Context) {
	if r.bus == nil || r.prefix == "" {
		return
	}
	channels := []string{r.prefix + "applicant", r.prefix + "agent", r.prefix + "admin"}
	r.bus.Listen(ctx, channels, func(channel string, payload []byte) {
		var received envelope
		if err := json.Unmarshal(payload, &received); err != nil {
			log.Printf("他のサーバーからの知らせを読めませんでした: %v", err)
			return
		}
		//自分が送った知らせは、すでにこのサーバーの画面へ届けてある
		if received.Origin == r.bus.Origin() {
			return
		}
		role, ok := roleFromChannel(r.prefix, channel)
		if !ok {
			return
		}
		r.hub.deliver(role, output.Message{
			Staff:       received.Staff,
			Admins:      received.Admins,
			ApplicantID: received.ApplicantID,
			UserID:      received.UserID,
			Body:        received.Body,
		})
	})
}

// 知らせの宛先から、渡すチャンネルの一覧を作る
// 同じ役割が何度も出ても、チャンネルは1回だけ入れる
func noticeChannels(prefix string, message output.Message) []string {
	seen := map[string]struct{}{}
	add := func(role string) {
		if role == "" {
			return
		}
		seen[prefix+role] = struct{}{}
	}
	//特定の利用者へ送る知らせは、その人がどの役割でつながっていても届くようにする
	if message.UserID != "" {
		add("applicant")
		add("agent")
		add("admin")
	}
	if message.Staff {
		add("agent")
		add("admin")
	}
	if message.Admins {
		add("admin")
	}
	if message.ApplicantID != "" {
		add("applicant")
	}
	channels := make([]string, 0, len(seen))
	for channel := range seen {
		channels = append(channels, channel)
	}
	return channels
}

// チャンネル名から、届け先の役割を取り出す
// 申請者、担当者、管理者以外なら false を返す
func roleFromChannel(prefix, channel string) (entity.Role, bool) {
	role := strings.TrimPrefix(channel, prefix)
	switch entity.Role(role) {
	case entity.RoleApplicant, entity.RoleAgent, entity.RoleAdmin:
		return entity.Role(role), true
	default:
		return "", false
	}
}
