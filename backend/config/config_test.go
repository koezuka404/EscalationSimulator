package config

import "testing"

func validEnv() map[string]string {
	return map[string]string{
		"APP_ENV":             "development",
		"JWT_SECRET":          "change-me-use-at-least-32-bytes!!",
		"CORS_ALLOWED_ORIGIN": "http://localhost:5180",
		"DATABASE_URL":        "postgres://escalator:escalator@localhost:5438/escalator?sslmode=disable",
		"REDIS_URL":           "redis://localhost:6384/0",
	}
}

func load(t *testing.T, env map[string]string) (*Config, error) {
	t.Helper()
	return LoadFromEnv(func(key string) string { return env[key] })
}

func TestDevelopmentDefaults(t *testing.T) {
	cfg, err := load(t, validEnv())
	if err != nil {
		t.Fatal(err)
	}
	if cfg.JWTIssuer != "escalator-api" || cfg.JWTAudience != "escalator-client" {
		t.Fatalf("issuer/audience: %s %s", cfg.JWTIssuer, cfg.JWTAudience)
	}
	if cfg.AccessTokenTTL.Minutes() != 15 {
		t.Fatalf("access ttl: %s", cfg.AccessTokenTTL)
	}
	if cfg.RefreshTokenTTL.Minutes() != 30 {
		t.Fatalf("refresh ttl: %s", cfg.RefreshTokenTTL)
	}
	if cfg.BcryptCost != 12 || cfg.CookieSecure {
		t.Fatalf("bcrypt/cookie: %d %v", cfg.BcryptCost, cfg.CookieSecure)
	}
	if cfg.LoginLock.Seconds() != 900 || cfg.PriorityRecalc.Seconds() != 30 || cfg.AgentDisconnectGrace.Seconds() != 300 {
		t.Fatalf("timers: lock=%s recalc=%s grace=%s", cfg.LoginLock, cfg.PriorityRecalc, cfg.AgentDisconnectGrace)
	}
	if cfg.RedisPubSubChannelPrefix != "escalator:notify:" {
		t.Fatal(cfg.RedisPubSubChannelPrefix)
	}
	if cfg.RefreshTokenCookieName != "escalator_refresh_token" || cfg.CSRFTokenCookieName != "escalator_csrf_token" {
		t.Fatal("cookie names")
	}
}

func TestProductionDefaults(t *testing.T) {
	env := validEnv()
	env["APP_ENV"] = "production"
	env["CORS_ALLOWED_ORIGIN"] = "https://support.example.com"
	cfg, err := load(t, env)
	if err != nil {
		t.Fatal(err)
	}
	if cfg.RefreshTokenTTL.Hours() != 14*24 {
		t.Fatalf("refresh ttl: %s", cfg.RefreshTokenTTL)
	}
	if !cfg.CookieSecure {
		t.Fatal("production cookie must be secure")
	}
	if cfg.LoginLock.Seconds() != 3600 {
		t.Fatalf("lock: %s", cfg.LoginLock)
	}
}

func TestRejectsMissingRequiredValues(t *testing.T) {
	env := validEnv()
	delete(env, "JWT_SECRET")
	if _, err := load(t, env); err == nil {
		t.Fatal("JWT_SECRET is required")
	}

	env = validEnv()
	env["JWT_SECRET"] = "short"
	if _, err := load(t, env); err == nil {
		t.Fatal("JWT_SECRET must be at least 32 bytes")
	}

	env = validEnv()
	delete(env, "CORS_ALLOWED_ORIGIN")
	if _, err := load(t, env); err == nil {
		t.Fatal("CORS_ALLOWED_ORIGIN is required")
	}
}

func TestProductionOriginMustBeHTTPS(t *testing.T) {
	env := validEnv()
	env["APP_ENV"] = "production"
	if _, err := load(t, env); err == nil {
		t.Fatal("production origin must be https")
	}
}

func TestLoadReadsTheProcessEnvironment(t *testing.T) {
	for key, value := range validEnv() {
		t.Setenv(key, value)
	}
	cfg, err := Load()
	if err != nil || cfg.DatabaseURL == "" || cfg.RedisURL == "" {
		t.Fatalf("環境変数から読めていない: %v", err)
	}
	if cfg.RefreshTokenMaxAge() != 30*60 {
		t.Fatalf("再ログインの秒数が違う: %d", cfg.RefreshTokenMaxAge())
	}
}

func TestLoadRejectsUnknownEnvironment(t *testing.T) {
	env := validEnv()
	env["APP_ENV"] = "staging"
	if _, err := load(t, env); err == nil {
		t.Fatal("知らない環境を受けている")
	}
}

func TestLoadUsesExplicitValues(t *testing.T) {
	env := validEnv()
	env["HTTP_PORT"] = "9090"
	env["REFRESH_TOKEN_TTL_MINUTES"] = "45"
	env["LOGIN_LOCK_SECONDS"] = "120"
	env["COOKIE_SECURE"] = "true"
	env["SEED_SAMPLE_DATA"] = "no"
	cfg, err := load(t, env)
	if err != nil {
		t.Fatal(err)
	}
	if cfg.HTTPPort != 9090 || cfg.RefreshTokenTTL.Minutes() != 45 || cfg.LoginLock.Seconds() != 120 {
		t.Fatalf("指定した値が違う: %+v", cfg)
	}
	if !cfg.CookieSecure || cfg.SeedSampleData {
		t.Fatalf("真偽値が違う: secure=%v seed=%v", cfg.CookieSecure, cfg.SeedSampleData)
	}

	env = validEnv()
	env["REFRESH_TOKEN_TTL_DAYS"] = "2"
	env["COOKIE_SECURE"] = "maybe"
	cfg, err = load(t, env)
	if err != nil {
		t.Fatal(err)
	}
	if cfg.RefreshTokenTTL.Hours() != 48 {
		t.Fatalf("日数の指定が違う: %s", cfg.RefreshTokenTTL)
	}
	if cfg.CookieSecure {
		t.Fatal("読めない真偽値で既定値を使っていない")
	}
}

func TestLoadRejectsOutOfRangeValues(t *testing.T) {
	cases := []struct {
		name  string
		key   string
		value string
	}{
		{name: "ポートが数字でない", key: "HTTP_PORT", value: "abc"},
		{name: "ポートが範囲外", key: "HTTP_PORT", value: "70000"},
		{name: "ログイン時間が0", key: "ACCESS_TOKEN_TTL_MINUTES", value: "0"},
		{name: "ログイン時間が長すぎる", key: "ACCESS_TOKEN_TTL_MINUTES", value: "1441"},
		{name: "再ログインがログインより短い", key: "REFRESH_TOKEN_TTL_MINUTES", value: "15"},
		{name: "ハッシュの強さが範囲外", key: "BCRYPT_COST", value: "9"},
		{name: "失敗回数が0", key: "LOGIN_MAX_FAILURES", value: "0"},
		{name: "停止秒数が0", key: "LOGIN_LOCK_SECONDS", value: "0"},
		{name: "点数のやり直しが0", key: "PRIORITY_RECALC_SECONDS", value: "0"},
		{name: "切断の待ちが0", key: "AGENT_DISCONNECT_GRACE_SECONDS", value: "0"},
		{name: "画面のアドレスに方式が無い", key: "CORS_ALLOWED_ORIGIN", value: "localhost:5180"},
	}
	for _, tc := range cases {
		env := validEnv()
		env[tc.key] = tc.value
		if _, err := load(t, env); err == nil {
			t.Fatalf("%s を受けている", tc.name)
		}
	}

	env := validEnv()
	delete(env, "DATABASE_URL")
	if _, err := load(t, env); err == nil {
		t.Fatal("データベースの接続先が無くても通している")
	}
	env = validEnv()
	env["DATABASE_URL"] = "localhost:5438"
	if _, err := load(t, env); err == nil {
		t.Fatal("形の違うデータベースの接続先を受けている")
	}
	env = validEnv()
	env["DATABASE_URL"] = "postgres://%zz"
	if _, err := load(t, env); err == nil {
		t.Fatal("読めないデータベースの接続先を受けている")
	}
	env = validEnv()
	delete(env, "REDIS_URL")
	if _, err := load(t, env); err == nil {
		t.Fatal("待ち順の保存先が無くても通している")
	}
	env = validEnv()
	env["REDIS_URL"] = "localhost:6384"
	if _, err := load(t, env); err == nil {
		t.Fatal("形の違う待ち順の保存先を受けている")
	}
	env = validEnv()
	env["REDIS_URL"] = "redis://%zz"
	if _, err := load(t, env); err == nil {
		t.Fatal("読めない待ち順の保存先を受けている")
	}

	env = validEnv()
	env["APP_ENV"] = "production"
	env["CORS_ALLOWED_ORIGIN"] = "https://support.example.com"
	env["COOKIE_SECURE"] = "false"
	if _, err := load(t, env); err == nil {
		t.Fatal("本番で保護しない Cookie を受けている")
	}
}

func TestValidateRejectsBlankNames(t *testing.T) {
	cfg, err := load(t, validEnv())
	if err != nil {
		t.Fatal(err)
	}
	cfg.JWTIssuer = " "
	cfg.JWTAudience = " "
	cfg.RefreshTokenCookieName = " "
	cfg.CSRFTokenCookieName = " "
	cfg.RedisPubSubChannelPrefix = " "
	if err := cfg.Validate(); err == nil {
		t.Fatal("空の名前を受けている")
	}
}
