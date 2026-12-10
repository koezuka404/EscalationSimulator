package repository

import (
	"context"
	"errors"
	"testing"
	"time"

	"escalator/entity"
	"escalator/port"
)

func TestCustomerMissing(t *testing.T) {
	repo := NewCustomerRepository(openTestDB(t))
	ctx := context.Background()
	_, err := repo.FindByID(ctx, "missing")
	if !errors.Is(err, port.ErrCustomerNotFound) {
		t.Fatalf("got %v, want %v", err, port.ErrCustomerNotFound)
	}
	err = repo.Update(ctx, entity.Customer{ID: "missing", Name: "無い", Plan: entity.PlanFree, SLAMinutes: 120})
	if !errors.Is(err, port.ErrCustomerNotFound) {
		t.Fatalf("got %v, want %v", err, port.ErrCustomerNotFound)
	}
}

func TestCustomerSaveAndFind(t *testing.T) {
	repo := NewCustomerRepository(openTestDB(t))
	ctx := context.Background()
	saved, err := repo.Save(ctx, entity.Customer{Name: "無料", Plan: entity.PlanFree, SLAMinutes: 120})
	if err != nil {
		t.Fatal(err)
	}
	if saved.ID == "" || saved.Name != "無料" || saved.Plan != entity.PlanFree || saved.SLAMinutes != 120 {
		t.Fatalf("保存が違う: %+v", saved)
	}
	got, err := repo.FindByID(ctx, saved.ID)
	if err != nil {
		t.Fatal(err)
	}
	if got != saved {
		t.Fatalf("見つけた顧客が違う: %+v", got)
	}

	kept, err := repo.Save(ctx, entity.Customer{ID: "customer-1", Name: "上位", Plan: entity.PlanPro, SLAMinutes: 60})
	if err != nil {
		t.Fatal(err)
	}
	if kept.ID != "customer-1" {
		t.Fatalf("指定したIDを変えている: %+v", kept)
	}
}

func TestCustomerUpdate(t *testing.T) {
	repo := NewCustomerRepository(openTestDB(t))
	ctx := context.Background()
	saved, err := repo.Save(ctx, entity.Customer{ID: "customer-1", Name: "今", Plan: entity.PlanFree, SLAMinutes: 120})
	if err != nil {
		t.Fatal(err)
	}
	err = repo.Update(ctx, entity.Customer{ID: saved.ID, Name: "次", Plan: entity.PlanEnterprise, SLAMinutes: 15})
	if err != nil {
		t.Fatal(err)
	}
	got, err := repo.FindByID(ctx, saved.ID)
	if err != nil {
		t.Fatal(err)
	}
	if got.Name != "次" || got.Plan != entity.PlanEnterprise || got.SLAMinutes != 15 {
		t.Fatalf("更新が違う: %+v", got)
	}
}

func TestCustomerListOrdersByCreation(t *testing.T) {
	repo := NewCustomerRepository(openTestDB(t))
	ctx := context.Background()
	first, err := repo.Save(ctx, entity.Customer{Name: "先", Plan: entity.PlanFree, SLAMinutes: 120})
	if err != nil {
		t.Fatal(err)
	}
	time.Sleep(20 * time.Millisecond)
	second, err := repo.Save(ctx, entity.Customer{Name: "後", Plan: entity.PlanPro, SLAMinutes: 60})
	if err != nil {
		t.Fatal(err)
	}
	listed, err := repo.List(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if len(listed) != 2 || listed[0].ID != first.ID || listed[1].ID != second.ID {
		t.Fatalf("一覧の順が違う: %+v", listed)
	}
}
