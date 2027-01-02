package domain

import (
	"encoding/json"
	"regexp"
	"time"

	"github.com/google/uuid"

	"github.com/monaco/monaco/apps/backend/internal/platform/errs"
)

const UserIDKey = "user_id"

func AnalyticsProperties(payload json.RawMessage) (map[string]string, error) {
	var fields map[string]any
	if err := json.Unmarshal(payload, &fields); err != nil {
		return nil, errs.WrapCode(err, errs.InvalidInput, errs.InvalidInput, "read event payload")
	}
	kept := map[string]string{}
	for key, value := range fields {
		if text, isText := value.(string); isText && mayLeave(key, text) {
			kept[key] = text
		}
	}
	return kept, nil
}

func mayLeave(key, value string) bool {
	switch key {
	case UserIDKey, "cabal_id", "proposal_id", "proposer_id", "voter_id", "asset_id", "op_id", "fund_id",
		"cash_out_id", "swap_id", "parent_id", "wallet_id", "comment_id", "feed_item_id", "author_id",
		"reply_to_user_id", "follower_id", "followee_id":
		return uuid.Validate(value) == nil
	case "kind", "side", "status", "decision", "failure", "code", "from", "to", "source", "deleted_by_kind":
		isWord, err := regexp.MatchString(`^[A-Za-z_]{1,31}$`, value)
		return err == nil && isWord
	case "quoted_at":
		_, err := time.Parse(time.RFC3339, value)
		return err == nil
	}
	return false
}
