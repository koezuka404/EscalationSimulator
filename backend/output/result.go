package output

import (
	"time"

	"escalator/entity"
)

type LoginResult struct {
	AccessToken  string
	ExpiresAt    time.Time
	RefreshToken string
	CSRFToken    string
	User         entity.User
}

type AgentStatus struct {
	UserID string
	Status entity.AgentAvailability
}

type MyTicket struct {
	ID               string
	Title            string
	Severity         int
	Status           entity.TicketStatus
	CreatedAt        time.Time
	RemainingMinutes int
	Overdue          bool
	OverdueMinutes   int
	AssigneeName     string
}

type SeverityChange struct {
	FromSeverity  int
	ToSeverity    int
	Reason        string
	ChangedByName string
	CreatedAt     time.Time
}

type WorkNote struct {
	ID         string
	Body       string
	AuthorName string
	CreatedAt  time.Time
}

type TicketDetail struct {
	Ticket          entity.Ticket
	CustomerName    string
	Plan            entity.Plan
	AssigneeName    string
	WorkNotes       []WorkNote
	SeverityChanges []SeverityChange
}

type FoundTicket struct {
	ID               string
	Title            string
	Severity         int
	Status           entity.TicketStatus
	CustomerID       string
	CustomerName     string
	Plan             entity.Plan
	AssigneeID       string
	AssigneeName     string
	PriorityScore    int
	CreatedAt        time.Time
	RemainingMinutes int
	Overdue          bool
	OverdueMinutes   int
}

type SavedWorkNote struct {
	ID         string
	TicketID   string
	Body       string
	AuthorName string
	CreatedAt  time.Time
}

type WaitingTicket struct {
	Rank             int
	ID               string
	Title            string
	Severity         int
	Plan             entity.Plan
	WaitMinutes      int
	PriorityScore    int
	RemainingMinutes int
	Overdue          bool
	OverdueMinutes   int
	CustomerName     string
}

type SnapshotAgent struct {
	UserID string
	Name   string
	Status string
}

type QueuePicture struct {
	Tickets []WaitingTicket
	Agents  []SnapshotAgent
}

type Dashboard struct {
	WaitingCount                int
	InProgressCount             int
	AverageHandleMinutes        int
	AverageFirstResponseMinutes int
	OverdueCount                int
	Overdue24hCount             int
	AvailableCount              int
	BusyCount                   int
	OfflineCount                int
}

type Message struct {
	Staff       bool
	Admins      bool
	ApplicantID string
	UserID      string
	Body        []byte
}

//現場の数字の知らせを作る
func DashboardMessage(numbers Dashboard) map[string]any {
	return map[string]any{
		"type":      "dashboard_updated",
		"dashboard": dashboardPayload(numbers),
	}
}

func dashboardPayload(numbers Dashboard) map[string]any {
	return map[string]any{
		"waiting_count":                  numbers.WaitingCount,
		"in_progress_count":              numbers.InProgressCount,
		"average_handle_minutes":         numbers.AverageHandleMinutes,
		"average_first_response_minutes": numbers.AverageFirstResponseMinutes,
		"overdue_count":                  numbers.OverdueCount,
		"overdue_24h_count":              numbers.Overdue24hCount,
		"available_count":                numbers.AvailableCount,
		"busy_count":                     numbers.BusyCount,
		"offline_count":                  numbers.OfflineCount,
	}
}
