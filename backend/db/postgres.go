package db

import (
	"context"
	"fmt"

	"gorm.io/driver/postgres"
	"gorm.io/gorm"
)

// データベースを開く処理。通常は GORM を使う
var openGorm = gorm.Open

// データベースへ接続する
// 接続できても、実際に使える状態かは続けて確かめる
func Open(databaseURL string) (*gorm.DB, error) {
	conn, err := openGorm(postgres.Open(databaseURL), &gorm.Config{})
	if err != nil {
		return nil, fmt.Errorf("データベースに接続できませんでした: %w", err)
	}
	if _, err := conn.DB(); err != nil {
		return nil, fmt.Errorf("データベースに接続できませんでした: %w", err)
	}
	return conn, nil
}

// データベースとの接続を切る
// 接続が無い、または取り出せないときは何もしない
func Close(conn *gorm.DB) {
	if conn == nil {
		return
	}
	sqlDB, err := conn.DB()
	if err != nil {
		return
	}
	sqlDB.Close()
}

// 健康確認からデータベースへ届くかを見る道具
type Probe struct {
	conn *gorm.DB
}

func NewProbe(conn *gorm.DB) Probe {
	return Probe{conn: conn}
}

// データベースが応答するか確かめる
func (p Probe) Ping(ctx context.Context) error {
	sqlDB, err := p.conn.DB()
	if err != nil {
		return fmt.Errorf("データベースに接続できませんでした: %w", err)
	}
	if err := sqlDB.PingContext(ctx); err != nil {
		return fmt.Errorf("データベースに接続できませんでした: %w", err)
	}
	return nil
}
