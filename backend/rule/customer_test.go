package rule

import (
	"strings"
	"testing"

	"escalator/entity"
)

func TestPlanAndSLA(t *testing.T) {
	cases := []struct {
		plan  entity.Plan
		score int
		sla   int
	}{
		{plan: entity.PlanFree, score: 1, sla: 120},
		{plan: entity.PlanPro, score: 2, sla: 60},
		{plan: entity.PlanEnterprise, score: 3, sla: 15},
	}
	for _, tc := range cases {
		score, err := PlanScore(entity.Customer{Plan: tc.plan})
		if err != nil || score != tc.score {
			t.Fatalf("%s の点数が違う: %d %v", tc.plan, score, err)
		}
		sla, err := DefaultSLAMinutes(tc.plan)
		if err != nil || sla != tc.sla {
			t.Fatalf("%s の目標時間が違う: %d %v", tc.plan, sla, err)
		}
	}
	sameError(t, func() error { _, err := PlanScore(entity.Customer{Plan: "internal"}); return err }(), ErrInvalidPlan)
	sameError(t, func() error { _, err := DefaultSLAMinutes("internal"); return err }(), ErrInvalidPlan)
}

func TestNewCustomer(t *testing.T) {
	customer, err := NewCustomer("サンプル", entity.PlanPro, 60)
	if err != nil || customer.Name != "サンプル" || customer.Plan != entity.PlanPro || customer.SLAMinutes != 60 {
		t.Fatalf("顧客が違う: %+v %v", customer, err)
	}
	cases := []struct {
		name string
		plan entity.Plan
		sla  int
		want error
	}{
		{name: "", plan: entity.PlanFree, sla: 120, want: ErrInvalidCustomerName},
		{name: strings.Repeat("あ", 101), plan: entity.PlanFree, sla: 120, want: ErrInvalidCustomerName},
		{name: "サンプル", plan: entity.PlanFree, sla: 0, want: ErrInvalidSLAMinutes},
		{name: "サンプル", plan: entity.PlanFree, sla: 1441, want: ErrInvalidSLAMinutes},
		{name: "サンプル", plan: "internal", sla: 60, want: ErrInvalidPlan},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, err := NewCustomer(tc.name, tc.plan, tc.sla)
			sameError(t, err, tc.want)
		})
	}
}
