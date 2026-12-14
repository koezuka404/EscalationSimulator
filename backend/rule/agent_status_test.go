package rule

import (
	"testing"

	"escalator/entity"
)

func TestCanSetAvailability(t *testing.T) {
	cases := []struct {
		name       string
		actorRole  entity.Role
		actorID    string
		targetID   string
		targetRole entity.Role
		next       entity.AgentAvailability
		want       error
	}{
		{name: "担当者は自分を待機中にできる", actorRole: entity.RoleAgent, actorID: "agent-1", targetID: "agent-1", targetRole: entity.RoleAgent, next: entity.AgentAvailable},
		{name: "担当者は自分を離席にできる", actorRole: entity.RoleAgent, actorID: "agent-1", targetID: "agent-1", targetRole: entity.RoleAgent, next: entity.AgentOffline},
		{name: "管理者は自分の稼働を変えられない", actorRole: entity.RoleAdmin, actorID: "admin-1", targetID: "admin-1", targetRole: entity.RoleAdmin, next: entity.AgentOffline, want: ErrAvailabilityRole},
		{name: "担当者は他人を変えられない", actorRole: entity.RoleAgent, actorID: "agent-1", targetID: "agent-2", targetRole: entity.RoleAgent, next: entity.AgentOffline, want: ErrAvailabilityOthers},
		{name: "管理者は担当者を離席にできる", actorRole: entity.RoleAdmin, actorID: "admin-1", targetID: "agent-1", targetRole: entity.RoleAgent, next: entity.AgentOffline},
		{name: "管理者は担当者を待機中にはできない", actorRole: entity.RoleAdmin, actorID: "admin-1", targetID: "agent-1", targetRole: entity.RoleAgent, next: entity.AgentAvailable, want: ErrAvailabilityOfflineOnly},
		{name: "管理者は申請者の稼働を変えられない", actorRole: entity.RoleAdmin, actorID: "admin-1", targetID: "applicant-1", targetRole: entity.RoleApplicant, next: entity.AgentOffline, want: ErrAvailabilityRole},
		{name: "対応中は指定できない", actorRole: entity.RoleAgent, actorID: "agent-1", targetID: "agent-1", targetRole: entity.RoleAgent, next: "busy", want: ErrInvalidAvailability},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			sameError(t, CanSetAvailability(tc.actorRole, tc.actorID, tc.targetID, tc.targetRole, tc.next), tc.want)
		})
	}
	got, err := ParseAvailability(string(entity.AgentOffline))
	if err != nil || got != entity.AgentOffline {
		t.Fatalf("離席を読めなかった: %q %v", got, err)
	}
	got, err = ParseAvailability(string(entity.AgentAvailable))
	if err != nil || got != entity.AgentAvailable {
		t.Fatalf("待機中を読めなかった: %q %v", got, err)
	}
	_, err = ParseAvailability("busy")
	sameError(t, err, ErrInvalidAvailability)
}
