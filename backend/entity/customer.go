package entity

// 顧客の契約プラン。待ち順の点数と目標時間の初期値に使う
type Plan string

const (
	PlanFree       Plan = "free"
	PlanPro        Plan = "pro"
	PlanEnterprise Plan = "enterprise"
)

// 問い合わせを出す会社や部署
type Customer struct {
	ID   string
	Name string
	Plan Plan
	//初めて担当が付くまでの目標時間。分
	SLAMinutes int
}
