package main

import (
	"embed"
	"io/fs"
	"testing"
)

// guiSources holds the Go files of cmd/gui and its sub-packages, compiled
// into the test binary. Tests that scan source list them here instead of
// listing folders on disk (#592). Go's test cache keys a folder listing on
// the stat of every entry, and the local gate rebuilds frontend/, build/ and
// the server archives on every run, so a listing of cmd/gui made the whole
// package miss the cache each time. Embedded, a change to any of these files
// changes the test binary, so a cached result never comes from a stale scan.
//
//go:embed *.go serverbin/*.go serverbin/gen/*.go
var guiSources embed.FS

// goSources returns the embedded files that match pattern, a path.Match
// pattern relative to cmd/gui such as "*.go" or "serverbin/*.go". The names
// are paths relative to cmd/gui, so os.ReadFile and the parser open them as
// a listing of the folder would have.
func goSources(t *testing.T, pattern string) []string {
	t.Helper()
	names, err := fs.Glob(guiSources, pattern)
	if err != nil {
		t.Fatal(err)
	}
	if len(names) == 0 {
		t.Fatalf("no embedded Go source matches %s", pattern)
	}
	return names
}

// guiFiles holds the other files of cmd/gui that the tests read. The GUI
// build rewrites frontend/wailsjs on every run, with the same content and a
// new date, so read from disk they would miss Go's test cache every time
// (#592); embedded, only a change of content rebuilds the test binary.
//
//go:embed testdata/bound_methods.txt
//go:embed frontend/wailsjs/go/main/App.js frontend/wailsjs/go/main/App.d.ts
//go:embed frontend/src/lib/dto.generated.ts frontend/src/lib/i18n.ts
//go:embed frontend/src/lib/components/account/AccountSettings.svelte
var guiFiles embed.FS

// readPkgFile returns a file of cmd/gui from guiFiles; name is relative to
// cmd/gui, with forward slashes.
func readPkgFile(t *testing.T, name string) []byte {
	t.Helper()
	data, err := fs.ReadFile(guiFiles, name)
	if err != nil {
		t.Fatal(err)
	}
	return data
}

// readSource returns an embedded file named by goSources. The tests run from
// a folder of their own (TestMain), and the embedded copy keeps a scan off
// the disk altogether.
func readSource(t *testing.T, name string) []byte {
	t.Helper()
	data, err := fs.ReadFile(guiSources, name)
	if err != nil {
		t.Fatal(err)
	}
	return data
}
