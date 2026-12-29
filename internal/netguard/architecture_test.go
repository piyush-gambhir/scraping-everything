package netguard

import (
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

// mayConnect lists the packages that open connections. A page can only be reached through netguard and
// egress. llm talks to the model providers, and testnet is for tests.
var mayConnect = []string{"internal/netguard", "internal/egress", "internal/llm", "internal/testnet"}

// connects says which names of a package open a connection or make something that does. A name that
// ends in a star stands for all that start with it.
var connects = map[string][]string{
	"net":                    {"Dial*", "DefaultResolver", "Resolver", "Lookup*"},
	"net/http":               {"DefaultClient", "DefaultTransport", "Client", "Get", "Head", "Post", "PostForm"},
	"crypto/tls":             {"Dial*"},
	"golang.org/x/net/proxy": {"*"},
}

// TestOnlyTheGuardConnects fails when code finds a way of its own to the network. Such side paths are
// how other readers were breached.
func TestOnlyTheGuardConnects(t *testing.T) {
	const root = "../.."
	files := 0
	err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() && (d.Name() == "node_modules" || strings.HasPrefix(d.Name(), ".") && path != root) {
			return filepath.SkipDir
		}
		if !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
			return nil
		}
		name, _ := filepath.Rel(root, path)
		for _, dir := range mayConnect {
			if filepath.ToSlash(filepath.Dir(name)) == dir {
				return nil
			}
		}
		files++
		for _, found := range connections(t, path, nil) {
			t.Errorf("%s uses %s. Every connection to a page goes through netguard", name, found)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if files < 20 {
		t.Errorf("only %d files were looked at", files)
	}
}

func connections(t *testing.T, path string, source any) []string {
	t.Helper()
	f, err := parser.ParseFile(token.NewFileSet(), path, source, 0)
	if err != nil {
		t.Fatal(err)
	}
	names := map[string][]string{}
	for _, i := range f.Imports {
		full, _ := strconv.Unquote(i.Path.Value)
		name := full[strings.LastIndex(full, "/")+1:]
		if i.Name != nil {
			name = i.Name.Name
		}
		if list, ok := connects[full]; ok {
			names[name] = list
		}
	}
	var found []string
	ast.Inspect(f, func(n ast.Node) bool {
		s, ok := n.(*ast.SelectorExpr)
		if c, isLiteral := n.(*ast.CompositeLit); isLiteral {
			// The type may be named anywhere. Only making one opens a new way out.
			if s, ok := c.Type.(*ast.SelectorExpr); ok && s.Sel.Name == "Transport" {
				found = append(found, "a Transport of its own")
			}
		}
		if !ok {
			return true
		}
		pkg, ok := s.X.(*ast.Ident)
		if !ok {
			return true
		}
		for _, name := range names[pkg.Name] {
			start, any := strings.CutSuffix(name, "*")
			if s.Sel.Name == name || any && strings.HasPrefix(s.Sel.Name, start) {
				found = append(found, pkg.Name+"."+s.Sel.Name)
			}
		}
		return true
	})
	return found
}

func TestTheRuleSeesSidePaths(t *testing.T) {
	for _, code := range []string{
		`import "net"; func f() { net.Dial("tcp", "x") }`, `import "net"; var d net.Dialer`, `import n "net"; func f() { n.LookupHost("x") }`,
		`import "net/http"; func f() { http.Get("x") }`, `import "net/http"; var c = &http.Client{}`, `import "net/http"; var c = http.Transport{}`,
		`import "net/http"; var c = http.DefaultClient`, `import "crypto/tls"; func f() { tls.Dial("tcp", "x", nil) }`,
	} {
		if len(connections(t, "x.go", "package x\n"+code)) == 0 {
			t.Errorf("missed: %s", code)
		}
	}
	if found := connections(t, "x.go", `package x; import "net/http"; type s struct { t *http.Transport }; var h = http.StatusOK`); len(found) > 0 {
		t.Errorf("found %q", found)
	}
}
