package pathkey

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

// A clone root under a directory junction must compare as its target does,
// because Git reports the target. go.mod keeps winsymlink=0 for this.
func TestOfResolvesDirectoryJunctions(t *testing.T) {
	dir := t.TempDir()
	target := filepath.Join(dir, "target")
	if err := os.MkdirAll(filepath.Join(target, "clone"), 0o700); err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(dir, "link")
	if out, err := exec.Command("cmd", "/c", "mklink", "/J", link, target).CombinedOutput(); err != nil {
		t.Fatalf("mklink /J: %v: %s", err, out)
	}
	info, err := os.Lstat(link)
	if err != nil {
		t.Fatal(err)
	}
	if info.Mode()&os.ModeSymlink == 0 {
		t.Fatalf("Lstat(junction) mode = %v, want a symbolic link (is winsymlink=0 still in effect?)", info.Mode())
	}

	existing := Of(filepath.Join(link, "clone"))
	if existing.Access != Exists || existing.Cmp != Compare(filepath.Join(target, "clone")) {
		t.Fatalf("existing through junction = %+v, want Exists with the target's key %q",
			existing, Compare(filepath.Join(target, "clone")))
	}
	missing := Of(filepath.Join(link, "clone", "new"))
	if missing.Access != Missing || missing.Cmp != Compare(filepath.Join(target, "clone", "new")) {
		t.Fatalf("missing through junction = %+v, want Missing with the target's key", missing)
	}
}
