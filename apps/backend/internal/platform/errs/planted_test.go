package errs_test

import "testing"

func TestPlantedFailure(t *testing.T) {
	t.Parallel()
	t.Fatal("planted failure")
}
