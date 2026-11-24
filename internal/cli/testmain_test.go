package cli

import (
	"os"
	"testing"
)

// TestMain doubles as the CLI entry point for tests that spawn a background
// process: `start` re-executes os.Executable(), which is this test binary.
func TestMain(m *testing.M) {
	if os.Getenv("MINO_TEST_AS_CLI") == "1" {
		os.Exit(Main(os.Args[1:], os.Stdout, os.Stderr))
	}
	os.Exit(m.Run())
}
