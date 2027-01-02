package runtimeenv

import (
	"os"
	"path/filepath"
	"testing"
)

func TestRuntimeDataDirFileAndDirectory(t *testing.T) {
	dir := t.TempDir()
	for _, db := range []string{dir, filepath.Join(dir, "akdb.sqlite")} {
		t.Setenv("RIOS_DB", db)
		t.Setenv("RIOS_DATA", "")
		if err := ResolveDataDir(); err != nil {
			t.Fatal(err)
		}
		if got, _ := FindDataDir(); got != dir || os.Getenv("RIOS_DATA") != filepath.Join(dir, "gamedata") || os.Getenv("RIOS_DB") != db {
			t.Fatalf("db=%q dir=%q data=%q", db, got, os.Getenv("RIOS_DATA"))
		}
	}
}
