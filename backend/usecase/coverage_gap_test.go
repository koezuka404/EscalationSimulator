package usecase

import (
	"context"
	"errors"
	"testing"
	"time"

	"escalator/entity"
	"escalator/port"
	"escalator/rule"
)

func TestAsRuleNilAndUnmarshalFailure(t *testing.T) {
	if asRule(nil) != nil {
		t.Fatal("空のエラーを別のエラーにしている")
	}
	notices := &memNotices{}
	publish(notices, true, "user-1", make(chan int))
	publishAdmins(notices, make(chan int))
	publishUser(notices, "user-1", make(chan int))
	if len(notices.messages) != 0 {
		t.Fatal("送れない知らせを送っている")
	}
	var request *RequestLog
	request.Save(context.Background(), "req-1", "user-1", "GET", "/", 200, 1, "")
	NewRequestLog(nil).Save(context.Background(), "req-1", "user-1", "GET", "/", 200, 1, "")
	later := time.Date(2026, 1, 2, 0, 0, 0, 0, time.UTC)
	earlier := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	if elapsedMinutes(later, earlier) != 0 {
		t.Fatal("逆順の経過を負の分にしている")
	}
	if averageMinutes(nil) != 0 {
		t.Fatal("空の平均を0にしていない")
	}
	if roleLabel(entity.RoleAdmin) != "管理者" || roleLabel("other") != "other" {
		t.Fatal("役割の表示が違う")
	}
	ids := detailNameIDs("",
		[]entity.SeverityChange{{ChangedBy: ""}, {ChangedBy: "agent-1"}, {ChangedBy: "agent-1"}},
		[]entity.WorkNote{{UserID: ""}, {UserID: "user-1"}, {UserID: "user-1"}},
	)
	if len(ids) != 2 || ids[0] != "user-1" || ids[1] != "agent-1" {
		t.Fatalf("名前を引く相手が違う: %v", ids)
	}
}

func TestAuthStoreFailures(t *testing.T) {
	storeErr := errors.New("store")

	fx := newAuthFixture()
	fx.addUser(activeUser())
	fx.users.findErr = storeErr
	_, err := fx.login.Execute(fx.ctx, "user@example.com", "secret")
	sameAuthError(t, err, storeErr)

	fx = newAuthFixture()
	fx.addUser(activeUser())
	fx.users.loginStateErr = storeErr
	_, err = fx.login.Execute(fx.ctx, "user@example.com", "secret")
	sameAuthError(t, err, storeErr)

	fx = newAuthFixture()
	fx.addUser(activeUser())
	fx.users.loginStateErr = storeErr
	_, err = fx.login.Execute(fx.ctx, "user@example.com", "wrong")
	sameAuthError(t, err, storeErr)

	fx = newAuthFixture()
	fx.attempts.findErr = storeErr
	_, err = fx.login.Execute(fx.ctx, "user@example.com", "secret")
	sameAuthError(t, err, storeErr)

	fx = newAuthFixture()
	fx.addUser(activeUser())
	fx.attempts.failAfter = 2
	fx.attempts.findErr = storeErr
	_, err = fx.login.Execute(fx.ctx, "user@example.com", "wrong")
	sameAuthError(t, err, storeErr)

	fx = newAuthFixture()
	fx.attempts.failAfter = 2
	fx.attempts.findErr = storeErr
	_, err = fx.login.Execute(fx.ctx, "missing@example.com", "secret")
	sameAuthError(t, err, storeErr)

	fx = newAuthFixture()
	fx.attempts.saveErr = storeErr
	_, err = fx.login.Execute(fx.ctx, "missing@example.com", "secret")
	sameAuthError(t, err, storeErr)

	fx = newAuthFixture()
	fx.policy.MaxFailures = 1
	fx.login.policy.MaxFailures = 1
	_, err = fx.login.Execute(fx.ctx, "missing@example.com", "secret")
	sameAuthError(t, err, rule.ErrLoginLocked)

	fx = newAuthFixture()
	fx.addUser(activeUser())
	fx.attempts.failAfter = 2
	fx.attempts.findErr = storeErr
	_, err = fx.login.Execute(fx.ctx, "user@example.com", "secret")
	sameAuthError(t, err, storeErr)

	fx = newAuthFixture()
	fx.addUser(activeUser())
	fx.tokens.issueErr = storeErr
	fx.login = NewLogIn(fx.users, fx.attempts, fx.sessions, fx.passwords, fx.tokens, fx.secrets, fx.policy, NewAuditLog(fx.audit))
	_, err = fx.login.Execute(fx.ctx, "user@example.com", "secret")
	sameAuthError(t, err, storeErr)

	fx = newAuthFixture()
	fx.addUser(activeUser())
	fx.secrets.failOn = 1
	fx.secrets.fail = storeErr
	_, err = fx.login.Execute(fx.ctx, "user@example.com", "secret")
	sameAuthError(t, err, storeErr)

	fx = newAuthFixture()
	fx.addUser(activeUser())
	fx.secrets.failOn = 2
	fx.secrets.fail = storeErr
	_, err = fx.login.Execute(fx.ctx, "user@example.com", "secret")
	sameAuthError(t, err, storeErr)

	fx = newAuthFixture()
	fx.addUser(activeUser())
	fx.sessions.saveErr = storeErr
	_, err = fx.login.Execute(fx.ctx, "user@example.com", "secret")
	sameAuthError(t, err, storeErr)

	fx = newAuthFixture()
	fx.passwords.hashErr = storeErr
	_, err = NewSignUp(fx.users, fx.passwords).Execute(context.Background(), "申請者", "new@example.com", "abcde123")
	sameAuthError(t, err, storeErr)

	logout := func(sessions *memSessions) error {
		return NewLogOut(sessions, fx.secrets, NewAuditLog(fx.audit)).Execute(context.Background(), "refresh-token")
	}
	fx = newAuthFixture()
	fx.sessions.findErr = storeErr
	err = logout(fx.sessions)
	sameAuthError(t, err, storeErr)
	fx.sessions.findErr = nil
	fx.sessions.revokeErr = storeErr
	err = logout(fx.sessions)
	sameAuthError(t, err, storeErr)

	fx = newAuthFixture()
	fx.secrets.failOn = 1
	fx.secrets.fail = storeErr
	_, err = newRefresh(fx, fixedTokens{}).Execute(fx.ctx, "refresh-token")
	sameAuthError(t, err, storeErr)

	fx = newAuthFixture()
	fx.secrets.failOn = 2
	fx.secrets.fail = storeErr
	_, err = newRefresh(fx, fixedTokens{}).Execute(fx.ctx, "refresh-token")
	sameAuthError(t, err, storeErr)

	fx = newAuthFixture()
	fx.sessions.rotateErr = storeErr
	_, err = newRefresh(fx, fixedTokens{}).Execute(fx.ctx, "refresh-token")
	sameAuthError(t, err, storeErr)

	fx = newAuthFixture()
	fx.sessions.reused = true
	fx.sessions.rotateUser = "user-1"
	fx.users.bumpErr = storeErr
	_, err = newRefresh(fx, fixedTokens{}).Execute(fx.ctx, "refresh-token")
	sameAuthError(t, err, storeErr)

	fx = newAuthFixture()
	fx.addUser(activeUser())
	fx.sessions.rotateUser = "user-1"
	_, err = newRefresh(fx, fixedTokens{issueErr: storeErr}).Execute(fx.ctx, "refresh-token")
	sameAuthError(t, err, storeErr)

	fx = newAuthFixture()
	fx.addUser(activeUser())
	fx.sessions.rotateUser = "user-1"
	result, err := newRefresh(fx, fixedTokens{}).Execute(fx.ctx, "refresh-token")
	if err != nil || result.AccessToken != "access-user-1-1" || result.RefreshToken != "raw-1" || result.User.ID != "user-1" {
		t.Fatalf("ログインを延ばせていない: %+v %v", result, err)
	}
}

func newRefresh(fx *authFixture, tokens fixedTokens) *Refresh {
	return NewRefresh(fx.users, fx.sessions, tokens, fx.secrets, fx.policy, nil, NewAuditLog(fx.audit))
}

func TestTicketCommandStoreFailures(t *testing.T) {
	storeErr := errors.New("store")
	ctx := context.Background()
	badPlan := entity.Customer{ID: "customer-1", Plan: "nope", SLAMinutes: 60}
	noSLA := entity.Customer{ID: "customer-1", Name: "サンプル", Plan: entity.PlanPro, SLAMinutes: 0}

	fx := newTicketFixture()
	_, err := fx.create.Execute(ctx, "", "件名", "詳細", "bug", 2)
	sameAuthError(t, err, rule.ErrUnauthenticated)
	_, err = fx.create.CreateFor(ctx, "user-1", badPlan, "件名", "詳細", 2, entity.CategoryBug)
	sameAuthError(t, err, rule.ErrInvalidPlan)
	_, err = fx.create.CreateFor(ctx, "user-1", noSLA, "件名", "詳細", 2, entity.CategoryBug)
	sameAuthError(t, err, rule.ErrInvalidSLAMinutes)
	fx.users.byID["user-1"] = applicantUser()
	fx.tickets.saveErr = storeErr
	_, err = fx.create.Execute(ctx, "access-user-1-1", "件名", "詳細", "bug", 2)
	sameAuthError(t, err, storeErr)

	fx = newTicketFixture()
	_, err = fx.close.Execute(ctx, "", "ticket-1", "完了")
	sameAuthError(t, err, rule.ErrUnauthenticated)
	fx.users.byID["agent-1"] = agentUser()
	fx.tickets.byID["ticket-1"] = inProgressTicket("agent-1")
	fx.tickets.closeErr = storeErr
	_, err = fx.close.Execute(ctx, "access-agent-1-1", "ticket-1", "完了")
	sameAuthError(t, err, storeErr)

	fx = newTicketFixture()
	_, err = fx.severity.Execute(ctx, "access-admin-1-1", "ticket-1", "理由", 5)
	sameAuthError(t, err, rule.ErrInvalidSeverity)
	_, err = fx.severity.Execute(ctx, "", "ticket-1", "理由", 3)
	sameAuthError(t, err, rule.ErrUnauthenticated)
	fx.users.byID["admin-1"] = adminUser()
	fx.tickets.findErr = storeErr
	_, err = fx.severity.Execute(ctx, "access-admin-1-1", "ticket-1", "理由", 3)
	sameAuthError(t, err, storeErr)

	fx = newTicketFixture()
	fx.users.byID["admin-1"] = adminUser()
	fx.tickets.byID["ticket-1"] = inProgressTicket("agent-1")
	fx.customers.findErr = storeErr
	_, err = fx.severity.Execute(ctx, "access-admin-1-1", "ticket-1", "理由", 3)
	sameAuthError(t, err, storeErr)

	fx = newTicketFixture()
	fx.users.byID["admin-1"] = adminUser()
	fx.tickets.byID["ticket-1"] = inProgressTicket("agent-1")
	fx.customers.byID["customer-1"] = badPlan
	_, err = fx.severity.Execute(ctx, "access-admin-1-1", "ticket-1", "理由", 3)
	sameAuthError(t, err, rule.ErrInvalidPlan)

	fx = newTicketFixture()
	fx.users.byID["admin-1"] = adminUser()
	fx.tickets.byID["ticket-1"] = inProgressTicket("agent-1")
	fx.customers.byID["customer-1"] = noSLA
	_, err = fx.severity.Execute(ctx, "access-admin-1-1", "ticket-1", "理由", 3)
	sameAuthError(t, err, rule.ErrInvalidSLAMinutes)

	fx = newTicketFixture()
	fx.users.byID["admin-1"] = adminUser()
	fx.tickets.byID["ticket-1"] = inProgressTicket("agent-1")
	fx.tickets.severityErr = storeErr
	_, err = fx.severity.Execute(ctx, "access-admin-1-1", "ticket-1", "理由", 3)
	sameAuthError(t, err, storeErr)

	open := inProgressTicket("agent-1")
	open.Status = entity.TicketOpen
	open.AssigneeID = ""
	fx = newTicketFixture()
	fx.users.byID["admin-1"] = adminUser()
	fx.tickets.byID["ticket-1"] = open
	fx.queue.enqueueErr = storeErr
	if _, err = fx.severity.Execute(ctx, "access-admin-1-1", "ticket-1", "理由", 3); err != nil {
		t.Fatal(err)
	}

	fx = newTicketFixture()
	_, err = fx.release.Execute(ctx, "", "ticket-1")
	sameAuthError(t, err, rule.ErrUnauthenticated)
	fx.users.byID["admin-1"] = adminUser()
	fx.tickets.findErr = storeErr
	_, err = fx.release.Execute(ctx, "access-admin-1-1", "ticket-1")
	sameAuthError(t, err, storeErr)

	fx = newTicketFixture()
	fx.users.byID["admin-1"] = adminUser()
	fx.tickets.byID["ticket-1"] = inProgressTicket("agent-1")
	fx.customers.findErr = storeErr
	_, err = fx.release.Execute(ctx, "access-admin-1-1", "ticket-1")
	sameAuthError(t, err, storeErr)
	fx.customers.findErr = nil
	fx.customers.byID["customer-1"] = badPlan
	_, err = fx.release.Execute(ctx, "access-admin-1-1", "ticket-1")
	sameAuthError(t, err, rule.ErrInvalidPlan)
	fx.customers.byID["customer-1"] = noSLA
	_, err = fx.release.Execute(ctx, "access-admin-1-1", "ticket-1")
	sameAuthError(t, err, rule.ErrInvalidSLAMinutes)
	fx.customers.byID["customer-1"] = entity.Customer{ID: "customer-1", Name: "サンプル", Plan: entity.PlanPro, SLAMinutes: 60}
	fx.tickets.releaseErr = storeErr
	_, err = fx.release.Execute(ctx, "access-admin-1-1", "ticket-1")
	sameAuthError(t, err, storeErr)

	fx = newTicketFixture()
	_, err = fx.notes.Execute(ctx, "", "ticket-1", "確認した")
	sameAuthError(t, err, rule.ErrUnauthenticated)
	fx.users.byID["admin-1"] = adminUser()
	fx.tickets.findErr = storeErr
	_, err = fx.notes.Execute(ctx, "access-admin-1-1", "ticket-1", "確認した")
	sameAuthError(t, err, storeErr)
}

func TestTicketQueryStoreFailures(t *testing.T) {
	storeErr := errors.New("store")
	ctx := context.Background()

	fx := newQueryFixture()
	_, err := fx.mine.Execute(ctx, "")
	sameAuthError(t, err, rule.ErrUnauthenticated)
	fx.users.byID["user-1"] = applicantUser()
	fx.tickets.listErr = storeErr
	_, err = fx.mine.Execute(ctx, "access-user-1-1")
	sameAuthError(t, err, storeErr)
	fx.tickets.listErr = nil
	fx.customers.listErr = storeErr
	_, err = fx.mine.Execute(ctx, "access-user-1-1")
	sameAuthError(t, err, storeErr)
	fx.customers.listErr = nil
	fx.users.namesErr = storeErr
	_, err = fx.mine.Execute(ctx, "access-user-1-1")
	sameAuthError(t, err, storeErr)

	fx = newQueryFixture()
	fx.users.byID["user-1"] = applicantUser()
	fx.tickets.mine = []entity.Ticket{{
		ID: "ticket-1", CreatedBy: "user-1", AssigneeID: "agent-1", CustomerID: "customer-1",
		Title: "障害", Severity: 2, Status: entity.TicketInProgress, CreatedAt: time.Now().Add(-3 * time.Hour),
	}}
	fx.customers.listed = []entity.Customer{{ID: "customer-1", Name: "サンプル", Plan: entity.PlanPro, SLAMinutes: 15}}
	fx.users.names = map[string]string{"agent-1": "担当者"}
	mine, err := fx.mine.Execute(ctx, "access-user-1-1")
	if err != nil || len(mine) != 1 || mine[0].RemainingMinutes != 0 {
		t.Fatalf("過ぎた残り時間を0にしていない: %+v %v", mine, err)
	}

	fx = newQueryFixture()
	_, err = fx.show.Execute(ctx, "", "ticket-1")
	sameAuthError(t, err, rule.ErrUnauthenticated)
	fx.users.byID["admin-1"] = adminUser()
	fx.tickets.findErr = storeErr
	_, err = fx.show.Execute(ctx, "access-admin-1-1", "ticket-1")
	sameAuthError(t, err, storeErr)

	fx = newQueryFixture()
	fx.users.byID["admin-1"] = adminUser()
	fx.tickets.byID["ticket-1"] = inProgressTicket("agent-1")
	fx.customers.findErr = storeErr
	_, err = fx.show.Execute(ctx, "access-admin-1-1", "ticket-1")
	sameAuthError(t, err, storeErr)
	fx.customers.findErr = nil
	fx.tickets.changesErr = storeErr
	_, err = fx.show.Execute(ctx, "access-admin-1-1", "ticket-1")
	sameAuthError(t, err, storeErr)

	fx = newQueryFixture()
	fx.users.byID["admin-1"] = adminUser()
	fx.tickets.byID["ticket-1"] = inProgressTicket("agent-1")
	fx.tickets.notesErr = storeErr
	_, err = fx.show.Execute(ctx, "access-admin-1-1", "ticket-1")
	sameAuthError(t, err, storeErr)
	fx.tickets.notesErr = nil
	fx.users.namesErr = storeErr
	_, err = fx.show.Execute(ctx, "access-admin-1-1", "ticket-1")
	sameAuthError(t, err, storeErr)

	fx = newQueryFixture()
	_, err = fx.search.Execute(ctx, "", "", 0, "", "")
	sameAuthError(t, err, rule.ErrUnauthenticated)
	fx.users.byID["admin-1"] = adminUser()
	fx.tickets.searchErr = storeErr
	_, err = fx.search.Execute(ctx, "access-admin-1-1", "", 0, "", "")
	sameAuthError(t, err, storeErr)
	fx.tickets.searchErr = nil
	fx.customers.listErr = storeErr
	_, err = fx.search.Execute(ctx, "access-admin-1-1", "", 0, "", "")
	sameAuthError(t, err, storeErr)
	fx.customers.listErr = nil
	fx.users.namesErr = storeErr
	_, err = fx.search.Execute(ctx, "access-admin-1-1", "", 0, "", "")
	sameAuthError(t, err, storeErr)
}

func TestQueueDashboardAndScoreFailures(t *testing.T) {
	storeErr := errors.New("store")
	ctx := context.Background()

	fx := newQueueFixture()
	fx.users.byID["agent-1"] = agentUser()
	fx.claims.err = port.ErrQueueMismatch
	fx.tickets.listErr = port.ErrQueueUnavailable
	_, err := fx.claim.Execute(ctx, "access-agent-1-1")
	sameAuthError(t, err, rule.ErrQueueUnavailable)

	_, err = fx.waiting.Execute(ctx, "")
	sameAuthError(t, err, rule.ErrUnauthenticated)
	_, err = fx.waiting.Execute(ctx, "access-agent-1-1")
	sameAuthError(t, err, rule.ErrQueueUnavailable)
	fx.tickets.listErr = nil
	fx.customers.listErr = storeErr
	_, err = fx.waiting.Execute(ctx, "access-agent-1-1")
	sameAuthError(t, err, storeErr)

	_, err = fx.snapshot.Execute(ctx)
	sameAuthError(t, err, storeErr)
	fx.customers.listErr = nil
	fx.tickets.listErr = storeErr
	_, err = fx.snapshot.Execute(ctx)
	sameAuthError(t, err, storeErr)

	scores := newRecalcFixture()
	scores.tickets.listErr = storeErr
	err = scores.scores.Execute(ctx)
	sameAuthError(t, err, storeErr)
	scores.tickets.listErr = nil
	scores.customers.listErr = storeErr
	err = scores.scores.Execute(ctx)
	sameAuthError(t, err, storeErr)

	scores = newRecalcFixture()
	scores.tickets.open = []entity.Ticket{{ID: "missing", CustomerID: "gone", Severity: 2, CreatedAt: time.Now()}}
	scores.queue.replaceErr = port.ErrQueueUnavailable
	err = scores.scores.Rebuild(ctx)
	sameAuthError(t, err, rule.ErrQueueUnavailable)

	scores = newRecalcFixture()
	scores.tickets.open = []entity.Ticket{{ID: "ticket-1", CustomerID: "customer-1", Severity: 2, CreatedAt: time.Now()}}
	scores.customers.listed = []entity.Customer{{ID: "customer-1", Plan: "nope", SLAMinutes: 60}}
	if err = scores.scores.Execute(ctx); err != nil {
		t.Fatal(err)
	}
	scores.customers.listed = []entity.Customer{{ID: "customer-1", Plan: entity.PlanPro, SLAMinutes: 0}}
	if err = scores.scores.Execute(ctx); err != nil {
		t.Fatal(err)
	}
	scores.customers.listed = []entity.Customer{{ID: "customer-1", Plan: entity.PlanPro, SLAMinutes: 60}}
	scores.tickets.scoreErr = storeErr
	if err = scores.scores.Execute(ctx); err != nil {
		t.Fatal(err)
	}
	scores.tickets.scoreErr = nil
	scores.tickets.open[0].CreatedAt = time.Now().Add(-2 * time.Hour)
	scores.tickets.markErr = storeErr
	if err = scores.scores.Execute(ctx); err != nil {
		t.Fatal(err)
	}

	dash := newDashboardFixture()
	_, err = dash.dashboard.Execute(ctx, "")
	sameAuthError(t, err, rule.ErrUnauthenticated)
	dash.users.byID["admin-1"] = adminUser()
	dash.customers.listErr = storeErr
	_, err = dash.dashboard.Execute(ctx, "access-admin-1-1")
	sameAuthError(t, err, storeErr)
	dash.customers.listErr = nil
	dash.statuses.err = storeErr
	_, err = dash.dashboard.Execute(ctx, "access-admin-1-1")
	sameAuthError(t, err, storeErr)
	dash.statuses.err = nil
	numbers, err := dash.dashboard.Collect(ctx)
	if err != nil || numbers.AverageHandleMinutes != 0 || numbers.AverageFirstResponseMinutes != 0 {
		t.Fatalf("空の平均が違う: %+v %v", numbers, err)
	}

	customers := newCustomerFixture()
	_, err = customers.customersAPI.List(ctx, "")
	sameAuthError(t, err, rule.ErrUnauthenticated)
	_, err = customers.customersAPI.Create(ctx, "", "サンプル", entity.PlanFree, 120)
	sameAuthError(t, err, rule.ErrUnauthenticated)
	_, err = customers.customersAPI.Update(ctx, "", "customer-1", "サンプル", entity.PlanFree, 120)
	sameAuthError(t, err, rule.ErrUnauthenticated)
}

func TestAgentAndAdminStoreFailures(t *testing.T) {
	storeErr := errors.New("store")
	ctx := context.Background()
	sample := entity.Customer{ID: "customer-1", Name: "サンプル", Plan: entity.PlanPro, SLAMinutes: 60}
	badPlan := sample
	badPlan.Plan = "nope"
	work := entity.Ticket{ID: "ticket-1", CustomerID: "customer-1", CreatedBy: "user-1", Severity: 2, CreatedAt: time.Now()}

	fx := newAgentFixture()
	_, err := fx.change.Execute(ctx, "", "", "offline")
	sameAuthError(t, err, rule.ErrUnauthenticated)
	fx.users.byID["admin-1"] = adminUser()
	fx.users.failAfter = 2
	fx.users.findErr = storeErr
	_, err = fx.change.Execute(ctx, "access-admin-1-1", "agent-2", "offline")
	sameAuthError(t, err, storeErr)

	fx = newAgentFixture()
	fx.users.byID["agent-1"] = agentUser()
	fx.statuses.toRelease = []entity.Ticket{{ID: "ticket-1", CustomerID: "gone", Severity: 2, CreatedAt: time.Now()}}
	_, err = fx.change.Execute(ctx, "access-agent-1-1", "", "offline")
	sameAuthError(t, err, rule.ErrCustomerNotFound)
	fx.customers.byID["customer-1"] = badPlan
	fx.statuses.toRelease[0].CustomerID = "customer-1"
	_, err = fx.change.Execute(ctx, "access-agent-1-1", "", "offline")
	sameAuthError(t, err, rule.ErrInvalidPlan)
	fx.customers.byID["customer-1"] = sample
	fx.statuses.offlineErr = storeErr
	_, err = fx.change.Execute(ctx, "access-agent-1-1", "", "offline")
	sameAuthError(t, err, storeErr)

	fx = newAgentFixture()
	fx.users.byID["agent-1"] = agentUser()
	fx.customers.byID["customer-1"] = sample
	fx.customers.failAfter = 2
	fx.customers.findErr = storeErr
	fx.statuses.toRelease = []entity.Ticket{work}
	if _, err = fx.change.Execute(ctx, "access-agent-1-1", "", "offline"); err != nil {
		t.Fatal(err)
	}

	fx = newAgentFixture()
	fx.users.findErr = storeErr
	fx.presence.due = []string{"agent-1"}
	fx.presence.answers = []bool{true}
	if err = fx.release.Execute(ctx); err != nil {
		t.Fatal(err)
	}

	fx = newAgentFixture()
	fx.users.byID["agent-1"] = agentUser()
	fx.presence.due = []string{"agent-1"}
	fx.presence.answers = []bool{true, false}
	if err = fx.release.Execute(ctx); err != nil || len(fx.statuses.offline) != 0 {
		t.Fatalf("戻ってきた担当者を離席にしている: %v %+v", err, fx.statuses.offline)
	}

	fx = newAgentFixture()
	fx.users.byID["agent-1"] = agentUser()
	fx.presence.due = []string{"agent-1"}
	fx.presence.answers = []bool{true, true}
	fx.statuses.toRelease = []entity.Ticket{{ID: "ticket-1", CustomerID: "gone", Severity: 2, CreatedAt: time.Now()}}
	if err = fx.release.Execute(ctx); err != nil {
		t.Fatal(err)
	}
	fx.customers.byID["customer-1"] = badPlan
	fx.statuses.toRelease[0].CustomerID = "customer-1"
	fx.presence.n = 0
	if err = fx.release.Execute(ctx); err != nil {
		t.Fatal(err)
	}

	fx = newAgentFixture()
	fx.users.byID["agent-1"] = agentUser()
	fx.customers.byID["customer-1"] = sample
	fx.customers.failAfter = 2
	fx.customers.findErr = storeErr
	fx.queue.enqueueErr = storeErr
	fx.presence.due = []string{"agent-1"}
	fx.presence.answers = []bool{true, true}
	fx.statuses.toRelease = []entity.Ticket{work}
	if err = fx.release.Execute(ctx); err != nil {
		t.Fatal(err)
	}

	admin := newAdminFixture()
	passwords := &plainPassword{hashErr: storeErr}
	create := NewCreateAgent(admin.users, NewCurrentUser(admin.users, fixedTokens{}), passwords)
	_, err = create.Execute(ctx, "", "担当者", "agent@example.com", "abcde123")
	sameAuthError(t, err, rule.ErrUnauthenticated)
	admin.users.byID["admin-1"] = adminUser()
	_, err = create.Execute(ctx, "access-admin-1-1", "担当者", "agent@example.com", "abcde123")
	sameAuthError(t, err, storeErr)
	_, err = admin.list.Execute(ctx, "")
	sameAuthError(t, err, rule.ErrUnauthenticated)

	admin = newAdminFixture()
	admin.users.byID["admin-1"] = adminUser()
	admin.users.byID["user-1"] = applicantUser()
	_, err = admin.suspend.Execute(ctx, "", "user-1")
	sameAuthError(t, err, rule.ErrUnauthenticated)
	_, err = admin.suspend.Execute(ctx, "access-user-1-1", "admin-1")
	sameAuthError(t, err, rule.ErrForbidden)
	admin.users.findCalls = 0
	admin.users.failAfter = 2
	admin.users.findErr = storeErr
	_, err = admin.suspend.Execute(ctx, "access-admin-1-1", "user-1")
	sameAuthError(t, err, storeErr)
	admin.users.failAfter = 0
	admin.users.findErr = nil
	admin.users.findCalls = 0
	admin.users.statusErr = storeErr
	_, err = admin.suspend.Execute(ctx, "access-admin-1-1", "user-1")
	sameAuthError(t, err, storeErr)

	suspended := applicantUser()
	suspended.Status = entity.StatusSuspended
	other := applicantUser()
	other.ID = "user-2"
	admin = newAdminFixture()
	admin.users.byID["admin-1"] = adminUser()
	admin.users.byID["user-1"] = suspended
	admin.users.byID["user-2"] = other
	_, err = admin.resume.Execute(ctx, "", "user-1")
	sameAuthError(t, err, rule.ErrUnauthenticated)
	_, err = admin.resume.Execute(ctx, "access-user-2-1", "user-1")
	sameAuthError(t, err, rule.ErrForbidden)
	admin.users.findCalls = 0
	admin.users.failAfter = 2
	admin.users.findErr = storeErr
	_, err = admin.resume.Execute(ctx, "access-admin-1-1", "user-1")
	sameAuthError(t, err, storeErr)
	admin.users.failAfter = 0
	admin.users.findErr = nil
	admin.users.findCalls = 0
	admin.users.statusErr = storeErr
	_, err = admin.resume.Execute(ctx, "access-admin-1-1", "user-1")
	sameAuthError(t, err, storeErr)

	admin = newAdminFixture()
	admin.users.byID["admin-1"] = adminUser()
	admin.users.byID["user-1"] = applicantUser()
	_, err = admin.link.Execute(ctx, "", "user-1", "customer-2")
	sameAuthError(t, err, rule.ErrUnauthenticated)
	_, err = admin.link.Execute(ctx, "access-user-1-1", "admin-1", "customer-2")
	sameAuthError(t, err, rule.ErrForbidden)
	admin.users.findCalls = 0
	admin.users.failAfter = 2
	admin.users.findErr = storeErr
	_, err = admin.link.Execute(ctx, "access-admin-1-1", "user-1", "customer-2")
	sameAuthError(t, err, storeErr)
	admin.users.failAfter = 0
	admin.users.findErr = nil
	admin.users.findCalls = 0
	admin.customers.byID["customer-2"] = entity.Customer{ID: "customer-2", Name: "別", Plan: entity.PlanFree, SLAMinutes: 60}
	admin.users.customerErr = storeErr
	_, err = admin.link.Execute(ctx, "access-admin-1-1", "user-1", "customer-2")
	sameAuthError(t, err, storeErr)

	agent := agentUser()
	agent.Status = entity.StatusSuspended
	admin = newAdminFixture()
	admin.users.byID["admin-1"] = adminUser()
	admin.users.byID["agent-1"] = agent
	admin.users.byID["user-1"] = applicantUser()
	_, err = admin.delete.Execute(ctx, "", "agent-1")
	sameAuthError(t, err, rule.ErrUnauthenticated)
	_, err = admin.delete.Execute(ctx, "access-user-1-1", "agent-1")
	sameAuthError(t, err, rule.ErrForbidden)
	admin.users.findCalls = 0
	admin.users.failAfter = 2
	admin.users.findErr = storeErr
	_, err = admin.delete.Execute(ctx, "access-admin-1-1", "agent-1")
	sameAuthError(t, err, storeErr)
	admin.users.failAfter = 0
	admin.users.findErr = nil
	admin.users.findCalls = 0
	admin.statuses.toRelease = []entity.Ticket{{ID: "ticket-1", CustomerID: "gone", Severity: 2, CreatedAt: time.Now()}}
	_, err = admin.delete.Execute(ctx, "access-admin-1-1", "agent-1")
	sameAuthError(t, err, rule.ErrCustomerNotFound)
	admin.customers.byID["customer-1"] = badPlan
	admin.statuses.toRelease[0].CustomerID = "customer-1"
	_, err = admin.delete.Execute(ctx, "access-admin-1-1", "agent-1")
	sameAuthError(t, err, rule.ErrInvalidPlan)
	admin.statuses.offlineErr = storeErr
	_, err = admin.delete.Execute(ctx, "access-admin-1-1", "agent-1")
	sameAuthError(t, err, storeErr)
	admin.statuses.offlineErr = nil
	admin.statuses.toRelease = nil
	admin.users.deleteErr = storeErr
	_, err = admin.delete.Execute(ctx, "access-admin-1-1", "agent-1")
	sameAuthError(t, err, storeErr)

	admin = newAdminFixture()
	admin.users.byID["admin-1"] = adminUser()
	admin.users.byID["agent-1"] = agent
	admin.customers.byID["customer-1"] = sample
	admin.customers.failAfter = 2
	admin.customers.findErr = storeErr
	admin.statuses.toRelease = []entity.Ticket{work}
	if _, err = admin.delete.Execute(ctx, "access-admin-1-1", "agent-1"); err != nil {
		t.Fatal(err)
	}

	active := agentUser()
	admin = newAdminFixture()
	admin.users.byID["admin-1"] = adminUser()
	admin.users.byID["agent-1"] = active
	admin.users.byID["user-1"] = applicantUser()
	_, err = admin.role.Execute(ctx, "", "agent-1", string(entity.RoleApplicant), "customer-1")
	sameAuthError(t, err, rule.ErrUnauthenticated)
	_, err = admin.role.Execute(ctx, "access-user-1-1", "agent-1", string(entity.RoleApplicant), "customer-1")
	sameAuthError(t, err, rule.ErrForbidden)
	admin.users.findCalls = 0
	admin.users.failAfter = 2
	admin.users.findErr = storeErr
	_, err = admin.role.Execute(ctx, "access-admin-1-1", "agent-1", string(entity.RoleApplicant), "customer-1")
	sameAuthError(t, err, storeErr)
	admin.users.failAfter = 0
	admin.users.findErr = nil
	admin.users.findCalls = 0
	_, err = admin.role.Execute(ctx, "access-admin-1-1", "agent-1", string(entity.RoleApplicant), "missing")
	sameAuthError(t, err, rule.ErrCustomerNotFound)

	admin.customers.byID["customer-1"] = sample
	admin.statuses.offlineErr = storeErr
	_, err = admin.role.Execute(ctx, "access-admin-1-1", "agent-1", string(entity.RoleApplicant), "customer-1")
	sameAuthError(t, err, storeErr)
	admin.statuses.offlineErr = nil
	admin.statuses.toRelease = []entity.Ticket{{ID: "ticket-1", CustomerID: "gone", Severity: 2, CreatedAt: time.Now()}}
	_, err = admin.role.Execute(ctx, "access-admin-1-1", "agent-1", string(entity.RoleApplicant), "customer-1")
	sameAuthError(t, err, rule.ErrCustomerNotFound)
	admin.customers.byID["bad"] = badPlan
	admin.statuses.toRelease[0].CustomerID = "bad"
	_, err = admin.role.Execute(ctx, "access-admin-1-1", "agent-1", string(entity.RoleApplicant), "customer-1")
	sameAuthError(t, err, rule.ErrInvalidPlan)

	admin.customers.byID["customer-1"] = sample
	admin.statuses.toRelease = []entity.Ticket{work}
	admin.queue.enqueueErr = storeErr
	if _, err = admin.role.Execute(ctx, "access-admin-1-1", "agent-1", string(entity.RoleApplicant), "customer-1"); err != nil {
		t.Fatal(err)
	}

	admin = newAdminFixture()
	admin.users.byID["admin-1"] = adminUser()
	admin.users.byID["agent-1"] = agentUser()
	admin.customers.byID["customer-1"] = sample
	admin.customers.failAfter = 3
	admin.customers.findErr = storeErr
	admin.statuses.toRelease = []entity.Ticket{work}
	if _, err = admin.role.Execute(ctx, "access-admin-1-1", "agent-1", string(entity.RoleApplicant), "customer-1"); err != nil {
		t.Fatal(err)
	}

	admin = newAdminFixture()
	admin.users.byID["admin-1"] = adminUser()
	admin.users.byID["agent-1"] = agentUser()
	admin.customers.byID["customer-1"] = sample
	admin.users.roleErr = storeErr
	_, err = admin.role.Execute(ctx, "access-admin-1-1", "agent-1", string(entity.RoleAdmin), "")
	sameAuthError(t, err, storeErr)
}

func TestDemoStoreFailuresAndIncidentRolls(t *testing.T) {
	storeErr := errors.New("store")
	ctx := context.Background()
	seen := map[int]bool{}
	for i := 0; i < 2000 && len(seen) < 4; i++ {
		seen[pickSeverity(entity.DemoIncident)] = true
	}
	if len(seen) != 4 {
		t.Fatalf("障害多めの緊急度が揃わない: %v", seen)
	}

	fx := newDemoFixture()
	_, err := fx.demo.Start(ctx, "", 1, 1, entity.DemoEven)
	sameAuthError(t, err, rule.ErrUnauthenticated)
	fx.users.byID["admin-1"] = adminUser()
	fx.users.applicantsErr = storeErr
	_, err = fx.demo.Start(ctx, "access-admin-1-1", 1, 1, entity.DemoEven)
	sameAuthError(t, err, storeErr)
	fx.users.applicantsErr = nil
	fx.users.applicants = []entity.User{applicantUser()}
	fx.customers.listErr = storeErr
	_, err = fx.demo.Start(ctx, "access-admin-1-1", 1, 1, entity.DemoEven)
	sameAuthError(t, err, storeErr)

	_, err = fx.demo.Stop(ctx, "")
	sameAuthError(t, err, rule.ErrUnauthenticated)
	fx.users.byID["agent-1"] = agentUser()
	_, err = fx.demo.Stop(ctx, "access-agent-1-1")
	sameAuthError(t, err, rule.ErrForbidden)

	customers := []entity.Customer{{ID: "customer-1", Name: "サンプル", Plan: entity.PlanPro, SLAMinutes: 60}}
	grouped := map[string][]entity.User{"customer-1": {{ID: "user-1", CustomerID: "customer-1"}}}
	run := entity.DemoRun{ID: "demo-1", TotalCount: 1, IntervalSec: 1, Distribution: entity.DemoEven, StartedBy: "admin-1"}

	fx = newDemoFixture()
	fx.tickets.saveErr = storeErr
	fx.demo.generate(context.Background(), func() {}, run, customers, grouped)
	if len(fx.demos.snapshotFinished()) != 1 || fx.demos.snapshotFinished()[0].Status != entity.DemoCompleted {
		t.Fatal("作れなかった問い合わせのあとにデモを終えていない")
	}

	fx = newDemoFixture()
	fx.demos.addErr = port.ErrDemoNotRunning
	fx.demo.generate(context.Background(), func() {}, run, customers, grouped)
	if len(fx.demos.snapshotFinished()) != 0 {
		t.Fatal("止まったデモの件数を数え続けている")
	}

	fx = newDemoFixture()
	fx.demos.addErr = storeErr
	fx.demo.generate(context.Background(), func() {}, run, customers, grouped)
	if fx.demos.snapshotFinished()[0].Status != entity.DemoCompleted {
		t.Fatal("件数を保存できなくてもデモを終えていない")
	}

	fx = newDemoFixture()
	fx.demos.finishErr = storeErr
	fx.demo.generate(context.Background(), func() {}, run, customers, grouped)

	wait := run
	wait.TotalCount = 2
	wait.IntervalSec = 30
	fx = newDemoFixture()
	loop, cancel := context.WithCancel(context.Background())
	go func() {
		time.Sleep(50 * time.Millisecond)
		cancel()
	}()
	fx.demo.generate(loop, cancel, wait, customers, grouped)
	if fx.demos.snapshotFinished()[0].Status != entity.DemoStopped {
		t.Fatal("待ちの途中で止めたデモを終えていない")
	}

	quick := run
	quick.TotalCount = 2
	quick.IntervalSec = 0
	fx = newDemoFixture()
	fx.demo.generate(context.Background(), func() {}, quick, customers, grouped)
	if len(fx.tickets.saved) != 2 || fx.demos.snapshotFinished()[0].Status != entity.DemoCompleted {
		t.Fatalf("間隔0で2件作れていない: saved=%d %+v", len(fx.tickets.saved), fx.demos.snapshotFinished())
	}
}
