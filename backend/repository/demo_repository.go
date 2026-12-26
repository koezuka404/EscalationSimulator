package repository

import (
	"context"
	"errors"
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	"escalator/entity"
	"escalator/port"
)

// デモの1回分を、データベースの行として持つ
type demoRunRow struct {
	ID             string `gorm:"primaryKey"`
	StartedBy      string
	TotalCount     int
	IntervalSec    int
	Distribution   string
	Status         string `gorm:"index"`
	GeneratedCount int
	StartedAt      time.Time
	StoppedAt      *time.Time
}

func (demoRunRow) TableName() string { return "demo_runs" }

type demoRepository struct {
	db *gorm.DB
}

func NewDemoRepository(db *gorm.DB) port.DemoRepository {
	return &demoRepository{db: db}
}

func MigrateDemoRuns(db *gorm.DB) error {
	if err := db.AutoMigrate(&demoRunRow{}); err != nil {
		return err
	}
	//実行中の行は同時に1件だけにする。すでに同じ索引があれば作り直さない
	return db.Exec("CREATE UNIQUE INDEX IF NOT EXISTS demo_runs_one_running ON demo_runs (status) WHERE status = 'running'").Error
}

// 実行中のデモを1件だけ作り、すでに実行中なら拒否する
// 一意制約に当たったら ErrDemoRunning を返す
func (r *demoRepository) Start(ctx context.Context, run entity.DemoRun) (entity.DemoRun, error) {
	if run.ID == "" {
		run.ID = uuid.NewString()
	}
	row := demoRunRow{
		ID:           run.ID,
		StartedBy:    run.StartedBy,
		TotalCount:   run.TotalCount,
		IntervalSec:  run.IntervalSec,
		Distribution: run.Distribution,
		Status:       entity.DemoRunning,
		StartedAt:    run.StartedAt,
	}
	if err := r.db.WithContext(ctx).Create(&row).Error; err != nil {
		if isUniqueViolation(err) {
			//実行中の行がすでに1件ある
			return entity.DemoRun{}, port.ErrDemoRunning
		}
		return entity.DemoRun{}, err
	}
	return demoFromRow(row), nil
}

// 作った件数を1つ増やす実行中でなければ増やさない
// 行をロックしてから数えるので、同時に増やす処理が同じ件数を上書きしない
func (r *demoRepository) AddGenerated(ctx context.Context, id string) (entity.DemoRun, error) {
	return inTxResult(r.db, ctx, func(tx *gorm.DB) (entity.DemoRun, error) {
		var row demoRunRow
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).First(&row, "id = ?", id).Error; err != nil {
			return entity.DemoRun{}, err
		}
		if row.Status != entity.DemoRunning {
			//止めたあとに件数が増えないようにする
			return entity.DemoRun{}, port.ErrDemoNotRunning
		}
		row.GeneratedCount++
		if err := tx.Model(&demoRunRow{}).Where("id = ?", id).Update("generated_count", row.GeneratedCount).Error; err != nil {
			return entity.DemoRun{}, err
		}
		return demoFromRow(row), nil
	})
}

// 実行中のデモを完了か停止にするすでに止まっていれば変えない
// 更新できたときは true、すでに終わっていたときは false を返す
func (r *demoRepository) Finish(ctx context.Context, id, status string, at time.Time) (entity.DemoRun, bool, error) {
	result := r.db.WithContext(ctx).Model(&demoRunRow{}).
		Where("id = ? AND status = ?", id, entity.DemoRunning).
		Updates(map[string]any{
			"status":     status,
			"stopped_at": at,
		})
	if result.Error != nil {
		return entity.DemoRun{}, false, result.Error
	}
	var row demoRunRow
	if err := r.db.WithContext(ctx).First(&row, "id = ?", id).Error; err != nil {
		return entity.DemoRun{}, false, err
	}
	//RowsAffected が0なら、すでに実行中ではなかった
	return demoFromRow(row), result.RowsAffected > 0, nil
}

// 実行中のデモを止める実行中が無ければエラーにする
// 行をロックしてから止めるので、同時に止めようとした処理は待つ
func (r *demoRepository) StopRunning(ctx context.Context, at time.Time) (entity.DemoRun, error) {
	return inTxResult(r.db, ctx, func(tx *gorm.DB) (entity.DemoRun, error) {
		var row demoRunRow
		err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("status = ?", entity.DemoRunning).First(&row).Error
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return entity.DemoRun{}, port.ErrDemoNotRunning
		}
		if err != nil {
			return entity.DemoRun{}, err
		}
		row.Status = entity.DemoStopped
		row.StoppedAt = &at
		if err := tx.Model(&demoRunRow{}).Where("id = ?", row.ID).Updates(map[string]any{
			"status":     entity.DemoStopped,
			"stopped_at": at,
		}).Error; err != nil {
			return entity.DemoRun{}, err
		}
		return demoFromRow(row), nil
	})
}

// 起動時に、途中で残った実行中を停止にする
// 前回のプロセスが落ちて、実行中のまま残った行を片付ける
func (r *demoRepository) CloseInterrupted(ctx context.Context, at time.Time) error {
	return r.db.WithContext(ctx).Model(&demoRunRow{}).
		Where("status = ?", entity.DemoRunning).
		Updates(map[string]any{
			"status":     entity.DemoStopped,
			"stopped_at": at,
		}).Error
}

// 保存用の行を、画面や処理で使うデモに戻す
// 止めた時刻が空なら、まだ動いているものとしてゼロのままにする
func demoFromRow(row demoRunRow) entity.DemoRun {
	run := entity.DemoRun{
		ID:             row.ID,
		StartedBy:      row.StartedBy,
		TotalCount:     row.TotalCount,
		IntervalSec:    row.IntervalSec,
		Distribution:   row.Distribution,
		Status:         row.Status,
		GeneratedCount: row.GeneratedCount,
		StartedAt:      row.StartedAt,
	}
	if row.StoppedAt != nil {
		run.StoppedAt = *row.StoppedAt
	}
	return run
}
