package bus

import "time"

func (b Bus) Hurried(firstRetry, ackWait time.Duration) Bus {
	b.firstRetry, b.ackWait = firstRetry, ackWait
	return b
}
