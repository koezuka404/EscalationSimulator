package db

import (
	"context"
	"testing"

	"gorm.io/gorm"
)

const testDatabaseURL = "postgres://escalator:escalator@127.0.0.1:5438/escalator?sslmode=disable"

func TestOpenConnectsAndRejectsABadAddress(t *testing.T) {
	conn, err := Open(testDatabaseURL)
	if err != nil || conn == nil {
		t.Fatalf("接続できていない: %v", err)
	}
	Close(conn)

	conn, err = Open("postgres://127.0.0.1:1/none?sslmode=disable")
	if err == nil || conn != nil {
		t.Fatal("届かない接続先を受けている")
	}

	original := openGorm
	openGorm = func(gorm.Dialector, ...gorm.Option) (*gorm.DB, error) {
		return &gorm.DB{Config: &gorm.Config{}}, nil
	}
	t.Cleanup(func() { openGorm = original })
	conn, err = Open(testDatabaseURL)
	if err == nil || conn != nil {
		t.Fatal("使えない接続を受けている")
	}
}

func TestCloseIgnoresAMissingConnection(t *testing.T) {
	Close(nil)
	Close(&gorm.DB{Config: &gorm.Config{}})

	conn, err := Open(testDatabaseURL)
	if err != nil {
		t.Fatal(err)
	}
	Close(conn)
}

func TestPingReportsWhetherTheDatabaseAnswers(t *testing.T) {
	conn, err := Open(testDatabaseURL)
	if err != nil {
		t.Fatal(err)
	}
	probe := NewProbe(conn)
	if err := probe.Ping(context.Background()); err != nil {
		t.Fatalf("応答を確認できていない: %v", err)
	}

	if err := NewProbe(&gorm.DB{Config: &gorm.Config{}}).Ping(context.Background()); err == nil {
		t.Fatal("接続の無い確認を成功にしている")
	}

	Close(conn)
	if err := probe.Ping(context.Background()); err == nil {
		t.Fatal("閉じた接続の確認を成功にしている")
	}
}
