package crypto

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"time"

	"github.com/golang-jwt/jwt/v5"
)

// 短い期限のログイン用トークンを作る道具
type AccessTokens struct {
	//署名に使う秘密。外には出さない
	secret []byte
	//このサーバーが発行したことを示す名前
	issuer string
	//このトークンを使ってよい相手
	audience string
	//発行してから使えなくなるまでの時間
	ttl time.Duration
}

func NewAccessTokens(secret []byte, issuer, audience string, ttl time.Duration) *AccessTokens {
	return &AccessTokens{secret: secret, issuer: issuer, audience: audience, ttl: ttl}
}

// ログイン用トークンに署名する処理。通常は HS256 を使う
var signToken = func(claims accessClaims, secret []byte) (string, error) {
	return jwt.NewWithClaims(jwt.SigningMethodHS256, claims).SignedString(secret)
}

// 推測しにくい値を作る処理。通常は暗号用の乱数を使う
var readRandom = rand.Read

// トークンの中に入れる項目
type accessClaims struct {
	//認証の版。利用者の版と違えば、古いログインとして扱う
	Ver int `json:"ver"`
	jwt.RegisteredClaims
}

// ログイン用トークンを発行する
// 中身は利用者ID、認証の版、発行時刻、期限。秘密で署名する
func (t *AccessTokens) Issue(userID string, authVersion int, now time.Time) (string, time.Time, error) {
	expiresAt := now.Add(t.ttl)
	claims := accessClaims{
		Ver: authVersion,
		RegisteredClaims: jwt.RegisteredClaims{
			Subject:   userID,
			Issuer:    t.issuer,
			Audience:  jwt.ClaimStrings{t.audience},
			IssuedAt:  jwt.NewNumericDate(now),
			ExpiresAt: jwt.NewNumericDate(expiresAt),
		},
	}
	signed, err := signToken(claims, t.secret)
	if err != nil {
		return "", time.Time{}, err
	}
	return signed, expiresAt, nil
}

// ログイン用トークンから利用者IDと認証の版を取る
// 署名、発行者、相手、期限、方式のどれかが違えば失敗する
func (t *AccessTokens) Parse(raw string) (string, int, error) {
	claims := &accessClaims{}
	parsed, err := jwt.ParseWithClaims(raw, claims, t.keyFor, jwt.WithIssuer(t.issuer), jwt.WithAudience(t.audience), jwt.WithValidMethods([]string{jwt.SigningMethodHS256.Alg()}))
	//読めない、期限切れ、利用者IDが空、のどれでも失敗にする
	if err != nil || parsed == nil || !parsed.Valid || claims.Subject == "" {
		return "", 0, err
	}
	return claims.Subject, claims.Ver, nil
}

// 署名の確認に使う秘密を返す
// 想定している署名方式以外は受け付けない
func (t *AccessTokens) keyFor(token *jwt.Token) (any, error) {
	if token.Method != jwt.SigningMethodHS256 {
		return nil, errors.New("署名の方式が違います")
	}
	return t.secret, nil
}

// 再ログイン用の印を作る道具
type Secrets struct{}

// 再ログイン用の印と、そのハッシュを作る
// 画面には生の印を渡し、保存するのはハッシュだけ
func (Secrets) New() (raw, hash string, err error) {
	//推測しにくい32バイトを作る
	buf := make([]byte, 32)
	if _, err = readRandom(buf); err != nil {
		return "", "", err
	}
	//URLやCookieに載せやすい文字にする
	raw = base64.RawURLEncoding.EncodeToString(buf)
	return raw, Secrets{}.Hash(raw), nil
}

// 印のハッシュを返す
// 同じ印なら同じハッシュになるので、保存した値と照合できる
func (Secrets) Hash(raw string) string {
	sum := sha256.Sum256([]byte(raw))
	return hex.EncodeToString(sum[:])
}
