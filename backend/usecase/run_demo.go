package usecase

import (
	"context"
	"errors"
	"fmt"
	"log"
	"math/rand/v2"
	"sync"
	"time"

	"escalator/entity"
	"escalator/port"
	"escalator/rule"
	"escalator/scope"
)

// 管理者がデモを始め、間隔をあけて問い合わせを作る操作
type RunDemo struct {
	users     port.UserRepository
	customers port.CustomerRepository
	demos     port.DemoRepository
	create    *CreateTicket
	notices   Notifier
	audit     *AuditLog
	mu        sync.Mutex
	cancels   map[string]context.CancelFunc
}

// デモの開始と停止に必要な保存先と、起票の操作を渡して作る
func NewRunDemo(users port.UserRepository, customers port.CustomerRepository, demos port.DemoRepository, create *CreateTicket, notices Notifier, audit *AuditLog) *RunDemo {
	return &RunDemo{
		users:     users,
		customers: customers,
		demos:     demos,
		create:    create,
		notices:   notices,
		audit:     audit,
		cancels:   make(map[string]context.CancelFunc),
	}
}

// 前回の起動で残った実行中のデモを止める
func (d *RunDemo) Recover(ctx context.Context) error {
	return d.demos.CloseInterrupted(ctx, time.Now())
}

// 管理者がデモを始め、間隔をあけて通常の起票と同じ道で問い合わせを作る
// 成功したときは、始めたデモの記録を返す。問い合わせ作りは裏で続く
func (d *RunDemo) Start(ctx context.Context, authorization string, count, intervalSec int, distribution string) (entity.DemoRun, error) {
	actor, err := d.create.current.Execute(ctx, authorization)
	if err != nil {
		return entity.DemoRun{}, asRule(err)
	}
	//デモを始められるのは管理者だけ
	if actor.Role != entity.RoleAdmin {
		return entity.DemoRun{}, rule.ErrForbidden
	}
	if err := rule.ValidateDemo(count, intervalSec, distribution); err != nil {
		return entity.DemoRun{}, asRule(err)
	}
	applicants, err := d.users.ListApplicants(ctx)
	if err != nil {
		return entity.DemoRun{}, asRule(err)
	}
	customers, err := d.customers.List(ctx)
	if err != nil {
		return entity.DemoRun{}, asRule(err)
	}
	grouped := applicantsByCustomer(applicants)
	eligible := eligibleCustomers(customers, grouped)
	//申請者が結びついていない顧客だけでは、起票できない
	if len(eligible) == 0 {
		return entity.DemoRun{}, rule.ErrDemoNeedsApplicant
	}
	run, err := d.demos.Start(ctx, entity.DemoRun{
		StartedBy:    actor.ID,
		TotalCount:   count,
		IntervalSec:  intervalSec,
		Distribution: distribution,
		StartedAt:    time.Now(),
	})
	if err != nil {
		return entity.DemoRun{}, asRule(err)
	}
	//画面の操作が終わってもデモは続けるので、プロセスの生存期間で止める
	loopCtx, cancel := context.WithCancel(scope.Process(ctx))
	d.track(run.ID, cancel)
	go d.generate(loopCtx, cancel, run, eligible, grouped)
	d.audit.Record(ctx, actor.ID, entity.AuditDemoStarted, "demo", run.ID, "デモを開始しました")
	return run, nil
}

// 実行中のデモを止める
// すでに作った問い合わせはそのまま残す
func (d *RunDemo) Stop(ctx context.Context, authorization string) (entity.DemoRun, error) {
	actor, err := d.create.current.Execute(ctx, authorization)
	if err != nil {
		return entity.DemoRun{}, asRule(err)
	}
	if actor.Role != entity.RoleAdmin {
		return entity.DemoRun{}, rule.ErrForbidden
	}
	run, err := d.demos.StopRunning(ctx, time.Now())
	if err != nil {
		return entity.DemoRun{}, asRule(err)
	}
	//裏で動いている問い合わせ作りを止める
	d.cancelRun(run.ID)
	d.notify(run)
	d.audit.Record(ctx, actor.ID, entity.AuditDemoStopped, "demo", run.ID, "デモを止めました")
	return run, nil
}

// 件数分、間隔をあけて問い合わせを作る
// 途中で止められたら、そこで終わる
func (d *RunDemo) generate(ctx context.Context, cancel context.CancelFunc, run entity.DemoRun, customers []entity.Customer, grouped map[string][]entity.User) {
	defer cancel()
	defer d.untrack(run.ID)
	for i := 0; i < run.TotalCount; i++ {
		if ctx.Err() != nil {
			d.finish(run.ID, entity.DemoStopped)
			return
		}
		customer := pickCustomer(run.Distribution, customers)
		people := grouped[customer.ID]
		applicant := people[rand.IntN(len(people))]
		severity := pickSeverity(run.Distribution)
		_, err := d.create.CreateFor(
			context.Background(),
			applicant.ID,
			customer,
			fmt.Sprintf("デモの問い合わせ %d", i+1),
			"デモで作った問い合わせです。待ち順には、通常の起票と同じように載ります。",
			severity,
			pickCategory(run.Distribution, severity),
		)
		if err != nil {
			//1件作れなくても、残りの件数は続ける
			log.Printf("デモの問い合わせを作れませんでした。続きは作ります。%d件目: %v", i+1, err)
		} else if updated, err := d.demos.AddGenerated(context.Background(), run.ID); err != nil {
			//すでに止められたデモなら、件数の保存も知らせもせずに終わる
			if errors.Is(err, port.ErrDemoNotRunning) {
				return
			}
			log.Printf("デモで作った件数を保存できませんでした。問い合わせは作ってあります。%d件目: %v", i+1, err)
		} else {
			d.notify(updated)
		}
		if i == run.TotalCount-1 {
			break
		}
		timer := time.NewTimer(time.Duration(run.IntervalSec) * time.Second)
		select {
		case <-ctx.Done():
			//待ちの途中で止められたら、タイマーを捨ててデモを止める
			timer.Stop()
			d.finish(run.ID, entity.DemoStopped)
			return
		case <-timer.C:
		}
	}
	d.finish(run.ID, entity.DemoCompleted)
}

// デモの終わりを保存し、状態が変わったときだけ知らせる
func (d *RunDemo) finish(id, status string) {
	run, changed, err := d.demos.Finish(context.Background(), id, status, time.Now())
	if err != nil {
		log.Printf("デモの終わりを保存できませんでした。id=%s: %v", id, err)
		return
	}
	if changed {
		d.notify(run)
	}
}

// デモを始めた人の画面へ、今の件数と状態を届ける
func (d *RunDemo) notify(run entity.DemoRun) {
	publishUser(d.notices, run.StartedBy, map[string]any{
		"type":             "demo_progress",
		"generated_count":  run.GeneratedCount,
		"total_count":      run.TotalCount,
		"status":           run.Status,
		"interval_seconds": run.IntervalSec,
		"distribution":     run.Distribution,
	})
}

// あとから止められるように、デモの番号と止め方を覚える
func (d *RunDemo) track(id string, cancel context.CancelFunc) {
	d.mu.Lock()
	d.cancels[id] = cancel
	d.mu.Unlock()
}

// 覚えている止め方があれば、裏の問い合わせ作りを止める
func (d *RunDemo) cancelRun(id string) {
	d.mu.Lock()
	cancel := d.cancels[id]
	d.mu.Unlock()
	if cancel != nil {
		cancel()
	}
}

// 終わったデモの止め方を忘れる
func (d *RunDemo) untrack(id string) {
	d.mu.Lock()
	delete(d.cancels, id)
	d.mu.Unlock()
}

// 申請者を、所属している顧客ごとにまとめる
// 所属が空の申請者は、デモの起票に使えないので入れない
func applicantsByCustomer(applicants []entity.User) map[string][]entity.User {
	grouped := make(map[string][]entity.User)
	for _, applicant := range applicants {
		if applicant.CustomerID == "" {
			continue
		}
		grouped[applicant.CustomerID] = append(grouped[applicant.CustomerID], applicant)
	}
	return grouped
}

// 申請者が1人以上いる顧客だけを返す
func eligibleCustomers(customers []entity.Customer, grouped map[string][]entity.User) []entity.Customer {
	eligible := make([]entity.Customer, 0, len(customers))
	for _, customer := range customers {
		if len(grouped[customer.ID]) > 0 {
			eligible = append(eligible, customer)
		}
	}
	return eligible
}

// 出方に応じた重みで、顧客を1件選ぶ
func pickCustomer(distribution string, customers []entity.Customer) entity.Customer {
	total := 0
	weights := make([]int, len(customers))
	for i, customer := range customers {
		weights[i] = customerWeight(distribution, customer.Plan)
		total += weights[i]
	}
	//重みの合計から乱数を引き、引いた値が収まる顧客を選ぶ
	chosen := customers[len(customers)-1]
	roll := rand.IntN(total)
	for i, weight := range weights {
		roll -= weight
		if roll < 0 {
			chosen = customers[i]
			break
		}
	}
	return chosen
}

// 障害多めのときだけ、上位プランの顧客を選びやすくする
// 均等のときは、どのプランも同じ重み
func customerWeight(distribution string, plan entity.Plan) int {
	if distribution != entity.DemoIncident {
		return 1
	}
	switch plan {
	case entity.PlanEnterprise:
		return 4
	case entity.PlanPro:
		return 2
	default:
		return 1
	}
}

// 出方に応じて緊急度を選ぶ
// 均等なら1から4を同じ割合、障害多めなら高い緊急度を多くする
func pickSeverity(distribution string) int {
	if distribution != entity.DemoIncident {
		return rand.IntN(4) + 1
	}
	roll := rand.IntN(15)
	switch {
	case roll < 1:
		return 1
	case roll < 3:
		return 2
	case roll < 7:
		return 3
	default:
		return 4
	}
}

// 出方に応じて種類を選ぶ
// 障害多めのときは、緊急度が高いほど障害や不具合にする
func pickCategory(distribution string, severity int) entity.Category {
	if distribution == entity.DemoIncident {
		switch {
		case severity >= 3:
			return entity.CategoryIncident
		case severity == 2:
			return entity.CategoryBug
		default:
			return entity.CategoryQuestion
		}
	}
	categories := []entity.Category{
		entity.CategoryIncident,
		entity.CategoryBug,
		entity.CategoryQuestion,
		entity.CategoryRequest,
		entity.CategoryOther,
	}
	return categories[rand.IntN(len(categories))]
}
