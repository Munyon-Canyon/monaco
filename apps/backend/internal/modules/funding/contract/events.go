package contract

import "github.com/google/uuid"

type WalletBalanceRose struct {
	WalletID uuid.UUID `json:"wallet_id"`
	Address  string    `json:"address"`
}

func (WalletBalanceRose) EventType() string   { return "wallet.balance_rose" }
func (WalletBalanceRose) EventVersion() int32 { return 1 }

type DepositCredited struct {
	OpID      uuid.UUID `json:"op_id"`
	UserID    uuid.UUID `json:"user_id"`
	Amount    string    `json:"amount"`
	Signature string    `json:"signature"`
}

func (DepositCredited) EventType() string   { return "deposit.credited" }
func (DepositCredited) EventVersion() int32 { return 1 }

type OnrampStatusChanged struct {
	OpID   uuid.UUID `json:"op_id"`
	UserID uuid.UUID `json:"user_id"`
	From   string    `json:"from"`
	To     string    `json:"to"`
}

func (OnrampStatusChanged) EventType() string   { return "onramp.status_changed" }
func (OnrampStatusChanged) EventVersion() int32 { return 1 }

type ExternalDepositDetected struct {
	OpID    uuid.UUID `json:"op_id"`
	CabalID uuid.UUID `json:"cabal_id"`
	Asset   string    `json:"asset"`
	Amount  string    `json:"amount"`
	Sender  string    `json:"sender"`
}

func (ExternalDepositDetected) EventType() string   { return "cabal.external_deposit_detected" }
func (ExternalDepositDetected) EventVersion() int32 { return 1 }

type ExternalDepositBounced struct {
	OpID      uuid.UUID `json:"op_id"`
	Signature string    `json:"signature"`
}

func (ExternalDepositBounced) EventType() string   { return "cabal.external_deposit_bounced" }
func (ExternalDepositBounced) EventVersion() int32 { return 1 }

type Withdrawal struct {
	OpID      uuid.UUID `json:"op_id"`
	UserID    uuid.UUID `json:"user_id"`
	Amount    string    `json:"amount"`
	Address   string    `json:"address"`
	Signature string    `json:"signature"`
}

type WithdrawalSubmitted struct{ Withdrawal }

func (WithdrawalSubmitted) EventType() string   { return "withdrawal.submitted" }
func (WithdrawalSubmitted) EventVersion() int32 { return 1 }

type WithdrawalConfirmed struct{ Withdrawal }

func (WithdrawalConfirmed) EventType() string   { return "withdrawal.confirmed" }
func (WithdrawalConfirmed) EventVersion() int32 { return 1 }

type WithdrawalFailed struct{ Withdrawal }

func (WithdrawalFailed) EventType() string   { return "withdrawal.failed" }
func (WithdrawalFailed) EventVersion() int32 { return 1 }
