package main

import (
	"context"
	"errors"
	"io"
	"net"
	"net/http"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"

	"escalator/job"
	"escalator/port"
	"escalator/usecase"
)

const (
	testDatabaseURL = "postgres://escalator:escalator@127.0.0.1:5438/escalator?sslmode=disable"
	testRedisURL    = "redis://127.0.0.1:6384/0"
)

func TestRunRejectsBrokenSettings(t *testing.T) {
	t.Setenv("APP_ENV", "staging")
	err := run()
	if err == nil || !strings.Contains(err.Error(), "設定を読み込めませんでした") {
		t.Fatalf("壊れた設定を通している: %v", err)
	}
}

func TestRunRejectsAnUnreachableDatabase(t *testing.T) {
	setRunEnv(t, freePort(t))
	t.Setenv("DATABASE_URL", "postgres://escalator:escalator@127.0.0.1:1/escalator?sslmode=disable&connect_timeout=1")
	if err := run(); err == nil {
		t.Fatal("届かないデータベースで起動している")
	}
}

func TestRunRejectsAnUnreachableRedis(t *testing.T) {
	setRunEnv(t, freePort(t))
	t.Setenv("REDIS_URL", "redis://127.0.0.1:1/0")
	if err := run(); err == nil {
		t.Fatal("届かない待ち順の保存先で起動している")
	}
}

func TestRunStopsWhenThePortIsTaken(t *testing.T) {
	port := freePort(t)
	ln, err := net.Listen("tcp", ":"+port)
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	setRunEnv(t, port)
	err = run()
	if err == nil || !strings.Contains(err.Error(), "サーバーを起動できませんでした") {
		t.Fatalf("使われている入口で起動している: %v", err)
	}
}

func TestRunSeedsAndStopsOnInterrupt(t *testing.T) {
	port := freePort(t)
	setRunEnv(t, port)
	t.Setenv("SEED_SAMPLE_DATA", "true")
	err := serveUntil(t, port, func() {
		interrupt(t)
	})
	if err != nil {
		t.Fatalf("停止の合図で終われていない: %v", err)
	}
}

func TestRunSkipsSeedOutsideDevelopment(t *testing.T) {
	port := freePort(t)
	setRunEnv(t, port)
	t.Setenv("APP_ENV", "production")
	t.Setenv("COOKIE_SECURE", "true")
	t.Setenv("CORS_ALLOWED_ORIGIN", "https://localhost:5180")
	t.Setenv("SEED_SAMPLE_DATA", "false")
	err := serveUntil(t, port, func() {
		interrupt(t)
	})
	if err != nil {
		t.Fatalf("見本を入れない起動が止まれていない: %v", err)
	}
}

func TestRunReportsAShutdownTimeout(t *testing.T) {
	port := freePort(t)
	setRunEnv(t, port)
	var conn net.Conn
	err := serveUntil(t, port, func() {
		var dialErr error
		conn, dialErr = net.Dial("tcp", "127.0.0.1:"+port)
		if dialErr != nil {
			t.Fatal(dialErr)
		}
		if _, writeErr := io.WriteString(conn, "GET /api/health HTTP/1.1\r\nHost: localhost\r\n"); writeErr != nil {
			t.Fatal(writeErr)
		}
		interrupt(t)
	})
	if conn != nil {
		conn.Close()
	}
	if err == nil || !strings.Contains(err.Error(), "サーバーを停止できませんでした") {
		t.Fatalf("止まらない接続を待たずに終えている: %v", err)
	}
}

func TestRunStopsWhenSeedFails(t *testing.T) {
	original := runSeed
	runSeed = func(context.Context, port.CustomerRepository, port.UserRepository, string, port.PasswordHasher) error {
		return errors.New("入れられない")
	}
	t.Cleanup(func() { runSeed = original })
	setRunEnv(t, freePort(t))
	t.Setenv("SEED_SAMPLE_DATA", "true")
	if err := run(); err == nil || err.Error() != "入れられない" {
		t.Fatalf("見本を入れられない起動を続けている: %v", err)
	}
}

func TestRunStopsWhenJobsFail(t *testing.T) {
	original := startJobs
	startJobs = func(context.Context, *usecase.RunDemo, *job.RecalcPriority, *job.ReleaseDisconnectedAgent) (func(), error) {
		return nil, errors.New("始められない")
	}
	t.Cleanup(func() { startJobs = original })
	setRunEnv(t, freePort(t))
	if err := run(); err == nil || err.Error() != "始められない" {
		t.Fatalf("定期処理を始められない起動を続けている: %v", err)
	}
}

func TestMainStopsWhenStartupFails(t *testing.T) {
	if os.Getenv("ESCALATOR_MAIN_HELPER") == "fail" {
		main()
		return
	}
	cmd := helperCommand(t, "TestMainStopsWhenStartupFails", "fail")
	cmd.Env = append(cmd.Env, "APP_ENV=staging")
	err := cmd.Run()
	if err == nil {
		t.Fatal("失敗した起動を成功で終えている")
	}
}

func TestMainReturnsWhenTheServerStops(t *testing.T) {
	if os.Getenv("ESCALATOR_MAIN_HELPER") == "ok" {
		main()
		return
	}
	port := freePort(t)
	cmd := helperCommand(t, "TestMainReturnsWhenTheServerStops", "ok")
	cmd.Env = append(cmd.Env,
		"APP_ENV=development",
		"HTTP_PORT="+port,
		"DATABASE_URL="+testDatabaseURL,
		"REDIS_URL="+testRedisURL,
		"JWT_SECRET=change-me-use-at-least-32-bytes!!",
		"BCRYPT_COST=10",
		"COOKIE_SECURE=false",
		"CORS_ALLOWED_ORIGIN=http://localhost:5180",
		"SEED_SAMPLE_DATA=false",
	)
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if cmd.Process != nil {
			_ = cmd.Process.Kill()
		}
	})
	waitHealth(t, port)
	if err := cmd.Process.Signal(syscall.SIGTERM); err != nil {
		t.Fatal(err)
	}
	done := make(chan error, 1)
	go func() { done <- cmd.Wait() }()
	select {
	case err := <-done:
		if err != nil {
			t.Fatalf("停止の合図で main が終わっていない: %v", err)
		}
	case <-time.After(10 * time.Second):
		_ = cmd.Process.Kill()
		t.Fatal("停止の合図で main が終わっていない")
	}
}

func helperCommand(t *testing.T, name, mode string) *exec.Cmd {
	t.Helper()
	cmd := exec.Command(os.Args[0], "-test.run=^"+name+"$", "-test.count=1")
	cmd.Env = append(os.Environ(), "ESCALATOR_MAIN_HELPER="+mode)
	return cmd
}

func setRunEnv(t *testing.T, port string) {
	t.Helper()
	t.Setenv("APP_ENV", "development")
	t.Setenv("HTTP_PORT", port)
	t.Setenv("DATABASE_URL", testDatabaseURL)
	t.Setenv("REDIS_URL", testRedisURL)
	t.Setenv("JWT_SECRET", "change-me-use-at-least-32-bytes!!")
	t.Setenv("JWT_ISSUER", "escalator-api")
	t.Setenv("JWT_AUDIENCE", "escalator-client")
	t.Setenv("ACCESS_TOKEN_TTL_MINUTES", "15")
	t.Setenv("REFRESH_TOKEN_TTL_MINUTES", "30")
	t.Setenv("BCRYPT_COST", "10")
	t.Setenv("COOKIE_SECURE", "false")
	t.Setenv("CORS_ALLOWED_ORIGIN", "http://localhost:5180")
	t.Setenv("SEED_SAMPLE_DATA", "false")
	t.Setenv("SAMPLE_USER_PASSWORD", "")
	t.Setenv("PRIORITY_RECALC_SECONDS", "30")
}

func serveUntil(t *testing.T, port string, stop func()) error {
	t.Helper()
	done := make(chan error, 1)
	go func() { done <- run() }()
	if !healthy(port, 45*time.Second) {
		_ = syscall.Kill(os.Getpid(), syscall.SIGTERM)
		select {
		case <-done:
		case <-time.After(12 * time.Second):
		}
		t.Fatal("起動を待てなかった")
	}
	stop()
	select {
	case err := <-done:
		return err
	case <-time.After(12 * time.Second):
		t.Fatal("起動した処理が終わっていない")
		return nil
	}
}

func waitHealth(t *testing.T, port string) {
	t.Helper()
	if !healthy(port, 45*time.Second) {
		t.Fatal("起動を待てなかった")
	}
}

func healthy(port string, wait time.Duration) bool {
	deadline := time.Now().Add(wait)
	url := "http://127.0.0.1:" + port + "/api/health"
	for time.Now().Before(deadline) {
		resp, err := http.Get(url)
		if err == nil {
			_, _ = io.Copy(io.Discard, resp.Body)
			resp.Body.Close()
			if resp.StatusCode == http.StatusOK {
				return true
			}
		}
		time.Sleep(50 * time.Millisecond)
	}
	return false
}

func interrupt(t *testing.T) {
	t.Helper()
	if err := syscall.Kill(os.Getpid(), syscall.SIGTERM); err != nil {
		t.Fatal(err)
	}
}

func freePort(t *testing.T) string {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	port := ln.Addr().(*net.TCPAddr).Port
	if err := ln.Close(); err != nil {
		t.Fatal(err)
	}
	return strconv.Itoa(port)
}
