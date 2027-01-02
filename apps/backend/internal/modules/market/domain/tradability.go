package domain

import "github.com/monaco/monaco/apps/backend/internal/modules/market/contract"

type Listing struct {
	IsEnabled        bool
	IsIssuerTradable bool
	HasOverride      bool
	Override         bool
}

func (l Listing) Tradability() contract.Tradability {
	switch {
	case l.HasOverride && l.Override:
		return contract.Tradable
	case !l.IsIssuerTradable:
		return contract.Untradable
	case l.HasOverride:
		return contract.Paused
	case l.IsEnabled:
		return contract.Tradable
	}
	return contract.Untradable
}
