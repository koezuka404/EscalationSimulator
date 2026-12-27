package crypto

import (
	"errors"
	"testing"
	"time"

	"github.com/golang-jwt/jwt/v5"
)

func TestBcryptHashesAndMatchesThePassword(t *testing.T) {
	passwords := NewBcrypt(10)
	hash, err := passwords.Hash("correct-password")
	if err != nil || hash == "" || hash == "correct-password" {
		t.Fatalf("ハッシュにできていない: %q %v", hash, err)
	}
	if !passwords.Matches(hash, "correct-password") {
		t.Fatal("同じパスワードを一致にしていない")
	}
	if passwords.Matches(hash, "wrong-password") {
		t.Fatal("違うパスワードを一致にしている")
	}
	if _, err := passwords.Hash(string(make([]byte, 73))); err == nil {
		t.Fatal("長すぎるパスワードを受けている")
	}
	if _, err := NewBcrypt(32).Hash("correct-password"); err == nil {
		t.Fatal("使えない強さを受けている")
	}
}

func TestAccessTokensIssueAndParseTheUser(t *testing.T) {
	tokens := NewAccessTokens([]byte("0123456789abcdef0123456789abcdef"), "escalator-api", "escalator-client", time.Minute)
	now := time.Now()
	raw, expiresAt, err := tokens.Issue("user-1", 3, now)
	if err != nil || raw == "" {
		t.Fatalf("発行できていない: %q %v", raw, err)
	}
	if expiresAt.Before(now) || expiresAt.After(now.Add(2*time.Minute)) {
		t.Fatalf("期限が違う: %s", expiresAt)
	}
	userID, version, err := tokens.Parse(raw)
	if err != nil || userID != "user-1" || version != 3 {
		t.Fatalf("発行した印を読めていない: %q %d %v", userID, version, err)
	}

	original := signToken
	signToken = func(accessClaims, []byte) (string, error) {
		return "", errors.New("署名できない")
	}
	t.Cleanup(func() { signToken = original })
	if _, _, err := tokens.Issue("user-1", 3, now); err == nil {
		t.Fatal("署名できない発行を成功にしている")
	}
}

func TestAccessTokensRejectUnusableTokens(t *testing.T) {
	secret := []byte("0123456789abcdef0123456789abcdef")
	tokens := NewAccessTokens(secret, "escalator-api", "escalator-client", time.Minute)
	now := time.Now()

	if _, _, err := tokens.Parse("not-a-token"); err == nil {
		t.Fatal("壊れた印を受けている")
	}

	other := NewAccessTokens([]byte("ffffffffffffffffffffffffffffffff"), "escalator-api", "escalator-client", time.Minute)
	raw, _, err := other.Issue("user-1", 1, now)
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err := tokens.Parse(raw); err == nil {
		t.Fatal("違う秘密の印を受けている")
	}

	wrongIssuer := NewAccessTokens(secret, "other-api", "escalator-client", time.Minute)
	raw, _, err = wrongIssuer.Issue("user-1", 1, now)
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err := tokens.Parse(raw); err == nil {
		t.Fatal("違う発行元の印を受けている")
	}

	wrongAudience := NewAccessTokens(secret, "escalator-api", "other-client", time.Minute)
	raw, _, err = wrongAudience.Issue("user-1", 1, now)
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err := tokens.Parse(raw); err == nil {
		t.Fatal("違う相手の印を受けている")
	}

	raw, _, err = tokens.Issue("user-1", 1, now.Add(-2*time.Minute))
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err := tokens.Parse(raw); err == nil {
		t.Fatal("期限切れの印を受けている")
	}

	raw, _, err = tokens.Issue("", 1, now)
	if err != nil {
		t.Fatal(err)
	}
	userID, version, err := tokens.Parse(raw)
	if userID != "" || version != 0 {
		t.Fatalf("利用者のいない印から利用者を返している: %q %d %v", userID, version, err)
	}

	none := jwt.NewWithClaims(jwt.SigningMethodNone, accessClaims{
		RegisteredClaims: jwt.RegisteredClaims{
			Subject:   "user-1",
			Issuer:    "escalator-api",
			Audience:  jwt.ClaimStrings{"escalator-client"},
			ExpiresAt: jwt.NewNumericDate(now.Add(time.Minute)),
		},
	})
	raw, err = none.SignedString(jwt.UnsafeAllowNoneSignatureType)
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err := tokens.Parse(raw); err == nil {
		t.Fatal("署名の無い印を受けている")
	}

	otherMethod := jwt.NewWithClaims(jwt.SigningMethodHS384, accessClaims{
		RegisteredClaims: jwt.RegisteredClaims{
			Subject:   "user-1",
			Issuer:    "escalator-api",
			Audience:  jwt.ClaimStrings{"escalator-client"},
			ExpiresAt: jwt.NewNumericDate(now.Add(time.Minute)),
		},
	})
	raw, err = otherMethod.SignedString(secret)
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err := tokens.Parse(raw); err == nil {
		t.Fatal("違う署名方式の印を受けている")
	}

	if _, err := tokens.keyFor(&jwt.Token{Method: jwt.SigningMethodHS384}); err == nil {
		t.Fatal("違う署名方式の秘密を返している")
	}
	key, err := tokens.keyFor(&jwt.Token{Method: jwt.SigningMethodHS256})
	if err != nil {
		t.Fatal(err)
	}
	got, ok := key.([]byte)
	if !ok || string(got) != string(secret) {
		t.Fatal("署名の秘密を返していない")
	}
}

func TestSecretsMakeAndHashARefreshToken(t *testing.T) {
	raw, hash, err := (Secrets{}).New()
	if err != nil || raw == "" || hash == "" || raw == hash {
		t.Fatalf("再ログイン用の印を作れていない: %q %q %v", raw, hash, err)
	}
	if (Secrets{}).Hash(raw) != hash {
		t.Fatal("同じ印のハッシュが違う")
	}
	if (Secrets{}).Hash(raw+"x") == hash {
		t.Fatal("違う印が同じハッシュになっている")
	}

	original := readRandom
	readRandom = func([]byte) (int, error) {
		return 0, errors.New("作れない")
	}
	t.Cleanup(func() { readRandom = original })
	if _, _, err := (Secrets{}).New(); err == nil {
		t.Fatal("乱数を作れない印を成功にしている")
	}
}
