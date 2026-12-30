package cli

import (
	"os"
	"testing"
)

func TestMain(m *testing.M) {
	dir, err := os.MkdirTemp("", "agore-eval-cli-cache-*")
	if err != nil {
		panic(err)
	}
	_ = os.Setenv("AGORE_EVAL_CACHE_DIR", dir)
	code := m.Run()
	_ = os.RemoveAll(dir)
	os.Exit(code)
}
