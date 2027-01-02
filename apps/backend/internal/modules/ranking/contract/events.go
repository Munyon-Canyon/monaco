package contract

import (
	"time"

	"github.com/google/uuid"
)

type SnapshotWritten struct {
	At       time.Time   `json:"at"`
	CabalIDs []uuid.UUID `json:"cabal_ids"`
}

func (SnapshotWritten) EventType() string   { return "ranking.snapshot_written" }
func (SnapshotWritten) EventVersion() int32 { return 1 }
