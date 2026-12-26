package websocket

// つながった直後に、担当者と管理者の画面へ送る待ち順の全体
// type は画面が種類を見分けるための名前で、ここでは queue_snapshot
type snapshotEvent struct {
	Type    string           `json:"type"`
	Tickets []snapshotTicket `json:"tickets"`
	Agents  []snapshotAgent  `json:"agents"`
}

// 待ち順の画面に出すチケット1件
// 順位、点数、待ち時間、目標時間までの残りを持つ
type snapshotTicket struct {
	Rank             int    `json:"rank"`
	ID               string `json:"id"`
	Title            string `json:"title"`
	Severity         int    `json:"severity"`
	Plan             string `json:"plan"`
	WaitMinutes      int    `json:"wait_minutes"`
	PriorityScore    int    `json:"priority_score"`
	RemainingMinutes int    `json:"remaining_minutes"`
	Overdue          bool   `json:"overdue"`
	OverdueMinutes   int    `json:"overdue_minutes"`
	CustomerName     string `json:"customer_name"`
}

// 待ち順の画面に出す担当者1人
// 今の稼働状態も一緒に送る
type snapshotAgent struct {
	UserID string `json:"user_id"`
	Name   string `json:"name"`
	Status string `json:"status"`
}
