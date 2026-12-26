package seed

import (
	"context"

	"escalator/entity"
	"escalator/port"
	"escalator/rule"
)

// 顧客が1件も無いときだけ、サンプルの顧客を登録する
// 1件でもあれば、手で入れたデータを残すために何もしない
func SeedCustomersIfEmpty(ctx context.Context, repo port.CustomerRepository) error {
	customers, err := repo.List(ctx)
	if err != nil {
		return err
	}
	if len(customers) > 0 {
		return nil
	}

	samples := []struct {
		name string
		plan entity.Plan
	}{
		{name: "サンプル Free", plan: entity.PlanFree},
		{name: "サンプル Pro", plan: entity.PlanPro},
		{name: "サンプル Enterprise", plan: entity.PlanEnterprise},
	}
	for _, sample := range samples {
		//目標時間はプランごとの初期値を使う
		slaMinutes, err := rule.DefaultSLAMinutes(sample.plan)
		if err != nil {
			return err
		}
		customer, err := rule.NewCustomer(sample.name, sample.plan, slaMinutes)
		if err != nil {
			return err
		}
		if _, err := repo.Save(ctx, customer); err != nil {
			return err
		}
	}
	return nil
}
