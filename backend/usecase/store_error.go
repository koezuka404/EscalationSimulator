package usecase

import (
	"errors"

	"escalator/port"
	"escalator/rule"
)

// 保存先が返した失敗を、画面に出す失敗へ置き換える
// 表に無い失敗は、そのまま返す
func asRule(err error) error {
	if err == nil {
		return nil
	}
	for store, outward := range storeRule {
		//包まれた失敗でも、元の種類が同じなら置き換える
		if errors.Is(err, store) {
			return outward
		}
	}
	return err
}

// 保存先の失敗と、画面向けの失敗の対応表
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
