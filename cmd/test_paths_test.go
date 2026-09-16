package cmd

import (
	"os"
	"path/filepath"
	"testing"
)

// A file used as a parent directory is invalid on every supported OS, even
// when tests run as an administrator with a writable filesystem root.
func invalidDBPath(t *testing.T) string {
	t.Helper()
	parent := filepath.Join(t.TempDir(), "file")
	if err := os.WriteFile(parent, []byte("not a directory"), 0o600); err != nil {
		t.Fatal(err)
	}
	return filepath.Join(parent, "mnemoteca.db")
}
