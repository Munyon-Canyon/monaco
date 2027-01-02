//go:build !faultpoints

package faultpoint

import "context"

func Hit(context.Context, Point) error { return nil }

func Alive(context.Context) error { return nil }
