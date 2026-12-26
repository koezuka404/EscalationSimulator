package rule

import "time"

// 待ち時間を点数に足す上限。これ以上待っても、待ち時間の点は増えない
const waitMinutesCap = 99

// 緊急度、プラン、超過、待ち時間から点数を返す
// 大きいほど待ち順で先になる
// 並びは、緊急度、目標時間を過ぎたか、プラン、待ち時間の順で効く
func PriorityScore(severity, planScore int, createdAt, now time.Time, slaMinutes int, assigned bool) (int, error) {
	if severity < 1 || severity > 4 {
		return 0, ErrInvalidSeverity
	}
	if planScore < 1 || planScore > 3 {
		return 0, ErrInvalidPlanScore
	}
	if slaMinutes < 1 {
		return 0, ErrInvalidSLAMinutes
	}
	waited := elapsedMinutes(createdAt, now)
	overdue := 0
	//担当が付く前に目標時間を過ぎたら、超過として点数を上げる
	if !assigned && waited >= slaMinutes {
		overdue = 1
	}
	if waited > waitMinutesCap {
		waited = waitMinutesCap
	}
	return severity*1_000_000 + overdue*10_000 + planScore*100 + waited, nil
}

// 点数が同じとき、作った時刻が早い方を先にする
// 時刻も同じなら、番号の小さい方を先にする
func SameScoreFirst(createdA time.Time, idA string, createdB time.Time, idB string) bool {
	if createdA.Before(createdB) {
		return true
	}
	if createdB.Before(createdA) {
		return false
	}
	return idA < idB
}

// 点数が高い方を先にし、同じ点数は作った時刻が早い方を先にする
// AをBより先にするなら true
func WaitingFirst(scoreA int, createdA time.Time, idA string, scoreB int, createdB time.Time, idB string) bool {
	if scoreA != scoreB {
		return scoreA > scoreB
	}
	return SameScoreFirst(createdA, idA, createdB, idB)
}

// 待ち時間と、約束時間までの残り、超過を返す
// 担当が付いたあとは、超過としては扱わない
func SLAProgress(createdAt, now time.Time, slaMinutes int, assigned bool) (waited, remaining, overdueMinutes int, overdue bool) {
	waited = elapsedMinutes(createdAt, now)
	if slaMinutes < 1 {
		return waited, 0, 0, false
	}
	if !assigned && waited >= slaMinutes {
		return waited, 0, waited - slaMinutes, true
	}
	return waited, slaMinutes - waited, 0, false
}

// 作ってから今までの分数。まだ作った時刻になっていなければ0
func elapsedMinutes(createdAt, now time.Time) int {
	if !now.After(createdAt) {
		return 0
	}
	return int(now.Sub(createdAt).Minutes())
}
