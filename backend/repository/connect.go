package repository

import (
	"gorm.io/gorm"

	"escalator/db"
)

// データベースを開き、テーブルを作る
// 接続できてもテーブルを作れなければ、開いた接続を閉じて失敗を返す
func Connect(databaseURL string) (*gorm.DB, error) {
	conn, err := db.Open(databaseURL)
	if err != nil {
		return nil, err
	}
	if err := Migrate(conn); err != nil {
		//テーブル作成に失敗した接続を残すと、あとで使えない接続が増える
		db.Close(conn)
		return nil, err
	}
	return conn, nil
}
