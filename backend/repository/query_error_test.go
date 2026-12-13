package repository

import (
	"context"
	"errors"
	"os"
	"strings"
	"testing"
	"time"

	"gorm.io/gorm"

	"escalator/entity"
	"escalator/port"
)

func TestConnectRejectsUnreachableDatabase(t *testing.T) {
	_, err := Connect("postgres://escalator:escalator@127.0.0.1:1/escalator?sslmode=disable&connect_timeout=1")
	if err == nil {
		t.Fatal("接続できてしまった")
	}
}

func TestConnectClosesWhenMigrateFails(t *testing.T) {
	db := openTestDB(t)
	err := db.Exec(`DO $$ BEGIN
		IF NOT EXISTS (SELECT 1 FROM pg_roles WHERE rolname = 'escalator_ro') THEN
			CREATE USER escalator_ro WITH PASSWORD 'escalator' NOSUPERUSER LOGIN;
		END IF;
	END $$`).Error
	if err != nil {
		t.Fatal(err)
	}
	_, err = Connect("postgres://escalator_ro:escalator@127.0.0.1:5438/escalator?sslmode=disable")
	if err == nil {
		t.Fatal("テーブルを作れてしまった")
	}
}

func TestQueriesFailWhenContextIsCanceled(t *testing.T) {
	db := openTestDB(t)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	now := time.Date(2026, 12, 14, 8, 0, 0, 0, time.UTC)
	customers := NewCustomerRepository(db)
	users := NewUserRepository(db)
	sessions := NewSessionRepository(db)
	tickets := NewTicketRepository(db)
	demos := NewDemoRepository(db)
	attempts := NewLoginAttemptRepository(db)

	_, err := customers.Save(ctx, entity.Customer{Name: "無料", Plan: entity.PlanFree, SLAMinutes: 120})
	expectErr(t, err)
	_, err = customers.FindByID(ctx, "missing")
	expectErr(t, err)
	_, err = customers.List(ctx)
	expectErr(t, err)
	expectErr(t, customers.Update(ctx, entity.Customer{ID: "missing", Name: "次", Plan: entity.PlanFree, SLAMinutes: 120}))

	_, err = users.Save(ctx, applicant("canceled@example.com"))
	expectErr(t, err)
	_, err = users.FindByID(ctx, "missing")
	expectErr(t, err)
	_, err = users.FindByEmail(ctx, "canceled@example.com")
	expectErr(t, err)
	expectErr(t, users.UpdateCustomer(ctx, entity.User{ID: "missing", CustomerID: "customer-1", AuthVersion: 2}))
	expectErr(t, users.UpdateStatus(ctx, entity.User{ID: "missing", Status: entity.StatusSuspended, AuthVersion: 2}))
	_, err = users.Count(ctx)
	expectErr(t, err)
	_, err = users.List(ctx)
	expectErr(t, err)
	_, err = users.ListApplicants(ctx)
	expectErr(t, err)
	_, err = users.ListNames(ctx, []string{"missing"})
	expectErr(t, err)

	_, err = sessions.FindUserIDByHash(ctx, "missing")
	expectErr(t, err)

	_, err = tickets.Save(ctx, sampleTicket("canceled", entity.TicketOpen))
	expectErr(t, err)
	_, err = tickets.FindByID(ctx, "missing")
	expectErr(t, err)
	_, err = tickets.UpdateOpenScore(ctx, "missing", 1, now)
	expectErr(t, err)
	_, err = tickets.MarkSLANotified(ctx, "missing", now)
	expectErr(t, err)
	_, err = tickets.ListByCreator(ctx, "user-1")
	expectErr(t, err)
	_, err = tickets.Search(ctx, port.TicketFilter{})
	expectErr(t, err)
	_, err = tickets.ListSeverityChanges(ctx, "missing")
	expectErr(t, err)
	_, err = tickets.ListWorkNotes(ctx, "missing")
	expectErr(t, err)
	_, err = tickets.ListOpen(ctx)
	expectErr(t, err)
	_, err = tickets.ListForDashboard(ctx, now)
	expectErr(t, err)

	_, err = demos.Start(ctx, entity.DemoRun{StartedBy: "admin-1", StartedAt: now})
	expectErr(t, err)
	_, _, err = demos.Finish(ctx, "missing", entity.DemoStopped, now)
	expectErr(t, err)

	_, err = attempts.Find(ctx, "user@example.com", "203.0.113.5")
	expectErr(t, err)
	_, err = NewAgentStatusRepository(db).List(ctx)
	expectErr(t, err)
}

func TestStatementErrorsInsideTransactions(t *testing.T) {
	t.Run("担当者の作成", func(t *testing.T) {
		db := openTestDB(t)
		failOn(t, db, func(tx *gorm.DB) bool {
			return tx.Statement.Table == "agent_statuses"
		})
		ctx := context.Background()
		now := time.Date(2026, 12, 14, 9, 0, 0, 0, time.UTC)
		_, err := NewUserRepository(db).SaveAgent(ctx, agent("agent@example.com"))
		expectErr(t, err)
		expectErr(t, NewAgentStatusRepository(db).GoAvailable(ctx, "agent-1", now))
		_, err = NewAgentStatusRepository(db).GoOffline(ctx, "agent-1", now, func(entity.Ticket) (int, error) { return 1, nil })
		expectErr(t, err)
		_, err = NewClaimRepository(db).ClaimNext(ctx, "agent-1", &scriptQueue{}, nil)
		expectErr(t, err)
	})

	t.Run("担当者の読み取り", func(t *testing.T) {
		db := openTestDB(t)
		if err := db.Create(&agentStatusRow{UserID: "agent-1", Status: string(entity.AgentAvailable), UpdatedAt: time.Now()}).Error; err != nil {
			t.Fatal(err)
		}
		failOn(t, db, func(tx *gorm.DB) bool {
			return tx.Statement.Table == "agent_statuses" && strings.Contains(strings.ToUpper(tx.Statement.SQL.String()), "SELECT")
		})
		ctx := context.Background()
		now := time.Date(2026, 12, 14, 9, 0, 0, 0, time.UTC)
		expectErr(t, NewAgentStatusRepository(db).GoAvailable(ctx, "agent-1", now))
		_, err := NewAgentStatusRepository(db).GoOffline(ctx, "agent-1", now, func(entity.Ticket) (int, error) { return 1, nil })
		expectErr(t, err)
		_, err = NewClaimRepository(db).ClaimNext(ctx, "agent-1", &scriptQueue{}, nil)
		expectErr(t, err)
	})

	t.Run("チケットの読み取り", func(t *testing.T) {
		db := openTestDB(t)
		tickets := NewTicketRepository(db)
		ctx := context.Background()
		working := sampleTicket("work-1", entity.TicketInProgress)
		working.AssigneeID = "agent-1"
		if _, err := tickets.Save(ctx, working); err != nil {
			t.Fatal(err)
		}
		if err := db.Create(&agentStatusRow{UserID: "agent-1", Status: string(entity.AgentAvailable), UpdatedAt: time.Now()}).Error; err != nil {
			t.Fatal(err)
		}
		failOn(t, db, func(tx *gorm.DB) bool {
			return tx.Statement.Table == "tickets" && strings.Contains(strings.ToUpper(tx.Statement.SQL.String()), "SELECT")
		})
		now := time.Date(2026, 12, 14, 9, 0, 0, 0, time.UTC)
		expectErr(t, NewAgentStatusRepository(db).GoAvailable(ctx, "agent-1", now))
		_, err := NewAgentStatusRepository(db).GoOffline(ctx, "agent-1", now, func(entity.Ticket) (int, error) { return 1, nil })
		expectErr(t, err)
		_, err = NewClaimRepository(db).ClaimNext(ctx, "agent-1", &scriptQueue{items: []scriptPop{{id: "work-1", score: 10}}}, nil)
		expectErr(t, err)
		_, err = tickets.Release(ctx, "work-1", 1, now)
		expectErr(t, err)
	})

	t.Run("チケットの更新", func(t *testing.T) {
		db := openTestDB(t)
		tickets := NewTicketRepository(db)
		ctx := context.Background()
		now := time.Date(2026, 12, 14, 9, 0, 0, 0, time.UTC)
		working := sampleTicket("work-1", entity.TicketInProgress)
		working.AssigneeID = "agent-1"
		if _, err := tickets.Save(ctx, working); err != nil {
			t.Fatal(err)
		}
		if _, err := tickets.Save(ctx, sampleTicket("open-1", entity.TicketOpen)); err != nil {
			t.Fatal(err)
		}
		if err := db.Create(&agentStatusRow{UserID: "agent-1", Status: string(entity.AgentBusy), UpdatedAt: now}).Error; err != nil {
			t.Fatal(err)
		}
		if _, err := NewDemoRepository(db).Start(ctx, entity.DemoRun{ID: "run-1", StartedBy: "admin-1", StartedAt: now}); err != nil {
			t.Fatal(err)
		}
		saved, err := NewUserRepository(db).Save(ctx, applicant("user@example.com"))
		if err != nil {
			t.Fatal(err)
		}
		if err := NewSessionRepository(db).Save(ctx, entity.Session{
			ID: "session-1", UserID: saved.ID, TokenHash: "hash-1", FamilyID: "family-1", ExpiresAt: now.Add(time.Hour),
		}); err != nil {
			t.Fatal(err)
		}
		failOn(t, db, func(tx *gorm.DB) bool {
			sql := strings.ToUpper(tx.Statement.SQL.String())
			return isUpdate(sql)
		})
		_, err = NewAgentStatusRepository(db).GoOffline(ctx, "agent-1", now, func(entity.Ticket) (int, error) { return 3, nil })
		expectErr(t, err)
		_, err = tickets.UpdateSeverity(ctx, "open-1", 4, 80, "広がった", "admin-1", now)
		expectErr(t, err)
		_, err = tickets.AddWorkNote(ctx, "open-1", "agent-1", "確認した", now)
		expectErr(t, err)
		_, err = tickets.Release(ctx, "work-1", 4, now)
		expectErr(t, err)
		_, err = NewDemoRepository(db).AddGenerated(ctx, "run-1")
		expectErr(t, err)
		_, err = NewDemoRepository(db).StopRunning(ctx, now)
		expectErr(t, err)
		saved.Role = entity.RoleAdmin
		saved.AuthVersion = 2
		expectErr(t, NewUserRepository(db).UpdateRole(ctx, saved))
		saved.Status = entity.StatusDeleted
		saved.Email = "gone@example.com"
		expectErr(t, NewUserRepository(db).MarkDeleted(ctx, saved))
		_, _, err = NewSessionRepository(db).Rotate(ctx, "hash-1", entity.Session{TokenHash: "hash-2", ExpiresAt: now.Add(time.Hour)}, now)
		expectErr(t, err)
	})

	t.Run("稼働の更新", func(t *testing.T) {
		db := openTestDB(t)
		tickets := NewTicketRepository(db)
		ctx := context.Background()
		now := time.Date(2026, 12, 14, 9, 0, 0, 0, time.UTC)
		working := sampleTicket("work-1", entity.TicketInProgress)
		working.AssigneeID = "agent-1"
		if _, err := tickets.Save(ctx, working); err != nil {
			t.Fatal(err)
		}
		open := sampleTicket("open-1", entity.TicketOpen)
		if _, err := tickets.Save(ctx, open); err != nil {
			t.Fatal(err)
		}
		if err := db.Create(&agentStatusRow{UserID: "agent-1", Status: string(entity.AgentBusy), UpdatedAt: now}).Error; err != nil {
			t.Fatal(err)
		}
		failOn(t, db, func(tx *gorm.DB) bool {
			return tx.Statement.Table == "agent_statuses" && isUpdate(strings.ToUpper(tx.Statement.SQL.String()))
		})
		_, err := tickets.Release(ctx, "work-1", 4, now)
		expectErr(t, err)
		_, err = NewAgentStatusRepository(db).GoOffline(ctx, "agent-1", now, func(entity.Ticket) (int, error) { return 4, nil })
		expectErr(t, err)
	})

	t.Run("担当へ進めたあとの稼働", func(t *testing.T) {
		db := openTestDB(t)
		ctx := context.Background()
		if _, err := NewTicketRepository(db).Save(ctx, sampleTicket("open-1", entity.TicketOpen)); err != nil {
			t.Fatal(err)
		}
		if err := db.Create(&agentStatusRow{UserID: "agent-1", Status: string(entity.AgentAvailable), UpdatedAt: time.Now()}).Error; err != nil {
			t.Fatal(err)
		}
		failOn(t, db, func(tx *gorm.DB) bool {
			return tx.Statement.Table == "agent_statuses" && isUpdate(strings.ToUpper(tx.Statement.SQL.String()))
		})
		_, err := NewClaimRepository(db).ClaimNext(ctx, "agent-1", &scriptQueue{items: []scriptPop{{id: "open-1", score: 9}}}, nil)
		expectErr(t, err)
	})

	t.Run("担当のあとの読み取り", func(t *testing.T) {
		db := openTestDB(t)
		ctx := context.Background()
		if _, err := NewTicketRepository(db).Save(ctx, sampleTicket("open-1", entity.TicketOpen)); err != nil {
			t.Fatal(err)
		}
		if err := db.Create(&agentStatusRow{UserID: "agent-1", Status: string(entity.AgentAvailable), UpdatedAt: time.Now()}).Error; err != nil {
			t.Fatal(err)
		}
		var selects int
		failOn(t, db, func(tx *gorm.DB) bool {
			sql := strings.ToUpper(tx.Statement.SQL.String())
			if tx.Statement.Table != "tickets" || !strings.Contains(sql, "SELECT") || strings.Contains(sql, "COUNT") {
				return false
			}
			selects++
			return selects == 1
		})
		_, err := NewClaimRepository(db).ClaimNext(ctx, "agent-1", &scriptQueue{items: []scriptPop{{id: "open-1", score: 9}}}, nil)
		expectErr(t, err)
	})

	t.Run("約束時間の更新", func(t *testing.T) {
		db := openTestDB(t)
		ctx := context.Background()
		if _, err := NewTicketRepository(db).Save(ctx, sampleTicket("open-1", entity.TicketOpen)); err != nil {
			t.Fatal(err)
		}
		if err := db.Create(&agentStatusRow{UserID: "agent-1", Status: string(entity.AgentAvailable), UpdatedAt: time.Now()}).Error; err != nil {
			t.Fatal(err)
		}
		var updates int
		failOn(t, db, func(tx *gorm.DB) bool {
			if tx.Statement.Table != "tickets" || !isUpdate(strings.ToUpper(tx.Statement.SQL.String())) {
				return false
			}
			updates++
			return updates == 2
		})
		_, err := NewClaimRepository(db).ClaimNext(ctx, "agent-1", &scriptQueue{items: []scriptPop{{id: "open-1", score: 9}}}, func(time.Time, int, time.Time) bool {
			return false
		})
		expectErr(t, err)
	})

	t.Run("担当のあとの再読み取り", func(t *testing.T) {
		db := openTestDB(t)
		ctx := context.Background()
		if _, err := NewTicketRepository(db).Save(ctx, sampleTicket("open-1", entity.TicketOpen)); err != nil {
			t.Fatal(err)
		}
		if err := db.Create(&agentStatusRow{UserID: "agent-1", Status: string(entity.AgentAvailable), UpdatedAt: time.Now()}).Error; err != nil {
			t.Fatal(err)
		}
		var selects int
		failOn(t, db, func(tx *gorm.DB) bool {
			sql := strings.ToUpper(tx.Statement.SQL.String())
			if tx.Statement.Table != "tickets" || !strings.Contains(sql, "SELECT") || strings.Contains(sql, "COUNT") {
				return false
			}
			selects++
			return selects == 2
		})
		_, err := NewClaimRepository(db).ClaimNext(ctx, "agent-1", &scriptQueue{items: []scriptPop{{id: "open-1", score: 9}}}, nil)
		expectErr(t, err)
	})

	t.Run("メモと履歴の作成", func(t *testing.T) {
		db := openTestDB(t)
		tickets := NewTicketRepository(db)
		ctx := context.Background()
		now := time.Date(2026, 12, 14, 9, 0, 0, 0, time.UTC)
		if _, err := tickets.Save(ctx, sampleTicket("open-1", entity.TicketOpen)); err != nil {
			t.Fatal(err)
		}
		failOn(t, db, func(tx *gorm.DB) bool {
			return tx.Statement.Table == "ticket_comments" || tx.Statement.Table == "ticket_severity_histories"
		})
		_, err := tickets.AddWorkNote(ctx, "open-1", "agent-1", "確認した", now)
		expectErr(t, err)
		_, err = tickets.UpdateSeverity(ctx, "open-1", 4, 80, "広がった", "admin-1", now)
		expectErr(t, err)
	})

	t.Run("セッションの読み取り", func(t *testing.T) {
		db := openTestDB(t)
		ctx := context.Background()
		now := time.Date(2026, 12, 14, 9, 0, 0, 0, time.UTC)
		if err := NewSessionRepository(db).Save(ctx, entity.Session{
			ID: "session-1", UserID: "user-1", TokenHash: "hash-1", FamilyID: "family-1", ExpiresAt: now.Add(time.Hour),
		}); err != nil {
			t.Fatal(err)
		}
		failOn(t, db, func(tx *gorm.DB) bool {
			return tx.Statement.Table == "sessions" && strings.Contains(strings.ToUpper(tx.Statement.SQL.String()), "SELECT")
		})
		_, _, err := NewSessionRepository(db).Rotate(ctx, "hash-1", entity.Session{TokenHash: "hash-2", ExpiresAt: now.Add(time.Hour)}, now)
		expectErr(t, err)
	})

	t.Run("デモの読み取り", func(t *testing.T) {
		db := openTestDB(t)
		ctx := context.Background()
		now := time.Date(2026, 12, 14, 9, 0, 0, 0, time.UTC)
		if _, err := NewDemoRepository(db).Start(ctx, entity.DemoRun{ID: "run-1", StartedBy: "admin-1", StartedAt: now}); err != nil {
			t.Fatal(err)
		}
		failOn(t, db, func(tx *gorm.DB) bool {
			return tx.Statement.Table == "demo_runs" && strings.Contains(strings.ToUpper(tx.Statement.SQL.String()), "SELECT")
		})
		_, err := NewDemoRepository(db).StopRunning(ctx, now)
		expectErr(t, err)
	})

	t.Run("保存したあとの再読み取り", func(t *testing.T) {
		db := openTestDB(t)
		tickets := NewTicketRepository(db)
		ctx := context.Background()
		now := time.Date(2026, 12, 14, 9, 0, 0, 0, time.UTC)
		working := sampleTicket("work-1", entity.TicketInProgress)
		working.AssigneeID = "agent-1"
		if _, err := tickets.Save(ctx, working); err != nil {
			t.Fatal(err)
		}
		if _, err := tickets.Save(ctx, sampleTicket("open-1", entity.TicketOpen)); err != nil {
			t.Fatal(err)
		}
		if err := db.Create(&agentStatusRow{UserID: "agent-1", Status: string(entity.AgentBusy), UpdatedAt: now}).Error; err != nil {
			t.Fatal(err)
		}
		failOn(t, db, func(tx *gorm.DB) bool {
			sql := strings.ToUpper(tx.Statement.SQL.String())
			return tx.Statement.Table == "tickets" && strings.Contains(sql, "SELECT") && !strings.Contains(sql, "FOR UPDATE")
		})
		_, err := tickets.Release(ctx, "work-1", 4, now)
		expectErr(t, err)
		_, err = tickets.UpdateSeverity(ctx, "open-1", 4, 80, "広がった", "admin-1", now)
		expectErr(t, err)
		_, err = NewAgentStatusRepository(db).GoOffline(ctx, "agent-1", now, func(entity.Ticket) (int, error) { return 4, nil })
		expectErr(t, err)
	})
}

func TestRowsDisappearAfterLock(t *testing.T) {
	db := openTestDB(t)
	if err := db.Exec("SET statement_timeout = '3s'").Error; err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Exec("SET statement_timeout = 0").Error })
	tickets := NewTicketRepository(db)
	ctx := context.Background()
	now := time.Date(2026, 12, 14, 10, 0, 0, 0, time.UTC)
	working := sampleTicket("work-1", entity.TicketInProgress)
	working.AssigneeID = "agent-1"
	if _, err := tickets.Save(ctx, working); err != nil {
		t.Fatal(err)
	}
	if _, err := tickets.Save(ctx, sampleTicket("open-1", entity.TicketOpen)); err != nil {
		t.Fatal(err)
	}
	if err := db.Create(&agentStatusRow{UserID: "agent-1", Status: string(entity.AgentBusy), UpdatedAt: now}).Error; err != nil {
		t.Fatal(err)
	}
	flipLockedTicket(t, db)
	_, err := tickets.Release(ctx, "work-1", 4, now)
	if !errors.Is(err, port.ErrNotInProgress) {
		t.Fatalf("got %v, want %v", err, port.ErrNotInProgress)
	}
	_, err = tickets.UpdateSeverity(ctx, "open-1", 4, 80, "広がった", "admin-1", now)
	if !errors.Is(err, port.ErrSeverityClosed) {
		t.Fatalf("got %v, want %v", err, port.ErrSeverityClosed)
	}
	released, err := NewAgentStatusRepository(db).GoOffline(ctx, "agent-1", now, func(entity.Ticket) (int, error) { return 4, nil })
	if err != nil || len(released) != 0 {
		t.Fatalf("消えた行を戻している: %+v %v", released, err)
	}
}

func TestMigrateRejectsClosedDatabase(t *testing.T) {
	raw := os.Getenv("TEST_DATABASE_URL")
	if raw == "" {
		t.Skip("TEST_DATABASE_URL が無い")
	}
	conn, err := Connect(raw)
	if err != nil {
		t.Fatal(err)
	}
	sqlDB, err := conn.DB()
	if err != nil {
		t.Fatal(err)
	}
	if err := sqlDB.Close(); err != nil {
		t.Fatal(err)
	}
	if err := MigrateTickets(conn); err == nil {
		t.Fatal("閉じた接続でチケットのテーブルを作れてしまった")
	}
	if err := MigrateDemoRuns(conn); err == nil {
		t.Fatal("閉じた接続でデモのテーブルを作れてしまった")
	}
}

func isUpdate(sql string) bool {
	return strings.HasPrefix(strings.TrimSpace(sql), "UPDATE")
}

func expectErr(t *testing.T, err error) {
	t.Helper()
	if err == nil {
		t.Fatal("エラーになっていない")
	}
}

func failOn(t *testing.T, db *gorm.DB, match func(*gorm.DB) bool) {
	t.Helper()
	const name = "repository-test-fail"
	var depth int
	hook := func(tx *gorm.DB) {
		if depth > 0 || tx.Statement == nil || !match(tx) {
			return
		}
		depth++
		defer func() { depth-- }()
		tx.AddError(errors.New("forced"))
	}
	register(t, db, name, hook)
}

func flipLockedTicket(t *testing.T, db *gorm.DB) {
	t.Helper()
	const name = "repository-test-flip"
	var depth int
	hook := func(tx *gorm.DB) {
		if depth > 0 || tx.Statement == nil {
			return
		}
		if tx.Statement.Table != "tickets" {
			return
		}
		if _, locked := tx.Statement.Clauses["FOR"]; !locked {
			return
		}
		depth++
		defer func() { depth-- }()
		_, _ = tx.Statement.ConnPool.ExecContext(tx.Statement.Context, "UPDATE tickets SET status = 'closed' WHERE status IN ('in_progress', 'open')")
	}
	register(t, db, name, hook)
}

func register(t *testing.T, db *gorm.DB, name string, hook func(*gorm.DB)) {
	t.Helper()
	type callback struct {
		register func(string, func(*gorm.DB)) error
		remove   func(string) error
	}
	callbacks := []callback{
		{db.Callback().Create().After("gorm:create").Register, db.Callback().Create().Remove},
		{db.Callback().Query().After("gorm:query").Register, db.Callback().Query().Remove},
		{db.Callback().Update().After("gorm:update").Register, db.Callback().Update().Remove},
		{db.Callback().Delete().After("gorm:delete").Register, db.Callback().Delete().Remove},
		{db.Callback().Row().After("gorm:row").Register, db.Callback().Row().Remove},
		{db.Callback().Raw().After("gorm:raw").Register, db.Callback().Raw().Remove},
	}
	for _, callback := range callbacks {
		if err := callback.register(name, hook); err != nil {
			t.Fatal(err)
		}
	}
	t.Cleanup(func() {
		for _, callback := range callbacks {
			_ = callback.remove(name)
		}
	})
}
