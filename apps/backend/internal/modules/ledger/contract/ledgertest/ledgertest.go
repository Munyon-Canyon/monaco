package ledgertest

import (
	"context"
	"testing"

	"github.com/monaco/monaco/apps/backend/internal/platform/db"
	"github.com/monaco/monaco/apps/backend/internal/platform/errs"
)

const replay = `
WITH rebuilt AS (
  SELECT owner_kind, owner_id, account, asset, sum(amount) AS amount
  FROM ledger_entries GROUP BY owner_kind, owner_id, account, asset
)
SELECT format('replay: %s %s %s %s is %s, the entries say %s',
  owner_kind, owner_id, account, asset, coalesce(b.amount, 0), coalesce(r.amount, 0))
FROM balances b FULL JOIN rebuilt r USING (owner_kind, owner_id, account, asset)
WHERE coalesce(b.amount, 0) <> coalesce(r.amount, 0)`

const unbalanced = `
SELECT format('unbalanced: %s is off by %s of %s', txn_id, sum(amount), asset)
FROM ledger_entries GROUP BY txn_id, asset HAVING sum(amount) <> 0`

const sharesNotIssued = `
SELECT format('shares: %s sums to %s', asset, sum(amount))
FROM balances WHERE asset LIKE 'shares:%' GROUP BY asset HAVING sum(amount) <> 0`

const overdrawn = `
SELECT format('overdrawn: %s %s %s is %s', owner_id, account, asset, amount)
FROM balances WHERE amount < 0 AND account NOT IN ('external', 'issued')`

const manyLiveAttempts = `
SELECT format('attempts: op %s has %s live chain transactions', op_id, count(*))
FROM chain_txs WHERE op_id IS NOT NULL AND status IN ('signed', 'sent', 'landed')
GROUP BY op_id HAVING count(*) > 1`

const endedWithLiveAttempt = `
SELECT format('ended: %s op %s is %s with a live chain transaction', o.kind, o.id, o.status)
FROM money_ops o JOIN chain_txs c ON c.op_id = o.id
WHERE c.status IN ('signed', 'sent') AND o.status <> 'submitted'`

func Problems(ctx context.Context, q db.Querier) ([]string, error) {
	var problems []string
	checks := []string{replay, unbalanced, sharesNotIssued, overdrawn, manyLiveAttempts, endedWithLiveAttempt}
	for _, check := range checks {
		var found []string
		err := q.QueryRow(ctx, "SELECT coalesce(array_agg(p), '{}') FROM ("+check+") AS problems(p)").Scan(&found)
		if err != nil {
			return nil, errs.Wrap(err, "check the ledger")
		}
		problems = append(problems, found...)
	}
	return problems, nil
}

func Check(tb testing.TB, q db.Querier) {
	tb.Helper()
	problems, err := Problems(tb.Context(), q)
	if err != nil {
		tb.Fatal(err)
	}
	for _, problem := range problems {
		tb.Error(problem)
	}
}
