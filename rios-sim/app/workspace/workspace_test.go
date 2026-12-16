package workspace

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestConfigStoreMergeSaveAndGuidesDir(t *testing.T) {
	dir := t.TempDir()
	cfgFile := filepath.Join(dir, "tui.json")
	store := &ConfigStore{ConfigPathOverride: cfgFile}

	if err := store.Save("a", "1"); err != nil {
		t.Fatalf("save a: %v", err)
	}
	if err := store.Save("b", "2"); err != nil {
		t.Fatalf("save b: %v", err)
	}
	got := store.Load()
	if got["a"] != "1" || got["b"] != "2" {
		t.Fatalf("expected merged keys, got %+v", got)
	}

	target := filepath.Join(dir, "my-guides")
	resolved, err := store.SetGuidesDir(target)
	if err != nil || resolved != target {
		t.Fatalf("SetGuidesDir=%q err=%v", resolved, err)
	}
	if store.GuidesDir() != target {
		t.Fatalf("GuidesDir=%q want %q", store.GuidesDir(), target)
	}
}

func TestCompleteDirFoldCase(t *testing.T) {
	dir := t.TempDir()
	if err := os.Mkdir(filepath.Join(dir, "Alpha-1"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(filepath.Join(dir, "alpha-2"), 0o755); err != nil {
		t.Fatal(err)
	}
	input := filepath.Join(dir, "al")
	completed, cands := CompleteDir(input, dir)
	if len(cands) != 2 {
		t.Fatalf("expected 2 candidates, got %v", cands)
	}
	if !strings.HasSuffix(strings.ToLower(completed), "alpha-") {
		t.Fatalf("unexpected common prefix completion: %q", completed)
	}
}
