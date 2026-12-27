package scope

import (
	"context"
	"testing"
)

func TestClientIPKeepsTheAddress(t *testing.T) {
	if got := ClientIP(context.Background()); got != "" {
		t.Fatalf("接続元が無いのに返している: %q", got)
	}
	ctx := WithClientIP(context.Background(), "203.0.113.10")
	if got := ClientIP(ctx); got != "203.0.113.10" {
		t.Fatalf("接続元が違う: %q", got)
	}
}

func TestProcessKeepsTheLifetime(t *testing.T) {
	if got := Process(context.Background()); got == nil {
		t.Fatal("生存期間が無いときに空を返している")
	}
	life, cancel := context.WithCancel(context.Background())
	defer cancel()
	ctx := WithProcess(context.Background(), life)
	if got := Process(ctx); got != life {
		t.Fatal("残した生存期間を返していない")
	}
}
