package harness

import (
	"path/filepath"
	"strings"

	"github.com/LuisPalacios/gitbox/pkg/config"
	"github.com/LuisPalacios/gitbox/pkg/doctor"
)

// Source values written to config.AIHarnessEntry.Source.
const (
	SourceDetected = "detected"
	SourceUser     = "user"
)

// LookupFunc resolves a command to an absolute path, or "" when the host
// doesn't have it. command is either a bare binary name or a stored path;
// extraDirs are the catalog row's well-known install directories. The GUI
// passes DefaultLookup; tests pass a map-backed fake.
type LookupFunc func(command string, extraDirs []string) string

// DefaultLookup is the production LookupFunc: pkg/doctor's Setenv-free
// resolver, safe to call from background goroutines.
func DefaultLookup(command string, extraDirs []string) string {
	return doctor.LookupIn(command, extraDirs)
}

// Sync reconciles a config's global.ai_harnesses list with the embedded
// catalog and with what is actually installed on the host. It is pure: it
// never touches disk or process state, and it returns a new slice plus
// whether that slice differs from the input (so callers can skip a save).
//
// Rules:
//   - Duplicates by Name collapse to the first occurrence; entries whose
//     Name matches a retired catalog row are dropped.
//   - Known entries (Name matches a catalog row) come first in catalog
//     order; user-added entries follow in their original relative order.
//   - A pre-existing entry with an empty Source is classified: "detected"
//     when its command's basename equals one of the row's binaries (that is
//     what an earlier sync wrote), otherwise "user".
//   - Every entry is re-probed through lookup using its stored Command. A
//     "detected" entry whose stored path is gone is retried with the row's
//     catalog binaries and well-known directories; on success its Command
//     is replaced with the new location (a reinstall moved it). Missing is
//     set when nothing resolves and cleared when something does.
//   - "user" entries are never modified beyond the Missing flag: their
//     Command and Args are the user's own.
//   - Catalog rows with no config entry are probed and, when found,
//     appended as "detected" with the resolved path.
//   - Nothing is ever deleted for being missing: missing entries keep their
//     Args so a reinstall restores them untouched.
//   - Default and Hidden are the user's choices and are never written here:
//     every entry keeps both through re-detection, reinstall and missing.
//     The catalog order above is re-applied on every pass, so the order of
//     the list never picks the quick tool; Default does.
//   - Desktop apps (#611) follow the command-line tools, in the order of the
//     catalog's desktop table, with Kind "desktop". An entry is one when its
//     Kind says so and its Name is a desktop row; desktop probes the host.
//     The rules above hold for them too: a detected app gone from its
//     place is retried and moved, a missing one is flagged, never deleted.
//     A hand-written entry that holds a desktop row's name keeps it, and no
//     second entry with that name is added. A detected entry with a desktop
//     row's name and no Kind lost it to an older Gitbox's save (#627): it
//     gets Kind "desktop" back and is probed as the app. A nil desktop probe probes no
//     desktop app and leaves desktop entries as they are.
func Sync(entries []config.AIHarnessEntry, lookup LookupFunc, desktop DesktopProbe) ([]config.AIHarnessEntry, bool) {
	return syncCatalog(entries, KnownTools(), RetiredTools(), KnownDesktopApps(), lookup, desktop)
}

// syncCatalog is the testable core of Sync, with the catalog passed in.
func syncCatalog(entries []config.AIHarnessEntry, known, retiredTools []Tool, apps []DesktopApp,
	lookup LookupFunc, desktop DesktopProbe) ([]config.AIHarnessEntry, bool) {
	knownIndex := make(map[string]int, len(known))
	for i, t := range known {
		knownIndex[t.Name] = i
	}
	appIndex := make(map[string]int, len(apps))
	for i, a := range apps {
		appIndex[a.Name] = i
	}
	retired := make(map[string]bool)
	for _, t := range retiredTools {
		retired[t.Name] = true
	}

	seen := make(map[string]bool, len(entries))
	existing := make(map[string]config.AIHarnessEntry, len(entries))
	existingApps := make(map[string]config.AIHarnessEntry)
	var custom []config.AIHarnessEntry
	for _, h := range entries {
		if h.Name == "" || seen[h.Name] || retired[h.Name] {
			continue
		}
		seen[h.Name] = true
		_, isTool := knownIndex[h.Name]
		_, isApp := appIndex[h.Name]
		switch {
		case h.Kind == config.AIHarnessKindDesktop && isApp:
			existingApps[h.Name] = h
		case h.Kind == "" && isApp && !isTool && h.Source == SourceDetected:
			// Only the sync writes a detected entry with a desktop row's
			// name, so this one lost its kind to a save by a Gitbox that
			// predates it (#627): reclaim it as the desktop app.
			h.Kind = config.AIHarnessKindDesktop
			existingApps[h.Name] = h
		case h.Kind != config.AIHarnessKindDesktop && isTool:
			existing[h.Name] = h
		default:
			custom = append(custom, h)
		}
	}

	out := make([]config.AIHarnessEntry, 0, len(entries)+len(known))
	for _, tool := range known {
		if h, ok := existing[tool.Name]; ok {
			out = append(out, probeExisting(h, &tool, lookup))
			continue
		}
		if path := probeCatalog(tool, lookup); path != "" {
			out = append(out, config.AIHarnessEntry{
				Name:    tool.Name,
				Command: path,
				Source:  SourceDetected,
			})
		}
	}
	for _, app := range apps {
		if h, ok := existingApps[app.Name]; ok {
			out = append(out, probeExistingApp(h, app, desktop))
			continue
		}
		if seen[app.Name] || desktop == nil {
			continue
		}
		if where := desktop(app); where != "" {
			out = append(out, config.AIHarnessEntry{
				Name:    app.Name,
				Command: where,
				Source:  SourceDetected,
				Kind:    config.AIHarnessKindDesktop,
			})
		}
	}
	for _, h := range custom {
		if h.Kind == config.AIHarnessKindDesktop {
			// A desktop app outside the catalog has nothing to probe it by.
			h.Args = cloneArgs(h.Args)
			out = append(out, h)
			continue
		}
		out = append(out, probeExisting(h, nil, lookup))
	}

	return out, !Equal(out, entries)
}

// probeExisting re-checks one config entry. tool is the matching catalog
// row, or nil for a user-added entry outside the catalog.
func probeExisting(h config.AIHarnessEntry, tool *Tool, lookup LookupFunc) config.AIHarnessEntry {
	h.Args = cloneArgs(h.Args)
	if h.Source == "" {
		h.Source = classify(h, tool)
	}
	var dirs []string
	if tool != nil {
		dirs = tool.ExtraDirs
	}
	found := lookup(h.Command, dirs)
	if found == "" && tool != nil && h.Source == SourceDetected {
		if path := probeCatalog(*tool, lookup); path != "" {
			h.Command = path
			found = path
		}
	}
	h.Missing = found == ""
	return h
}

// probeExistingApp re-checks one desktop app entry against its catalog
// row. Only the sync writes desktop entries, so one with no Source is a
// detected one. A user entry keeps its Command.
func probeExistingApp(h config.AIHarnessEntry, app DesktopApp, desktop DesktopProbe) config.AIHarnessEntry {
	h.Args = cloneArgs(h.Args)
	if desktop == nil {
		return h
	}
	if h.Source == "" {
		h.Source = SourceDetected
	}
	where := desktop(app)
	if where != "" && h.Source == SourceDetected {
		h.Command = where
	}
	h.Missing = where == ""
	return h
}

// probeCatalog resolves a catalog row's binaries in order, returning the
// first path found.
func probeCatalog(tool Tool, lookup LookupFunc) string {
	for _, cmd := range tool.Commands {
		if path := lookup(cmd, tool.ExtraDirs); path != "" {
			return path
		}
	}
	return ""
}

// classify tags a pre-#81 entry. An earlier sync stored the resolved path
// of a catalog binary, so a basename match means "detected"; anything else
// is something the user typed.
func classify(h config.AIHarnessEntry, tool *Tool) string {
	if tool == nil {
		return SourceUser
	}
	base := commandBase(h.Command)
	for _, cmd := range tool.Commands {
		if strings.EqualFold(base, cmd) {
			return SourceDetected
		}
	}
	return SourceUser
}

// commandBase returns the file name of a stored command with any Windows
// launcher extension (.exe, .cmd, .bat) removed, so "C:\x\claude.cmd",
// "/opt/homebrew/bin/claude" and "claude" all compare equal.
func commandBase(command string) string {
	base := filepath.Base(strings.ReplaceAll(command, `\`, "/"))
	switch strings.ToLower(filepath.Ext(base)) {
	case ".exe", ".cmd", ".bat":
		base = base[:len(base)-len(filepath.Ext(base))]
	}
	return base
}

// Equal reports whether two harness lists are identical in every field the
// sync or a save can change (Name, Command, Args, Source, Missing, Default,
// Hidden, Kind).
func Equal(a, b []config.AIHarnessEntry) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i].Name != b[i].Name || a[i].Command != b[i].Command ||
			a[i].Source != b[i].Source || a[i].Missing != b[i].Missing ||
			a[i].Default != b[i].Default || a[i].Hidden != b[i].Hidden ||
			a[i].Kind != b[i].Kind {
			return false
		}
		if len(a[i].Args) != len(b[i].Args) {
			return false
		}
		for j := range a[i].Args {
			if a[i].Args[j] != b[i].Args[j] {
				return false
			}
		}
	}
	return true
}

// EnforceSingleDefault keeps the Default flag on the first entry that has
// it and clears it on the rest. No default is valid: the quick tool is then
// the first visible installed entry.
func EnforceSingleDefault(entries []config.AIHarnessEntry) {
	seen := false
	for i := range entries {
		if !entries[i].Default {
			continue
		}
		if seen {
			entries[i].Default = false
		}
		seen = true
	}
}

func cloneArgs(args []string) []string {
	if len(args) == 0 {
		return nil
	}
	return append([]string(nil), args...)
}
