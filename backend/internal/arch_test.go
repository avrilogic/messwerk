// Package internal_test holds the dependency rule of the constitution as a
// test: a module's core knows nothing but the standard library and the
// kernel. A failing test means the code is in the wrong place. Widening the
// rule is a change of the constitution, not a fix.
package internal_test

import (
	"go/parser"
	"go/token"
	"os"
	"path"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"
)

const root = "messwerk/internal/"

type file struct {
	Package string // import path
	Name    string // relative to internal/
	Source  string
	Imports []string
}

// sources reads every Go file below internal/ except tests. It reads them in
// this process on purpose: `go test` then knows what the result depends on.
// With `go list` as a child process it would serve a cached "ok" after a
// forbidden import was added.
func sources(t *testing.T, dir string) []file {
	t.Helper()
	d, err := os.Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer d.Close()
	entries, err := d.ReadDir(-1)
	if err != nil {
		t.Fatal(err)
	}
	var list []file
	for _, e := range entries {
		name := path.Join(dir, e.Name())
		if e.IsDir() {
			list = append(list, sources(t, name)...)
			continue
		}
		if !strings.HasSuffix(name, ".go") || strings.HasSuffix(name, "_test.go") {
			continue
		}
		src, err := os.ReadFile(name)
		if err != nil {
			t.Fatal(err)
		}
		f, err := parser.ParseFile(token.NewFileSet(), name, src, parser.ImportsOnly)
		if err != nil {
			t.Fatal(err)
		}
		v := file{Package: root + dir, Name: name, Source: string(src)}
		for _, i := range f.Imports {
			p, _ := strconv.Unquote(i.Path.Value)
			v.Imports = append(v.Imports, p)
		}
		list = append(list, v)
	}
	return list
}

// place splits a package path into its module and what is below it: "meter"
// and "file", "platform" and "files".
func place(path string) (module, below string) {
	module, below, _ = strings.Cut(strings.TrimPrefix(path, root), "/")
	return module, below
}

func standard(path string) bool {
	first, _, _ := strings.Cut(path, "/")
	return first != "messwerk" && !strings.Contains(first, ".")
}

// breaks names the rule an import breaks, or nothing.
func breaks(from, imported string) string {
	module, below := place(from)
	ours := strings.HasPrefix(imported, root)
	toModule, toBelow := place(imported)
	generated := strings.HasPrefix(imported, "messwerk/gen/")

	switch {
	case module == "server":
		return "" // the wiring knows everything
	case ours && toModule == "server":
		return "only cmd may use the wiring"
	case module == "kernel":
		if !standard(imported) {
			return "the kernel uses the standard library only"
		}
	case module == "platform":
		if ours && toModule != "platform" && toModule != "kernel" {
			return "platform serves every module and knows none"
		}
	case below == "":
		if !standard(imported) && imported != root+"kernel" {
			return "a core uses the standard library and the kernel only; put the rest behind a port"
		}
		if slices.Contains([]string{"net/http", "os", "os/exec", "net"}, imported) {
			return "a core does no input or output; that is an adapter's work"
		}
	default:
		if ours && toModule != module && toModule != "kernel" && toModule != "platform" {
			return "a module does not reach into another one"
		}
		if ours && toModule == module && toBelow != "" {
			return "adapters of a module do not know each other"
		}
		if generated && below != "rpc" {
			return "protobuf types stay in rpc"
		}
	}
	return ""
}

func TestDependencies(t *testing.T) {
	all := sources(t, ".")
	if len(all) < 10 {
		t.Fatalf("only %d files found; the test looks in the wrong place", len(all))
	}
	for _, f := range all {
		for _, imported := range f.Imports {
			if rule := breaks(f.Package, imported); rule != "" {
				t.Errorf("%s imports %s: %s", f.Name, imported, rule)
			}
		}
	}
}

// The core gets time and ids from its service, so every rule can be tested
// with fixed values.
func TestCoreReadsNoClock(t *testing.T) {
	forbidden := regexp.MustCompile(`\b(time\.(Now|Since|Until|After|Sleep)|uuid\.New\w*|rand\.\w+)\(`)
	for _, f := range sources(t, ".") {
		if module, below := place(f.Package); below != "" || module == "server" {
			continue
		}
		if hit := forbidden.FindString(f.Source); hit != "" {
			t.Errorf("%s calls %s…): use the service's Now or NewID", f.Name, hit)
		}
	}
}

// The rule itself, so that nobody loosens it by accident.
func TestRule(t *testing.T) {
	for _, c := range []struct {
		from, imported string
		ok             bool
	}{
		{"meter", "strings", true},
		{"meter", "uuid", true},
		{"meter", root + "kernel", true},
		{"meter", root + "video", false},
		{"meter", root + "meter/file", false},
		{"meter", root + "platform/rpcx", false},
		{"meter", "golang.org/x/sys/unix", false},
		{"video", "image/jpeg", true},
		{"video", "os/exec", false},
		{"meter", "messwerk/gen/messwerk/v1", false},
		{"meter", "net/http", false},
		{"meter", root + "platform/usbfs", false},
		{"meter/hantek365", root + "platform/usbfs", true},
		{"meter/file", root + "platform/files", true},
		{"meter/file", root + "meter", true},
		{"meter/file", root + "video", false},
		{"meter/file", root + "video/file", false},
		{"meter/file", root + "meter/rpc", false},
		{"meter/file", "messwerk/gen/messwerk/v1", false},
		{"meter/rpc", "messwerk/gen/messwerk/v1", true},
		{"platform/files", root + "meter", false},
		{"kernel", "golang.org/x/crypto/argon2", false},
		{"server", root + "meter/file", true},
	} {
		if got := breaks(root+c.from, c.imported) == ""; got != c.ok {
			t.Errorf("%s → %s: allowed %v, want %v", c.from, c.imported, got, c.ok)
		}
	}
}
