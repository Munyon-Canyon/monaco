package contract

import "github.com/google/uuid"

type UserCreated struct {
	UserID uuid.UUID `json:"user_id"`
}

func (UserCreated) EventType() string   { return "user.created" }
func (UserCreated) EventVersion() int32 { return 1 }

type UserProfileUpdated struct {
	UserID uuid.UUID `json:"user_id"`
}

func (UserProfileUpdated) EventType() string   { return "user.profile_updated" }
func (UserProfileUpdated) EventVersion() int32 { return 1 }

type UserDeleted struct {
	UserID uuid.UUID `json:"user_id"`
}

func (UserDeleted) EventType() string   { return "user.deleted" }
func (UserDeleted) EventVersion() int32 { return 1 }

type UserAccountStatusChanged struct {
	UserID   uuid.UUID `json:"user_id"`
	Standing Standing  `json:"standing"`
}

func (UserAccountStatusChanged) EventType() string   { return "user.account_status_changed" }
func (UserAccountStatusChanged) EventVersion() int32 { return 1 }
