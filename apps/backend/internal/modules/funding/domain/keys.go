package domain

import "github.com/google/uuid"

func DepositKey(signature, tokenAccount string) string {
	return "deposit:" + signature + ":" + tokenAccount
}

func BounceKey(signature, tokenAccount string) string {
	return "bounce:" + signature + ":" + tokenAccount
}

func OnrampKey(userID uuid.UUID, clientKey string) string {
	return "onramp:" + userID.String() + ":" + clientKey
}

func WithdrawKey(userID uuid.UUID, clientKey string) string {
	return "withdraw:" + userID.String() + ":" + clientKey
}
