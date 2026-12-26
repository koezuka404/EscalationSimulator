package middleware

import (
	"context"
	"errors"

	"escalator/port"
)

// 再ログイン用トークンのハッシュから、利用者番号を探す口
type RefreshLookup interface {
	FindUserIDByHash(ctx context.Context, tokenHash string) (string, error)
}

// 再発行の印から利用者番号を返す。無効な印は空にする
// 無効な印は失敗ではなく「利用者が分からない」として扱う
// 回数制限は、利用者が分かったときだけ数えればよいため
func UserIDFromRefresh(sessions RefreshLookup) func(context.Context, string) (string, error) {
	return func(ctx context.Context, tokenHash string) (string, error) {
		userID, err := sessions.FindUserIDByHash(ctx, tokenHash)
		if errors.Is(err, port.ErrInvalidRefresh) {
			return "", nil
		}
		return userID, err
	}
}
