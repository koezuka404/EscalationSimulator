package rule

import "escalator/entity"

// 件数、間隔、出方を確かめる
// 件数は1から50、間隔は1秒から10秒、出方は均等か障害多め
func ValidateDemo(count, intervalSec int, distribution string) error {
	if count < 1 || count > 50 {
		return ErrInvalidDemoCount
	}
	if intervalSec < 1 || intervalSec > 10 {
		return ErrInvalidDemoInterval
	}
	switch distribution {
	case entity.DemoEven, entity.DemoIncident:
		return nil
	default:
		return ErrInvalidDemoDistribution
	}
}
