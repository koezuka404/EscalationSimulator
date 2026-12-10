package usecase

import (
	"context"
	"errors"
	"testing"
)

func TestCheckHealth(t *testing.T) {
	health := NewCheckHealth(pingOK{}, pingOK{})
	if err := health.Execute(context.Background()); err != nil {
		t.Fatal(err)
	}
	sameAuthError(t, NewCheckHealth(pingFail{}, pingOK{}).Execute(context.Background()), ErrHealthDatabase)
	sameAuthError(t, NewCheckHealth(pingOK{}, pingFail{}).Execute(context.Background()), ErrHealthQueue)
	sameAuthError(t, NewCheckHealth(pingFail{}, pingFail{}).Execute(context.Background()), ErrHealthBoth)
}

type pingOK struct{}

func (pingOK) Ping(ctx context.Context) error { return nil }

type pingFail struct{}

func (pingFail) Ping(ctx context.Context) error { return errors.New("届かない") }
