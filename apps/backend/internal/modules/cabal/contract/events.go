package contract

import "github.com/google/uuid"

type AccessKind string

const (
	Invite      AccessKind = "invite"
	JoinRequest AccessKind = "request"
)

type Decision string

const (
	Accepted Decision = "accepted"
	Refused  Decision = "refused"
	Revoked  Decision = "revoked"
	Expired  Decision = "expired"
)

type CabalCreated struct {
	CabalID uuid.UUID `json:"cabal_id"`
}

func (CabalCreated) EventType() string   { return "cabal.created" }
func (CabalCreated) EventVersion() int32 { return 1 }

type CabalUpdated struct {
	CabalID uuid.UUID `json:"cabal_id"`
}

func (CabalUpdated) EventType() string   { return "cabal.updated" }
func (CabalUpdated) EventVersion() int32 { return 1 }

type CabalAccessRequested struct {
	CabalID uuid.UUID  `json:"cabal_id"`
	UserID  uuid.UUID  `json:"user_id"`
	Kind    AccessKind `json:"kind"`
}

func (CabalAccessRequested) EventType() string   { return "cabal.access_requested" }
func (CabalAccessRequested) EventVersion() int32 { return 1 }

type CabalAccessDecided struct {
	CabalID  uuid.UUID `json:"cabal_id"`
	UserID   uuid.UUID `json:"user_id"`
	Decision Decision  `json:"decision"`
}

func (CabalAccessDecided) EventType() string   { return "cabal.access_decided" }
func (CabalAccessDecided) EventVersion() int32 { return 1 }

type CabalMemberJoined struct {
	CabalID uuid.UUID `json:"cabal_id"`
	UserID  uuid.UUID `json:"user_id"`
}

func (CabalMemberJoined) EventType() string   { return "cabal.member_joined" }
func (CabalMemberJoined) EventVersion() int32 { return 1 }

type CabalMemberLeft struct {
	CabalID uuid.UUID `json:"cabal_id"`
	UserID  uuid.UUID `json:"user_id"`
}

func (CabalMemberLeft) EventType() string   { return "cabal.member_left" }
func (CabalMemberLeft) EventVersion() int32 { return 1 }

type CabalPaused struct {
	CabalID uuid.UUID   `json:"cabal_id"`
	Reason  PauseReason `json:"reason"`
}

func (CabalPaused) EventType() string   { return "cabal.paused" }
func (CabalPaused) EventVersion() int32 { return 1 }

type CabalResumed struct {
	CabalID       uuid.UUID `json:"cabal_id"`
	IsStillPaused bool      `json:"is_still_paused"`
}

func (CabalResumed) EventType() string   { return "cabal.resumed" }
func (CabalResumed) EventVersion() int32 { return 1 }

type CabalWasBanned struct {
	CabalID uuid.UUID `json:"cabal_id"`
}

func (CabalWasBanned) EventType() string   { return "cabal.banned" }
func (CabalWasBanned) EventVersion() int32 { return 1 }

type CabalWoundDown struct {
	CabalID uuid.UUID `json:"cabal_id"`
}

func (CabalWoundDown) EventType() string   { return "cabal.wound_down" }
func (CabalWoundDown) EventVersion() int32 { return 1 }
