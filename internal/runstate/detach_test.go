//go:build !windows

package runstate

import (
	"os/exec"
	"testing"
	"time"
)

func TestPlatformAttrDetaches(t *testing.T) {
	if !PlatformAttr().Setsid {
		t.Fatal("PlatformAttr().Setsid = false, want true")
	}
}

func TestSignalStopInterrupts(t *testing.T) {
	cmd := exec.Command("sleep", "30")
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	defer func() { _ = cmd.Process.Kill() }()
	if err := SignalStop(cmd.Process.Pid); err != nil {
		t.Fatal(err)
	}
	done := make(chan error, 1)
	go func() { done <- cmd.Wait() }()
	select {
	case <-done:
	case <-time.After(3 * time.Second):
		t.Fatal("process did not stop")
	}
}
