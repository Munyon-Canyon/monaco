package poller

import (
	"context"
	"fmt"
	"log/slog"
	"sync"
	"time"

	"github.com/monaco/monaco/apps/backend/internal/platform/clock"
	"github.com/monaco/monaco/apps/backend/internal/platform/db"
	"github.com/monaco/monaco/apps/backend/internal/platform/errs"
)

const (
	leaderName      = "worker"
	checkLeadEvery  = 5 * time.Second
	checkLeadWithin = 5 * time.Second
)

type Job struct {
	Name  string
	Every time.Duration
	Run   func(ctx context.Context) error
}

type Runner struct {
	UoW *db.UnitOfWork
	Log *slog.Logger
}

func (r Runner) Run(ctx context.Context, prepare func(ctx context.Context) ([]Job, error)) {
	for ctx.Err() == nil {
		if err := r.lead(ctx, prepare); err != nil && ctx.Err() == nil {
			r.Log.ErrorContext(ctx, "worker stopped leading", slog.Any("error", err))
		}
		_ = clock.Wait(ctx, checkLeadEvery)
	}
}

func (r Runner) lead(ctx context.Context, prepare func(ctx context.Context) ([]Job, error)) error {
	lead, isLeader, err := r.UoW.TryLead(ctx, leaderName)
	if err != nil || !isLeader {
		return err
	}
	defer lead.Release(ctx)
	jobs, err := prepare(ctx)
	if err != nil {
		return errs.Wrap(err, "prepare jobs")
	}
	r.Log.InfoContext(ctx, "worker leads", slog.Int("jobs", len(jobs)))
	leading, stop := context.WithCancel(ctx)
	var running sync.WaitGroup
	defer running.Wait()
	defer stop()
	for _, job := range jobs {
		running.Go(func() { r.repeat(leading, job) })
	}
	for {
		if err := clock.Wait(ctx, checkLeadEvery); err != nil {
			return err
		}
		if err := checkLead(ctx, lead); err != nil {
			return err
		}
	}
}

func checkLead(ctx context.Context, lead db.Leadership) error {
	ctx, cancel := context.WithTimeout(ctx, checkLeadWithin)
	defer cancel()
	return lead.Check(ctx)
}

func (r Runner) repeat(ctx context.Context, job Job) {
	for ctx.Err() == nil {
		if err := Safely(func() error { return job.Run(ctx) }); err != nil && ctx.Err() == nil {
			r.Log.ErrorContext(ctx, "job failed", slog.String("job", job.Name), slog.Any("error", err))
		}
		_ = clock.Wait(ctx, job.Every)
	}
}

func Safely(run func() error) (err error) {
	defer func() {
		if cause := recover(); cause != nil {
			err = errs.New(errs.Internal, fmt.Sprintf("panic: %v", cause))
		}
	}()
	return run()
}
