package main

import (
	"context"
	"go/ast"
	"go/parser"
	"go/token"
	"io"
	"os/exec"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/LuisPalacios/gitbox/pkg/config"
	"github.com/LuisPalacios/gitbox/pkg/update"
)

// shellParts are the types only a window builds: the App itself, the
// updater's recovery and the terminals window's process.
var shellParts = map[reflect.Type]string{
	reflect.TypeFor[App]():             "App",
	reflect.TypeFor[update.Recovery](): "update.Recovery",
	reflect.TypeFor[exec.Cmd]():        "exec.Cmd",
}

// windowGeometry names the other shell part: a window position held by the
// process itself. The config's own copy (Global.Window) is the host's data.
const windowGeometry = "window geometry"

// deref strips pointers, slices and arrays from t.
func deref(t reflect.Type) reflect.Type {
	for t.Kind() == reflect.Pointer || t.Kind() == reflect.Slice || t.Kind() == reflect.Array {
		t = t.Elem()
	}
	return t
}

// reachedShellParts walks every value reachable from v, through pointers,
// interfaces, structs, slices, arrays and maps, and returns the shell parts
// it meets. A nil pointer, slice or map counts by its element type: a field
// that could hold a shell part is one.
func reachedShellParts(v reflect.Value) []string {
	found := map[string]bool{}
	type visit struct {
		at  uintptr
		typ reflect.Type
	}
	seen := map[visit]bool{}
	var walk func(reflect.Value)
	note := func(t reflect.Type) {
		if name, ok := shellParts[deref(t)]; ok {
			found[name] = true
		}
	}
	configPkg := reflect.TypeFor[config.Config]().PkgPath()
	walk = func(v reflect.Value) {
		if !v.IsValid() {
			return
		}
		note(v.Type())
		switch v.Kind() {
		case reflect.Pointer:
			if v.IsNil() {
				return
			}
			key := visit{v.Pointer(), v.Type()}
			if seen[key] {
				return
			}
			seen[key] = true
			walk(v.Elem())
		case reflect.Interface:
			walk(v.Elem())
		case reflect.Struct:
			for i := range v.NumField() {
				if deref(v.Type().Field(i).Type) == reflect.TypeFor[config.WindowState]() && v.Type().PkgPath() != configPkg {
					found[windowGeometry] = true
				}
				walk(v.Field(i))
			}
		case reflect.Slice, reflect.Array:
			for i := range v.Len() {
				walk(v.Index(i))
			}
		case reflect.Map:
			note(v.Type().Key())
			note(v.Type().Elem())
			for it := v.MapRange(); it.Next(); {
				walk(it.Key())
				walk(it.Value())
			}
		}
	}
	walk(v)
	names := make([]string, 0, len(found))
	for name := range found {
		names = append(names, name)
	}
	slices.Sort(names)
	return names
}

// TestServerBuildsNoShellParts: gitbox-server serves a session on a
// headless shell (#372). With its config loaded and its checks started, no
// update check is scheduled, and nothing it holds is an App, an updater, a
// terminals window or a window geometry. On a daemon the
// fleet checks join the host's tool detection, still with no updater.
func TestServerBuildsNoShellParts(t *testing.T) {
	// The walk finds every shell part in a window's App.
	if got := reachedShellParts(reflect.ValueOf(newTestApp())); len(got) != len(shellParts)+1 || !slices.Contains(got, windowGeometry) {
		t.Fatalf("a window's App reaches %v, want all %d shell parts and the %s", got, len(shellParts), windowGeometry)
	}

	for _, daemon := range []bool{false, true} {
		h := newServerApp(seedConfig(t, "gitbox.json", nil))
		srv := newRPCServer(h, io.Discard)
		ctx, cancel := context.WithCancel(context.Background())
		h.be().Init(ctx)
		h.startTasks(daemon)

		if h.shell != h {
			t.Errorf("daemon=%v: the server hosts its session on %T, want its headless shell", daemon, h.shell)
		}
		if h.transport() != srv {
			t.Errorf("daemon=%v: the server's events go to %T, want the RPC server", daemon, h.transport())
		}
		var names []string
		for _, task := range h.sessionTasks.snapshot() {
			names = append(names, task.Name)
		}
		want := []string{taskHarness}
		if daemon {
			want = append(want, fleetTaskNames...)
		}
		slices.Sort(names)
		slices.Sort(want)
		if !slices.Equal(names, want) {
			t.Errorf("daemon=%v: the server schedules %v, want %v", daemon, names, want)
		}
		// Walk once the workers stopped: what the server built is still
		// there, and nothing writes to it.
		cancel()
		h.be().Close()
		if got := reachedShellParts(reflect.ValueOf(h)); len(got) != 0 {
			t.Errorf("daemon=%v: the server reaches %s", daemon, strings.Join(got, ", "))
		}
	}
}

// hostMethods returns the method names declared on each receiver type in
// the non-test files of this package.
func hostMethods(t *testing.T) map[string]map[string]bool {
	t.Helper()
	files, err := filepath.Glob("*.go")
	if err != nil {
		t.Fatal(err)
	}
	methods := map[string]map[string]bool{}
	for _, name := range files {
		if strings.HasSuffix(name, "_test.go") {
			continue
		}
		file, err := parser.ParseFile(token.NewFileSet(), name, nil, parser.SkipObjectResolution)
		if err != nil {
			t.Fatal(err)
		}
		for _, decl := range file.Decls {
			fn, ok := decl.(*ast.FuncDecl)
			if !ok || fn.Recv == nil || len(fn.Recv.List) != 1 {
				continue
			}
			recv := fn.Recv.List[0].Type
			if star, ok := recv.(*ast.StarExpr); ok {
				recv = star.X
			}
			if id, ok := recv.(*ast.Ident); ok {
				if methods[id.Name] == nil {
					methods[id.Name] = map[string]bool{}
				}
				methods[id.Name][fn.Name.Name] = true
			}
		}
	}
	return methods
}

// TestSessionHostsShadowNothing: App and headlessShell embed the session, so
// a field or method of theirs with the name of a session one would shadow
// it, and code written for the session would silently run the host's.
func TestSessionHostsShadowNothing(t *testing.T) {
	session := reflect.TypeFor[localSession]()
	fields := map[string]bool{}
	for field := range session.Fields() {
		fields[field.Name] = true
	}
	methods := hostMethods(t)
	if !methods["localSession"]["reachable"] || !methods["App"]["be"] || !methods["headlessShell"]["be"] {
		t.Fatal("the method scan missed localSession.reachable, App.be or headlessShell.be")
	}
	for _, host := range []reflect.Type{reflect.TypeFor[App](), reflect.TypeFor[headlessShell]()} {
		for field := range host.Fields() {
			if field.Anonymous && field.Type == reflect.PointerTo(session) {
				continue
			}
			if fields[field.Name] {
				t.Errorf("%s.%s shadows localSession.%s", host.Name(), field.Name, field.Name)
			}
		}
		for name := range methods[host.Name()] {
			if methods["localSession"][name] || fields[name] {
				t.Errorf("%s.%s shadows localSession.%s", host.Name(), name, name)
			}
		}
	}
}
