package convert

import (
	"os"
	"testing"

	"github.com/tileforge/octoconv-worker-document/internal/sandbox"
)

func TestMain(m *testing.M) {
	sandbox.RunHelper()
	os.Exit(m.Run())
}
