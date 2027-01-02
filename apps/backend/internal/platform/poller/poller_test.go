package poller_test

import (
	"context"
	"log/slog"
	"testing"
	"time"

	"github.com/monaco/monaco/apps/backend/internal/platform/db"
	"github.com/monaco/monaco/apps/backend/internal/platform/poller"
	"github.com/monaco/monaco/apps/backend/internal/testkit"
)

func TestAStandbyWorkerPreparesNothingUntilItLeads(t *testing.T) {
	t.Parallel()
	runner := poller.Runner{UoW: db.New(testkit.DB(t)), Log: slog.New(slog.DiscardHandler)}
	run := func() (prepared chan struct{}, stop func()) {
		ctx, cancel := context.WithCancel(t.Context())
		prepared, stopped := make(chan struct{}), make(chan struct{})
		go func() {
			defer close(stopped)
			runner.Run(ctx, func(context.Context) ([]poller.Job, error) {
				close(prepared)
				return nil, nil
			})
		}()
		return prepared, func() { cancel(); <-stopped }
	}
	first, stopFirst := run()
	<-first
	second, stopSecond := run()
	defer stopSecond()
	aMoment, cancel := context.WithTimeout(t.Context(), time.Second)
	defer cancel()
	select {
	case <-second:
		t.Fatal("the standby prepared while another worker led")
	case <-aMoment.Done():
	}
	stopFirst()
	aWhile, cancel := context.WithTimeout(t.Context(), 30*time.Second)
	defer cancel()
	select {
	case <-second:
	case <-aWhile.Done():
		t.Fatal("the standby never took over")
	}
}
