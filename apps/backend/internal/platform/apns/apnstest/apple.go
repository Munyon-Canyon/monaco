package apnstest

import (
	"context"
	"sync"

	"github.com/monaco/monaco/apps/backend/internal/platform/apns"
	"github.com/monaco/monaco/apps/backend/internal/platform/errs"
)

type Apple struct {
	mu       sync.Mutex
	outage   error
	refusals map[string]error
	shown    map[string]map[string]apns.Push
	accepted int
}

func NewApple() *Apple {
	return &Apple{refusals: map[string]error{}, shown: map[string]map[string]apns.Push{}}
}

func (a *Apple) GoDown() {
	a.setOutage(errs.NewCode(errs.Unavailable, apns.Unavailable, "apple is down"))
}

func (a *Apple) RefuseKey() {
	a.setOutage(errs.NewCode(errs.Unavailable, apns.AuthFailed, "apple refused the signing key"))
}

func (a *Apple) Recover() { a.setOutage(nil) }

func (a *Apple) Uninstall(token string) {
	a.refuse(token, errs.NewCode(errs.NotFound, apns.PhoneGone, "the app is not on this phone"))
}

func (a *Apple) Reject(token string) {
	a.refuse(token, errs.NewCode(errs.InvalidInput, apns.Rejected, "apple rejected the push"))
}

func (a *Apple) Break(token string, err error) { a.refuse(token, err) }

func (a *Apple) Shown(token string) []apns.Push {
	a.mu.Lock()
	defer a.mu.Unlock()
	pushes := make([]apns.Push, 0, len(a.shown[token]))
	for _, push := range a.shown[token] {
		pushes = append(pushes, push)
	}
	return pushes
}

func (a *Apple) Accepted() int {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.accepted
}

func (a *Apple) Send(_ context.Context, push apns.Push) error {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.outage != nil {
		return a.outage
	}
	if err := a.refusals[push.Token]; err != nil {
		return err
	}
	if a.shown[push.Token] == nil {
		a.shown[push.Token] = map[string]apns.Push{}
	}
	a.shown[push.Token][push.CollapseID] = push
	a.accepted++
	return nil
}

func (a *Apple) setOutage(err error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.outage = err
}

func (a *Apple) refuse(token string, err error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.refusals[token] = err
}
