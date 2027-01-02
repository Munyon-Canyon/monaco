package contract

import (
	"time"

	"github.com/google/uuid"
)

type PriceTick struct {
	Minute time.Time `json:"minute"`
}

func (PriceTick) EventType() string   { return "price.tick" }
func (PriceTick) EventVersion() int32 { return 1 }

type Direction string

const (
	Up   Direction = "up"
	Down Direction = "down"
)

type AssetPriceMoved struct {
	AssetID    uuid.UUID `json:"asset_id"`
	Direction  Direction `json:"direction"`
	ChangeBps  int64     `json:"change_bps"`
	TradingDay string    `json:"trading_day"`
}

func (AssetPriceMoved) EventType() string   { return "asset.price_moved" }
func (AssetPriceMoved) EventVersion() int32 { return 1 }
