package cli

import (
	"testing"
	"time"

	"github.com/zhangyw-cn/mino/internal/runstate"
)

// waitState polls the workspace state until ok is true and fails the test
// after three seconds.
func waitState(t *testing.T, root string, ok func(runstate.State) bool) runstate.State {
	t.Helper()
	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		if st, err := runstate.ReadState(root); err == nil && ok(st) {
			return st
		}
		time.Sleep(20 * time.Millisecond)
	}
	t.Fatalf("state for %s not ready after 3s", root)
	return runstate.State{}
}
