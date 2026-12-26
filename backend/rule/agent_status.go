package rule

import "escalator/entity"

// 待機中か離席かを確かめる
// 対応中はチケットを持った結果なので、画面からは選べない
func ParseAvailability(raw string) (entity.AgentAvailability, error) {
	switch entity.AgentAvailability(raw) {
	case entity.AgentAvailable, entity.AgentOffline:
		return entity.AgentAvailability(raw), nil
	default:
		return "", ErrInvalidAvailability
	}
}

// 稼働を切り替えてよいかを確かめる
func CanSetAvailability(actorRole entity.Role, actorID, targetID string, targetRole entity.Role, next entity.AgentAvailability) error {
	if next != entity.AgentAvailable && next != entity.AgentOffline {
		return ErrInvalidAvailability
	}
	//自分の稼働は、担当者だけが切り替えられる
	if actorID == targetID {
		if actorRole != entity.RoleAgent {
			return ErrAvailabilityRole
		}
		return nil
	}
	//他人の稼働を変えられるのは管理者だけ
	if actorRole != entity.RoleAdmin {
		return ErrAvailabilityOthers
	}
	if targetRole != entity.RoleAgent {
		return ErrAvailabilityRole
	}
	//管理者でも、他人を待機中にはできない。離席だけ
	if next != entity.AgentOffline {
		return ErrAvailabilityOfflineOnly
	}
	return nil
}
