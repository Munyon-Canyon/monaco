package domain_test

import (
	"strings"
	"testing"

	"github.com/monaco/monaco/apps/backend/internal/modules/ledger/contract"
	"github.com/monaco/monaco/apps/backend/internal/modules/ledger/domain"
)

func TestEveryDocumentedPathIsAllowedAndEndsWhereTheDocsSay(t *testing.T) {
	t.Parallel()
	for kind, paths := range map[contract.OpKind][]string{
		contract.OpDeposit:  {"credited"},
		contract.OpOnramp:   {"created opened confirmed", "created opened submitted", "created expired", "created opened cancelled"},
		contract.OpBounce:   {"detected signing submitted bounced", "detected signing submitted failed", "held"},
		contract.OpWithdraw: {"authorized created signing submitted confirmed", "created failed", "created signing failed"},
		contract.OpFund: {
			"created signing submitted landed settled", "created signing failed",
			"created signing submitted landed refunding landed refunding refunded",
		},
		contract.OpCashOut: {
			"queued selling paying signing submitted completed", "queued paying signing submitted paying signing submitted completed",
			"queued selling failed",
		},
		contract.OpRefund: {"signing submitted settled", "signing submitted failed"},
		contract.OpSwap: {
			"waiting created signing submitted confirmed", "waiting blocked", "blocked", "failed",
			"created signing submitted stuck confirmed", "created signing submitted stuck failed", "created signing failed",
		},
	} {
		for _, path := range paths {
			requirePath(t, kind, strings.Fields(path))
		}
	}
}

func requirePath(t *testing.T, kind contract.OpKind, path []string) {
	t.Helper()
	if !domain.CanOpen(kind, contract.OpStatus(path[0])) {
		t.Errorf("%s cannot open in %s", kind, path[0])
	}
	for i := 1; i < len(path); i++ {
		from, to := contract.OpStatus(path[i-1]), contract.OpStatus(path[i])
		isAllowed := domain.CanMove(kind, from, to)
		if to == contract.Signing {
			isAllowed = domain.CanSign(kind, from)
		}
		if from == contract.Signing && to == contract.Submitted {
			isAllowed = !domain.CanMove(kind, from, to)
		}
		if !isAllowed || domain.IsTerminal(kind, from) {
			t.Errorf("%s: %s to %s", kind, from, to)
		}
	}
	if last := contract.OpStatus(path[len(path)-1]); !domain.IsTerminal(kind, last) {
		t.Errorf("%s does not end in %s", kind, last)
	}
}

func TestOnlyBouncesAndRefundsAreRetried(t *testing.T) {
	t.Parallel()
	for kind, want := range map[contract.OpKind]bool{
		contract.OpBounce: true, contract.OpRefund: true, contract.OpSwap: false,
		contract.OpFund: false, contract.OpWithdraw: false, contract.OpCashOut: false,
	} {
		if domain.CanRetry(kind) != want {
			t.Errorf("%s retried: %v", kind, !want)
		}
		if domain.CanMove(kind, contract.Failed, contract.Signing) || domain.CanSign(kind, contract.Failed) {
			t.Errorf("a failed %s starts again without Retry", kind)
		}
	}
}
