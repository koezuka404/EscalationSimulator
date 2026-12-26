package entity

// 担当者の稼働。画面の「待機中」「対応中」「離席」に対応する
type AgentAvailability string

const (
	//次のチケットを引き取れる
	AgentAvailable AgentAvailability = "available"
	//いまチケットを担当している。自分では切り替えられない
	AgentBusy AgentAvailability = "busy"
	//席を外している。待ち順には入らない
	AgentOffline AgentAvailability = "offline"
)
