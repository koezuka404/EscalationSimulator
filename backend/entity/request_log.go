package entity

import "time"

// 1回のHTTP操作の記録。あとから経路と結果を追うために残す
type RequestLogEntry struct {
	ID string
	//この操作に付けた番号。応答にも載せる
	RequestID string
	//操作した利用者。未ログインなら空
	UserID string
	//GET や POST などの方法
	Method string
	//呼ばれた経路
	Path string
	//返したHTTPの状態
	Status int
	//かかった時間。ミリ秒
	LatencyMS int
	//失敗したときの短い符号。成功なら空
	ErrorCode string
	CreatedAt time.Time
}
