//go:build faultpoints

package faultpoint

import "testing"

func TestPlanted(t *testing.T) {
	t.Parallel()
	t.Fatal("planted failure")
}
