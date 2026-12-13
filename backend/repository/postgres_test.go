package repository

import (
	"os"
	"sync"
	"testing"

	"gorm.io/gorm"
)

var (
	testConnOnce sync.Once
	testConn     *gorm.DB
	testConnErr  error
)

func openTestDB(t *testing.T) *gorm.DB {
	t.Helper()
	raw := os.Getenv("TEST_DATABASE_URL")
	if raw == "" {
		t.Skip("TEST_DATABASE_URL が無い")
	}
	testConnOnce.Do(func() {
		testConn, testConnErr = Connect(raw)
	})
	if testConnErr != nil {
		t.Fatal(testConnErr)
	}
	err := testConn.Exec(`TRUNCATE TABLE
		ticket_comments,
		ticket_severity_histories,
		tickets,
		login_attempts,
		sessions,
		agent_statuses,
		users,
		demo_runs,
		audit_logs,
		api_request_logs,
		websocket_logs,
		customers
	RESTART IDENTITY CASCADE`).Error
	if err != nil {
		t.Fatal(err)
	}
	return testConn
}
