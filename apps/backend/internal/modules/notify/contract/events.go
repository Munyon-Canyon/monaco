package contract

import "github.com/google/uuid"

type TestRequested struct {
	UserID uuid.UUID `json:"user_id"`
	Kind   string    `json:"kind"`
}

func (TestRequested) EventType() string   { return "notify.test_requested" }
func (TestRequested) EventVersion() int32 { return 1 }

type NotificationSent struct {
	NotificationID uuid.UUID `json:"notification_id"`
	UserID         uuid.UUID `json:"user_id"`
	Kind           string    `json:"kind"`
}

func (NotificationSent) EventType() string   { return "notification.sent" }
func (NotificationSent) EventVersion() int32 { return 1 }
