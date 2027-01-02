package domain

import (
	"slices"

	"github.com/google/uuid"

	"github.com/monaco/monaco/apps/backend/internal/modules/ledger/contract"
	"github.com/monaco/monaco/apps/backend/internal/platform/errs"
)

type Posting struct {
	contract.Txn
	CabalID uuid.UUID
	Owners  []contract.Owner
}

func NewPosting(txn contract.Txn) (Posting, error) {
	posting := Posting{Txn: txn}
	if len(txn.Entries) == 0 {
		return Posting{}, invalidPosting(txn, "has no entries")
	}
	sums := map[string]contract.Amount{}
	for _, entry := range txn.Entries {
		if entry.Amount.IsZero() {
			return Posting{}, invalidPosting(txn, "has a zero entry on "+string(entry.Account))
		}
		sums[entry.Asset] = sums[entry.Asset].Add(entry.Amount)
		if slices.Contains(posting.Owners, entry.Owner) {
			continue
		}
		posting.Owners = append(posting.Owners, entry.Owner)
		if entry.Owner.Kind != contract.CabalOwner {
			continue
		}
		if posting.CabalID != uuid.Nil {
			return Posting{}, invalidPosting(txn, "touches two cabals")
		}
		posting.CabalID = entry.Owner.ID
	}
	for asset, sum := range sums {
		if !sum.IsZero() {
			return Posting{}, invalidPosting(txn, "is off by "+sum.String()+" of "+asset)
		}
	}
	return posting, nil
}

func invalidPosting(txn contract.Txn, problem string) error {
	return errs.NewCode(errs.Internal, contract.InvalidPosting, string(txn.Kind)+" "+problem)
}
