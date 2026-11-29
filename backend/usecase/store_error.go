package usecase

import (
	"errors"

	"escalator/port"
	"escalator/rule"
)

func asRule(err error) error {
	if err == nil {
		return nil
	}
	for store, outward := range storeRule {
		if errors.Is(err, store) {
			return outward
		}
	}
	return err
}

var storeRule = map[error]error{
	port.ErrNotWaiting:            rule.ErrNotWaiting,
	port.ErrAgentBusy:             rule.ErrAgentBusy,
	port.ErrQueueUnavailable:      rule.ErrQueueUnavailable,
	port.ErrQueueEmpty:            rule.ErrQueueEmpty,
	port.ErrQueueMismatch:         rule.ErrQueueMismatch,
	port.ErrDemoRunning:           rule.ErrDemoRunning,
	port.ErrDemoNotRunning:        rule.ErrDemoNotRunning,
	port.ErrCustomerNotFound:      rule.ErrCustomerNotFound,
	port.ErrEmailTaken:            rule.ErrEmailTaken,
	port.ErrUserNotFound:          rule.ErrUserNotFound,
	port.ErrTicketNotFound:        rule.ErrTicketNotFound,
	port.ErrSeverityClosed:        rule.ErrSeverityClosed,
	port.ErrSeveritySame:          rule.ErrSeveritySame,
	port.ErrWorkNoteClosed:        rule.ErrWorkNoteClosed,
	port.ErrCannotBecomeAvailable: rule.ErrCannotBecomeAvailable,
	port.ErrInvalidRefresh:        rule.ErrInvalidRefresh,
	port.ErrNotInProgress:         rule.ErrNotInProgress,
}
