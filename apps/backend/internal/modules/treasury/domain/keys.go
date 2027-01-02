package domain

import (
	"strconv"
	"time"

	"github.com/google/uuid"
)

const FastRounds = 3

func FundKey(userID, clientKey uuid.UUID) string {
	return "fund:" + userID.String() + ":" + clientKey.String()
}

func CashOutKey(userID, clientKey uuid.UUID) string {
	return "cashout:" + userID.String() + ":" + clientKey.String()
}

func RefundKey(fundID uuid.UUID) string { return "refund:" + fundID.String() }

func WindDownKey(cabalID, userID uuid.UUID, round int64) string {
	return "winddown:" + cabalID.String() + ":" + userID.String() + ":" + strconv.FormatInt(round, 10)
}

func HourlyRound(now time.Time) int64 { return now.Unix() / int64(time.Hour/time.Second) }

func PayoutBackoff(failedAttempts int) time.Duration {
	return time.Minute << min(failedAttempts, 6)
}
