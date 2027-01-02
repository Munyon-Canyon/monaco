package app

import (
	"context"

	ledger "github.com/monaco/monaco/apps/backend/internal/modules/ledger/contract"
	"github.com/monaco/monaco/apps/backend/internal/platform/db"
)

type posting struct {
	op      ledger.Op
	entries []ledger.Entry
}

func newPosting(op ledger.Op) *posting { return &posting{op: op} }

func (p *posting) add(account ledger.Account, asset string, amount ledger.Amount) {
	if !amount.IsZero() {
		p.entries = append(p.entries, ledger.Entry{
			Owner: ledger.Cabal(p.op.CabalID), Account: account, Asset: asset, Amount: amount,
		})
	}
}

func (p *posting) receive(account ledger.Account, asset string, amount ledger.Amount) {
	p.add(ledger.External, asset, amount.Neg())
	p.add(account, asset, amount)
}

func (p *posting) post(ctx context.Context, tx *db.Tx, book ledger.Book, kind ledger.TxnKind) error {
	if len(p.entries) == 0 {
		return nil
	}
	return book.Post(ctx, tx, ledger.Txn{OpID: p.op.ID, Kind: kind, Entries: p.entries})
}
