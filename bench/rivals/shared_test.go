package main

import (
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"testing"
)

// declarations returns the source of everything that a file declares, by name.
func declarations(t *testing.T, file string) map[string]string {
	raw, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	set := token.NewFileSet()
	f, err := parser.ParseFile(set, file, raw, 0)
	if err != nil {
		t.Fatal(err)
	}
	all := map[string]string{}
	for _, d := range f.Decls {
		source := string(raw[set.Position(d.Pos()).Offset:set.Position(d.End()).Offset])
		switch d := d.(type) {
		case *ast.FuncDecl:
			if d.Recv == nil {
				all[d.Name.Name] = source
			}
		case *ast.GenDecl:
			switch s := d.Specs[0].(type) {
			case *ast.TypeSpec:
				all[s.Name.Name] = source
			case *ast.ValueSpec:
				all[s.Names[0].Name] = source
			}
		}
	}
	return all
}

func TestSameScoring(t *testing.T) {
	theirs := declarations(t, "../score/main.go")
	for name, source := range declarations(t, "../score/table.go") {
		theirs[name] = source
	}
	for name, source := range declarations(t, "shared.go") {
		if theirs[name] != source {
			t.Errorf("%s is not as in bench/score", name)
		}
	}
	ours, err := os.ReadFile("visible.js")
	if err != nil {
		t.Fatal(err)
	}
	if their, _ := os.ReadFile("../score/visible.js"); string(ours) != string(their) {
		t.Error("visible.js is not as in bench/score")
	}
}
