package domain

import (
	"slices"
	"time"

	"github.com/monaco/monaco/apps/backend/internal/modules/ledger/contract"
)

const expiryRecheck = 30 * time.Second

type lifecycle struct {
	opensIn  []contract.OpStatus
	signFrom []contract.OpStatus
	moves    map[contract.OpStatus][]contract.OpStatus
	retries  bool
}

func lifecycleOf(kind contract.OpKind) lifecycle {
	type statuses = []contract.OpStatus
	type moves = map[contract.OpStatus][]contract.OpStatus
	switch kind {
	case contract.OpDeposit:
		return lifecycle{opensIn: statuses{contract.Credited}}
	case contract.OpOnramp:
		return lifecycle{opensIn: statuses{contract.Created}, moves: moves{
			contract.Created: {contract.Opened, contract.Expired},
			contract.Opened: {
				contract.Confirmed, contract.Submitted, contract.Cancelled, contract.Failed, contract.Expired,
			},
		}}
	case contract.OpBounce:
		return lifecycle{
			opensIn: statuses{contract.Detected, contract.Held}, signFrom: statuses{contract.Detected}, retries: true,
			moves: moves{
				contract.Signing:   {contract.Failed},
				contract.Submitted: {contract.Bounced, contract.Failed},
			},
		}
	case contract.OpWithdraw:
		return lifecycle{
			opensIn: statuses{contract.Authorized, contract.Created}, signFrom: statuses{contract.Created},
			moves: moves{
				contract.Authorized: {contract.Created},
				contract.Created:    {contract.Failed},
				contract.Signing:    {contract.Failed},
				contract.Submitted:  {contract.Confirmed, contract.Failed},
			},
		}
	case contract.OpFund:
		return lifecycle{opensIn: statuses{contract.Created}, signFrom: statuses{contract.Created}, moves: moves{
			contract.Created:   {contract.Failed},
			contract.Signing:   {contract.Failed},
			contract.Submitted: {contract.Landed, contract.Failed},
			contract.Landed:    {contract.Settled, contract.Refunding},
			contract.Refunding: {contract.Refunded, contract.Landed},
		}}
	case contract.OpCashOut:
		return lifecycle{
			opensIn:  statuses{contract.Queued, contract.Selling, contract.Paying},
			signFrom: statuses{contract.Paying},
			moves: moves{
				contract.Queued:    {contract.Selling, contract.Paying, contract.Failed},
				contract.Selling:   {contract.Paying, contract.Failed},
				contract.Paying:    {contract.Failed},
				contract.Submitted: {contract.Completed, contract.Paying},
			},
		}
	case contract.OpRefund:
		return lifecycle{opensIn: statuses{contract.Signing}, retries: true, moves: moves{
			contract.Signing:   {contract.Failed},
			contract.Submitted: {contract.Settled, contract.Failed},
		}}
	case contract.OpSwap:
		return lifecycle{
			opensIn:  statuses{contract.Waiting, contract.Blocked, contract.Created, contract.Failed},
			signFrom: statuses{contract.Created},
			moves: moves{
				contract.Waiting:   {contract.Created, contract.Blocked, contract.Failed},
				contract.Created:   {contract.Failed},
				contract.Signing:   {contract.Failed},
				contract.Submitted: {contract.Confirmed, contract.Failed, contract.Stuck},
				contract.Stuck:     {contract.Confirmed, contract.Failed},
			},
		}
	}
	return lifecycle{}
}

func CanOpen(kind contract.OpKind, status contract.OpStatus) bool {
	return slices.Contains(lifecycleOf(kind).opensIn, status)
}

func CanMove(kind contract.OpKind, from, to contract.OpStatus) bool {
	return slices.Contains(lifecycleOf(kind).moves[from], to)
}

func CanSign(kind contract.OpKind, from contract.OpStatus) bool {
	return from == contract.Signing || slices.Contains(lifecycleOf(kind).signFrom, from)
}

func CanRetry(kind contract.OpKind) bool { return lifecycleOf(kind).retries }

func IsTerminal(kind contract.OpKind, status contract.OpStatus) bool {
	return len(lifecycleOf(kind).moves[status]) == 0 && !CanSign(kind, status)
}

func CanMark(from, to contract.ChainStatus) bool {
	switch from {
	case contract.ChainSigned:
		return to != contract.ChainSigned
	case contract.ChainSent:
		return to != contract.ChainSigned && to != contract.ChainSent
	case contract.ChainLanded, contract.ChainFailed, contract.ChainExpired:
		return false
	}
	return false
}

func IsPastLastValidHeight(lastValid int64, head contract.FinalizedHead) bool {
	return head.BlockHeight > lastValid
}

func IsExpiryProven(firstMissedAt, now time.Time) bool {
	return now.Sub(firstMissedAt) >= expiryRecheck
}
