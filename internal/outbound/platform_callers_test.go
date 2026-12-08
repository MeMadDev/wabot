package outbound

import (
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// PlatformButtons bypasses the reserved-id check, so its callers are pinned:
// the pet shop consent question is the only one. A new caller must be added
// here deliberately (and reviewed), never slip in.
func TestPlatformButtonsCallSites(t *testing.T) {
	allowed := map[string]int{filepath.Join("internal", "petshop", "petshop.go"): 1}
	root := filepath.Join("..", "..")
	got := map[string]int{}
	err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			switch d.Name() {
			case ".git", "node_modules", "web", "site":
				return filepath.SkipDir
			}
			return nil
		}
		if !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
			return nil
		}
		src, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		if n := strings.Count(string(src), "PlatformButtons("); n > 0 {
			rel, _ := filepath.Rel(root, path)
			if rel == filepath.Join("internal", "outbound", "message.go") {
				n-- // the definition
			}
			if n > 0 {
				got[rel] = n
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != len(allowed) {
		t.Fatalf("PlatformButtons call sites = %v, want exactly %v", got, allowed)
	}
	for f, n := range allowed {
		if got[f] != n {
			t.Fatalf("PlatformButtons call sites = %v, want exactly %v", got, allowed)
		}
	}
}
