package repository

import (
	"os"
	"testing"

	"gorm.io/gorm"

	"escalator/db"
)

func openTestDB(t *testing.T) *gorm.DB {
	t.Helper()
	raw := os.Getenv("TEST_DATABASE_URL")
	if raw == "" {
		t.Skip("TEST_DATABASE_URL が無い")
	}
	conn, err := Connect(raw)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close(conn) })
	err = conn.Exec(`TRUNCATE TABLE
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
	return conn
}
