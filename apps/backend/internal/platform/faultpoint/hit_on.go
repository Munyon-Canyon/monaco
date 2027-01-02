//go:build faultpoints

package faultpoint

import (
	"context"
	"sync"
)

type CrashError struct{ Point Point }

func (e CrashError) Error() string { return "crashed at " + string(e.Point) }

type fuseKey struct{}

type Fuse struct {
	mu       sync.Mutex
	point    Point
	hitsLeft int
}

func Arm(ctx context.Context, point Point, nthHit int) (context.Context, *Fuse) {
	fuse := &Fuse{point: point, hitsLeft: nthHit}
	return context.WithValue(ctx, fuseKey{}, fuse), fuse
}

func (f *Fuse) IsBlown() bool {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.hitsLeft <= 0
}

func Hit(ctx context.Context, point Point) error {
	fuse, ok := ctx.Value(fuseKey{}).(*Fuse)
	if !ok {
		return nil
	}
	fuse.mu.Lock()
	if fuse.hitsLeft > 0 && fuse.point == point {
		fuse.hitsLeft--
	}
	fuse.mu.Unlock()
	return Alive(ctx)
}

func Alive(ctx context.Context) error {
	if fuse, ok := ctx.Value(fuseKey{}).(*Fuse); ok && fuse.IsBlown() {
		return CrashError{Point: fuse.point}
	}
	return nil
}
