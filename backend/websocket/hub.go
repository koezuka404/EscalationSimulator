package websocket

import (
	"context"
	"encoding/json"
	"errors"
	"log"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/google/uuid"
	"github.com/gorilla/websocket"
	"github.com/labstack/echo/v4"

	"escalator/entity"
	"escalator/httpx"
	"escalator/output"
	"escalator/rule"
	"escalator/scope"
)

// つながっている画面1つ分
// send は、この画面へ送る知らせをためる入れ物
// cutReason が空でなければ、サーバー側から切った理由として記録する
type client struct {
	hub       *Hub
	conn      *websocket.Conn
	send      chan []byte
	id        string
	userID    string
	role      entity.Role
	ip        string
	cutReason string
}

// 画面との接続の開始と終了を残す
type ConnectionRecord interface {
	Save(ctx context.Context, userID, connectionID, eventType, reason, ip string)
}

// 指定した利用者の画面を切る依頼
// done は、切り終わったことを呼び出し側へ知らせる
type closeUserRequest struct {
	userID string
	done   chan struct{}
}

// 画面へ配る知らせ1件
// role が空なら役割では絞らず、message の宛先だけで届ける先を決める
type outbound struct {
	role    entity.Role
	message output.Message
}

// ログイン用トークンから、今の利用者を調べる
type actorLookup interface {
	Execute(ctx context.Context, token string) (entity.User, error)
}

// 今の待ち順と担当者の稼働をまとめる
type queuePicture interface {
	Execute(ctx context.Context) (output.QueuePicture, error)
}

// 現場の数字を集める
type dashboardNumbers interface {
	Collect(ctx context.Context) (output.Dashboard, error)
}

// つながっている画面をまとめて持ち、知らせを配る
// clients の出し入れは Run の中だけで行い、他の流れはチャンネル経由で頼む
// goneSince は、担当者の接続がすべて切れた時刻。離席にするまでの待ちに使う
type Hub struct {
	clients     map[*client]struct{}
	register    chan *client
	unregister  chan *client
	broadcast   chan outbound
	closeUser   chan closeUserRequest
	current     actorLookup
	snapshot    queuePicture
	dashboard   dashboardNumbers
	connections ConnectionRecord
	upgrader    websocket.Upgrader
	mu          sync.Mutex
	goneSince   map[string]time.Time
	stop        chan struct{}
	stopped     chan struct{}
	stopOnce    sync.Once
	saving      sync.WaitGroup
}

// 画面への配信を始める準備をする
// origin は、ブラウザからの接続を許す画面の場所
// Origin が空の接続は、画面以外からの確認用として受け付ける
func NewHub(current actorLookup, snapshot queuePicture, dashboard dashboardNumbers, connections ConnectionRecord, origin string) *Hub {
	hub := &Hub{
		clients:     make(map[*client]struct{}),
		register:    make(chan *client),
		unregister:  make(chan *client),
		broadcast:   make(chan outbound, 32),
		closeUser:   make(chan closeUserRequest),
		current:     current,
		snapshot:    snapshot,
		dashboard:   dashboard,
		connections: connections,
		goneSince:   make(map[string]time.Time),
		stop:        make(chan struct{}),
		stopped:     make(chan struct{}),
	}
	hub.upgrader = websocket.Upgrader{
		ReadBufferSize:  1024,
		WriteBufferSize: 1024,
		CheckOrigin: func(r *http.Request) bool {
			got := r.Header.Get("Origin")
			if got == "" {
				return true
			}
			return got == origin
		},
	}
	return hub
}

// つながっている画面へ知らせを配る
// 接続の追加、切断、配信、利用者ごとの切断を、この1つの流れで順番に処理する
// stop が閉じられると、残っている画面を切って戻る
func (h *Hub) Run() {
	defer close(h.stopped)
	for {
		select {
		case <-h.stop:
			h.dropAll()
			return
		case client := <-h.register:
			h.clients[client] = struct{}{}
			//担当者が戻ってきたら、切れたままの記録を消す
			if client.role == entity.RoleAgent {
				h.ForgetGone(client.userID)
			}
			h.record(client, entity.ConnectionOpened, "画面につながりました")
		case client := <-h.unregister:
			h.removeClient(client)
		case item := <-h.broadcast:
			for client := range h.clients {
				//他のサーバーから来た知らせは、そのチャンネルの役割だけに届ける
				if item.role != "" && client.role != item.role {
					continue
				}
				if !client.wants(item.message) {
					continue
				}
				select {
				case client.send <- item.message.Body:
				default:
					//送り先がいっぱいなら、その画面だけ切る。他の画面への配信は続ける
					client.cutReason = "画面への知らせを届けられなかったため、接続を切りました"
					h.removeClient(client)
					log.Printf("画面への知らせを届けられなかったため、接続を切りました。user_id=%s", client.userID)
				}
			}
		case request := <-h.closeUser:
			h.dropUser(request.userID)
			close(request.done)
		}
	}
}

// つながっている画面を切り、配信を止める
// stop は1回だけ閉じる。配信が終わり、接続の記録の保存が終わるまで待つ
func (h *Hub) Close() {
	h.stopOnce.Do(func() { close(h.stop) })
	<-h.stopped
	h.saving.Wait()
}

// 指定した利用者の画面の接続を切る
// userID が空なら何もしない
// 配信がすでに止まっていれば、依頼せずに戻る
func (h *Hub) CloseUser(userID string) {
	if userID == "" {
		return
	}
	done := make(chan struct{})
	select {
	case h.closeUser <- closeUserRequest{userID: userID, done: done}:
		select {
		case <-done:
		case <-h.stopped:
		}
	case <-h.stopped:
	}
}

// つながっている画面をすべて切る
func (h *Hub) dropAll() {
	for client := range h.clients {
		client.cutReason = "画面の接続を切りました"
		h.removeClient(client)
	}
}

// 指定した利用者の画面だけ切る
func (h *Hub) dropUser(userID string) {
	for client := range h.clients {
		if client.userID != userID {
			continue
		}
		client.cutReason = "画面の接続を切りました"
		h.removeClient(client)
	}
}

// 保存が済んだあとの知らせを、つながっている画面へ届ける
func (h *Hub) Send(message output.Message) {
	h.enqueue(outbound{message: message})
}

// 他のサーバーから来た知らせを、指定した役割の画面へ届ける
func (h *Hub) deliver(role entity.Role, message output.Message) {
	h.enqueue(outbound{role: role, message: message})
}

// 知らせを配信の列へ入れる
// 列がいっぱいなら待たずに捨て、記録だけ残す
func (h *Hub) enqueue(item outbound) {
	select {
	case h.broadcast <- item:
	default:
		log.Printf("画面への知らせを届けられませんでした")
	}
}

// 一覧から外し、送り口を閉じ、接続の終わりを記録する
// すでに外してあれば何もしない
// 担当者の接続がすべて切れたときは、切れた時刻を残す
func (h *Hub) removeClient(client *client) {
	if _, ok := h.clients[client]; !ok {
		return
	}
	delete(h.clients, client)
	close(client.send)
	eventType := entity.ConnectionClosed
	reason := "画面の接続が切れました"
	if client.cutReason != "" {
		eventType = entity.ConnectionForcedOff
		reason = client.cutReason
	}
	h.record(client, eventType, reason)
	if client.role != entity.RoleAgent || h.agentConnected(client.userID) {
		return
	}
	h.markGone(client.userID)
}

// 接続の開始や終了を、別の流れで保存する
// 配信の処理を、保存の待ちで止めないため
func (h *Hub) record(client *client, eventType, reason string) {
	if h.connections == nil || client == nil {
		return
	}
	userID, connectionID, ip := client.userID, client.id, client.ip
	h.saving.Add(1)
	go func() {
		defer h.saving.Done()
		ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		defer cancel()
		h.connections.Save(ctx, userID, connectionID, eventType, reason, ip)
	}()
}

// その担当者の画面が、まだ1つでもつながっているかを返す
func (h *Hub) agentConnected(userID string) bool {
	for client := range h.clients {
		if client.role == entity.RoleAgent && client.userID == userID {
			return true
		}
	}
	return false
}

// 担当者の接続がすべて切れた時刻を残す
// すでに残してあれば、最初に切れた時刻のままにする
func (h *Hub) markGone(userID string) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if _, ok := h.goneSince[userID]; ok {
		return
	}
	h.goneSince[userID] = time.Now()
}

// 接続が切れたまま、指定時刻まで戻っていない担当者を返す
// before 以前に切れた担当者の ID を返す。いなければ空の一覧を返す
func (h *Hub) AgentsGoneSince(before time.Time) []string {
	h.mu.Lock()
	defer h.mu.Unlock()
	ids := make([]string, 0)
	for id, at := range h.goneSince {
		if !at.After(before) {
			ids = append(ids, id)
		}
	}
	return ids
}

// 担当者の接続が、まだすべて切れたままかを返す
// goneSince に残っていれば true
func (h *Hub) StillGone(userID string) bool {
	h.mu.Lock()
	defer h.mu.Unlock()
	_, ok := h.goneSince[userID]
	return ok
}

// 担当者が戻った、または離席にしたあと、切れた記録を消す
func (h *Hub) ForgetGone(userID string) {
	h.mu.Lock()
	defer h.mu.Unlock()
	delete(h.goneSince, userID)
}

// この画面が、その知らせを受け取るかを返す
// UserID がある知らせは、その利用者の画面だけが受け取る
// それ以外は、管理者向け、担当者と管理者向け、申請者個人向けの順に見る
func (c *client) wants(message output.Message) bool {
	if message.UserID != "" {
		return c.userID == message.UserID
	}
	if message.Admins && c.role == entity.RoleAdmin {
		return true
	}
	if message.Staff && (c.role == entity.RoleAgent || c.role == entity.RoleAdmin) {
		return true
	}
	return message.ApplicantID != "" && c.role == entity.RoleApplicant && c.userID == message.ApplicantID
}

// ログインを確かめて接続し、担当者と管理者には今の待ち順と稼働を送る
// トークンが無い、またはログインしていないときは 401 を返す
// つながったあとは、読み取りが終わるまでこの処理は戻らない
func (h *Hub) Serve(c echo.Context) error {
	token := accessToken(c)
	if token == "" {
		return c.JSON(http.StatusUnauthorized, map[string]string{"message": rule.ErrUnauthenticated.Error()})
	}
	actor, err := h.current.Execute(c.Request().Context(), token)
	if err != nil {
		if errors.Is(err, rule.ErrUnauthenticated) {
			return c.JSON(http.StatusUnauthorized, map[string]string{"message": err.Error()})
		}
		return c.JSON(http.StatusInternalServerError, map[string]string{"message": "ログインを確認できませんでした。しばらくしてから、もう一度試してください"})
	}
	conn, err := h.upgrader.Upgrade(c.Response(), c.Request(), nil)
	if err != nil {
		return err
	}
	person := &client{
		hub:    h,
		conn:   conn,
		send:   make(chan []byte, 16),
		id:     uuid.NewString(),
		userID: actor.ID,
		role:   actor.Role,
		ip:     scope.ClientIP(c.Request().Context()),
	}
	//担当者と管理者は、つながった直後に今の待ち順を画面へ出す
	if actor.Role == entity.RoleAgent || actor.Role == entity.RoleAdmin {
		if err := h.writeSnapshot(c.Request().Context(), conn); err != nil {
			log.Printf("画面への最初の待ち順を送れませんでした: %v", err)
			conn.Close()
			return nil
		}
	}
	//管理者には、現場の数字も最初に送る
	if actor.Role == entity.RoleAdmin {
		if err := h.writeDashboard(c.Request().Context(), conn); err != nil {
			log.Printf("画面への最初の現場の数字を送れませんでした: %v", err)
			conn.Close()
			return nil
		}
	}
	select {
	case h.register <- person:
	case <-h.stopped:
		conn.Close()
		return nil
	}
	go person.write()
	person.read()
	return nil
}

// 接続に使うログイン用トークンを取り出す
// ブラウザの WebSocket はヘッダーを付けにくいので、先に問い合わせの token を見る
// 無ければ Authorization ヘッダーから取り出す
func accessToken(c echo.Context) string {
	if token := strings.TrimSpace(c.QueryParam("token")); token != "" {
		return token
	}
	return httpx.BearerToken(c.Request().Header.Get("Authorization"))
}

// つながった直後の待ち順を、この接続へ直接送る
// 待ち順を用意できなかったときは、接続は続けて nil を返す
// JSON にできない、または送れないときはエラーを返す
func (h *Hub) writeSnapshot(ctx context.Context, conn *websocket.Conn) error {
	picture, err := h.snapshot.Execute(ctx)
	if err != nil {
		log.Printf("画面への最初の待ち順を用意できませんでした: %v", err)
		return nil
	}
	tickets := make([]snapshotTicket, 0, len(picture.Tickets))
	for _, ticket := range picture.Tickets {
		tickets = append(tickets, snapshotTicket{
			Rank:             ticket.Rank,
			ID:               ticket.ID,
			Title:            ticket.Title,
			Severity:         ticket.Severity,
			Plan:             string(ticket.Plan),
			WaitMinutes:      ticket.WaitMinutes,
			PriorityScore:    ticket.PriorityScore,
			RemainingMinutes: ticket.RemainingMinutes,
			Overdue:          ticket.Overdue,
			OverdueMinutes:   ticket.OverdueMinutes,
			CustomerName:     ticket.CustomerName,
		})
	}
	agents := make([]snapshotAgent, 0, len(picture.Agents))
	for _, agent := range picture.Agents {
		agents = append(agents, snapshotAgent{UserID: agent.UserID, Name: agent.Name, Status: agent.Status})
	}
	body, err := json.Marshal(snapshotEvent{Type: "queue_snapshot", Tickets: tickets, Agents: agents})
	if err != nil {
		return err
	}
	if err := conn.SetWriteDeadline(time.Now().Add(10 * time.Second)); err != nil {
		return err
	}
	return conn.WriteMessage(websocket.TextMessage, body)
}

// つながった直後の現場の数字を、この接続へ直接送る
// 数字を用意できなかったときは、接続は続けて nil を返す
func (h *Hub) writeDashboard(ctx context.Context, conn *websocket.Conn) error {
	numbers, err := h.dashboard.Collect(ctx)
	if err != nil {
		log.Printf("画面への最初の現場の数字を用意できませんでした: %v", err)
		return nil
	}
	body, err := json.Marshal(output.DashboardMessage(numbers))
	if err != nil {
		return err
	}
	if err := conn.SetWriteDeadline(time.Now().Add(10 * time.Second)); err != nil {
		return err
	}
	return conn.WriteMessage(websocket.TextMessage, body)
}

// 画面からの受信を待ち、切れたら一覧から外す
// 画面からの本文は使わない。届いたことだけを、接続が生きている印にする
// 60秒以内に返事が無ければ、切れたものとして終わる
func (c *client) read() {
	defer func() {
		select {
		case c.hub.unregister <- c:
		case <-c.hub.stopped:
		}
		c.conn.Close()
	}()
	c.conn.SetReadLimit(512)
	_ = c.conn.SetReadDeadline(time.Now().Add(60 * time.Second))
	c.conn.SetPongHandler(func(string) error {
		return c.conn.SetReadDeadline(time.Now().Add(60 * time.Second))
	})
	for {
		if _, _, err := c.conn.ReadMessage(); err != nil {
			return
		}
	}
}

// 知らせを画面へ送り、定期的に生存確認を出す
// send が閉じられたら終わる
// 30秒ごとに Ping を送り、画面がまだつながっているかを確かめる
func (c *client) write() {
	ticker := time.NewTicker(30 * time.Second)
	defer func() {
		ticker.Stop()
		c.conn.Close()
	}()
	for {
		select {
		case body, ok := <-c.send:
			if !ok {
				return
			}
			_ = c.conn.SetWriteDeadline(time.Now().Add(10 * time.Second))
			if err := c.conn.WriteMessage(websocket.TextMessage, body); err != nil {
				return
			}
		case <-ticker.C:
			_ = c.conn.SetWriteDeadline(time.Now().Add(10 * time.Second))
			if err := c.conn.WriteMessage(websocket.PingMessage, nil); err != nil {
				return
			}
		}
	}
}
