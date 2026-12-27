package data

import (
	"path/filepath"
	"testing"
)

func TestSolverDatabaseDirectory(t *testing.T) {
	dir := filepath.Join("root", "data")
	for _, p := range []string{dir, filepath.Join(dir, "akdb.sqlite")} {
		t.Setenv("RIOS_DB", p)
		if got := DataDBDir(); got != dir {
			t.Fatalf("%s: %s", p, got)
		}
	}
}
