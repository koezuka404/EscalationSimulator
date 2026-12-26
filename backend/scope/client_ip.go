package scope

import "context"

// 接続元を context に入れるときの鍵。外からは見えない型にする
type clientIPKey struct{}

// 接続元を、この操作の続きから読めるように残す
func WithClientIP(ctx context.Context, ip string) context.Context {
	return context.WithValue(ctx, clientIPKey{}, ip)
}

// この操作の接続元を返す
// 残していなければ空文字
func ClientIP(ctx context.Context) string {
	ip, _ := ctx.Value(clientIPKey{}).(string)
	return ip
}
