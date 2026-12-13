package repository

import (
	"fmt"

	"gorm.io/gorm"
)

func Migrate(db *gorm.DB) error {
	steps := []struct {
		migrate func(*gorm.DB) error
		what    string
	}{
		{MigrateCustomers, "顧客用のテーブルを作成できませんでした"},
		{MigrateUsers, "利用者用のテーブルを作成できませんでした"},
		{MigrateSessions, "ログイン用のテーブルを作成できませんでした"},
		{MigrateTickets, "チケット用のテーブルを作成できませんでした"},
		{MigrateSeverityHistories, "緊急度の履歴用のテーブルを作成できませんでした"},
		{MigrateWorkNotes, "対応メモ用のテーブルを作成できませんでした"},
		{MigrateAgentStatuses, "担当者の稼働用のテーブルを作成できませんでした"},
		{MigrateDemoRuns, "デモ用のテーブルを作成できませんでした"},
		{MigrateAuditLogs, "操作の記録用のテーブルを作成できませんでした"},
		{MigrateRequestLogs, "受け付けた操作の記録用のテーブルを作成できませんでした"},
		{MigrateConnectionLogs, "常時接続の記録用のテーブルを作成できませんでした"},
		{MigrateLoginAttempts, "ログイン失敗の記録用のテーブルを作成できませんでした"},
	}
	for _, step := range steps {
		if err := step.migrate(db); err != nil {
			return fmt.Errorf("%s: %w", step.what, err)
		}
	}
	return nil
}
