package events

import "encoding/json"

type AdminAction struct {
	Action     string          `json:"action"`
	TargetType string          `json:"target_type"`
	TargetID   string          `json:"target_id"`
	Reason     string          `json:"reason"`
	Before     json.RawMessage `json:"before,omitempty"`
	After      json.RawMessage `json:"after,omitempty"`
}

func (AdminAction) EventType() string   { return "admin.action" }
func (AdminAction) EventVersion() int32 { return 1 }
