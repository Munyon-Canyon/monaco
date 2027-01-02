package ledger

import (
	"time"

	"github.com/monaco/monaco/apps/backend/internal/modules/ledger/app"
	"github.com/monaco/monaco/apps/backend/internal/modules/ledger/contract"
	"github.com/monaco/monaco/apps/backend/internal/platform/db"
)

type Module struct {
	Store  contract.Store
	Reader contract.Reader
	Flows  contract.Flows
	Cycle  contract.Cycle
}

func New(uow *db.UnitOfWork, chain contract.Chain, now func() time.Time) Module {
	book := app.Ledger{}
	return Module{Store: book, Reader: book, Flows: book, Cycle: app.NewCycle(uow, chain, now)}
}
