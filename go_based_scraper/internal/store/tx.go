package store

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

// DB is what a query needs: the pool, or a transaction when several writes must
// succeed or fail together.
type DB interface {
	Begin(ctx context.Context) (pgx.Tx, error)
	Exec(ctx context.Context, sql string, args ...any) (pgconn.CommandTag, error)
	Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error)
	QueryRow(ctx context.Context, sql string, args ...any) pgx.Row
	SendBatch(ctx context.Context, b *pgx.Batch) pgx.BatchResults
}

// InTx runs job in one transaction: everything it wrote is saved, or on an error
// nothing is.
func (p *Pool) InTx(ctx context.Context, job func(tx pgx.Tx) error) error {
	return pgx.BeginFunc(ctx, p, job)
}

// errNotNow rolls a RunOnce transaction back without being a failure.
var errNotNow = errors.New("nothing to do")

// RunOnce runs job unless the task already ran at or after since, and records the
// run in daily_tasks. The record and the job's writes are one transaction, so a
// task is never marked done without its work, or done twice: a second caller
// waits for the first and then sees its record, also across restarts. job
// reports whether it did anything; when it did not, the task stays open.
func RunOnce(ctx context.Context, p *Pool, task string, since time.Time, job func(tx pgx.Tx) (bool, error)) (bool, error) {
	err := p.InTx(ctx, func(tx pgx.Tx) error {
		tag, err := tx.Exec(ctx, "INSERT INTO daily_tasks (task_name, last_run_date) VALUES ($1, now()) "+
			"ON CONFLICT (task_name) DO UPDATE SET last_run_date = now() "+
			"WHERE daily_tasks.last_run_date IS NULL OR daily_tasks.last_run_date < $2", task, since)
		if err != nil {
			return fmt.Errorf("claim task %s: %w", task, err)
		}
		if tag.RowsAffected() == 0 {
			return errNotNow
		}
		worked, err := job(tx)
		if err == nil && !worked {
			return errNotNow
		}
		return err
	})
	if errors.Is(err, errNotNow) {
		return false, nil
	}
	return err == nil, err
}
