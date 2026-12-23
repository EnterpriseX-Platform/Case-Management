package app_test

import (
	"os"
	"path/filepath"
	"testing"
)

// keepFile leaves a file to look at when CM_KEEP_FILES names a folder.
func keepFile(t *testing.T, name string, data []byte) {
	if dir := os.Getenv("CM_KEEP_FILES"); dir != "" {
		if err := os.WriteFile(filepath.Join(dir, name), data, 0o600); err != nil {
			t.Log(err)
		}
	}
}
