package port

import "errors"

var (
	ErrNotWaiting            = errors.New("not waiting")
	ErrAgentBusy             = errors.New("agent busy")
	ErrQueueUnavailable      = errors.New("queue unavailable")
	ErrQueueEmpty            = errors.New("queue empty")
	ErrQueueMismatch         = errors.New("queue mismatch")
	ErrDemoRunning           = errors.New("demo running")
	ErrDemoNotRunning        = errors.New("demo not running")
	ErrCustomerNotFound      = errors.New("customer not found")
	ErrEmailTaken            = errors.New("email taken")
	ErrUserNotFound          = errors.New("user not found")
	ErrTicketNotFound        = errors.New("ticket not found")
	ErrSeverityClosed        = errors.New("severity closed")
	ErrSeveritySame          = errors.New("severity same")
	ErrWorkNoteClosed        = errors.New("work note closed")
	ErrCannotBecomeAvailable = errors.New("cannot become available")
	ErrInvalidRefresh        = errors.New("invalid refresh")
	ErrNotInProgress         = errors.New("not in progress")
)
