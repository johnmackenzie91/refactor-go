package main

import (
	"go/ast"
	"go/parser"
	"go/token"
	"testing"
)

func parseFunc(t *testing.T, src string) *ast.FuncDecl {
	t.Helper()
	f, err := parser.ParseFile(token.NewFileSet(), "x.go", "package x\n"+src, 0)
	if err != nil {
		t.Fatal(err)
	}
	for _, d := range f.Decls {
		if fd, ok := d.(*ast.FuncDecl); ok {
			return fd
		}
	}
	t.Fatal("no func")
	return nil
}

func TestComplexity(t *testing.T) {
	tests := []struct {
		name     string
		src      string
		cyc, cog int
	}{
		{"straight line", `func f() int { return 1 }`, 1, 0},
		{"single if", `func f(a bool) { if a { return } }`, 2, 1},
		{"if else-if else", `func f(a, b bool) { if a { } else if b { } else { } }`, 3, 3},
		{"nested if in for", `func f(xs []int) { for _, x := range xs { if x > 0 { } } }`, 3, 3},
		{"switch cases", `func f(x int) { switch x { case 1: case 2: default: } }`, 3, 1},
		{"same logical ops", `func f(a, b, c bool) bool { return a && b && c }`, 3, 1},
		{"mixed logical ops", `func f(a, b, c bool) bool { return a && b || c }`, 3, 2},
		{"paren group", `func f(a, b, c bool) bool { return a && (b || c) }`, 3, 2},
		{"labelled break", `func f() { L: for { break L } }`, 2, 2},
		{"recursion", `func f(n int) int { if n == 0 { return 0 }; return f(n-1) }`, 2, 2},
		{"method recursion", `func (t *T) f(n int) { t.f(n) }`, 1, 1},
		{"closure nests", `func f() { g := func() { if true { } }; g() }`, 2, 2},
		{"select", `func f(c chan int) { select { case <-c: default: } }`, 2, 1},

		// Statement forms walked by cogVisitor.Visit. A closure containing an
		// if is placed in each clause: the if scores 2 when the clause is
		// walked at the statement's own nesting level, so these pin both that
		// the clause is visited and at which depth.
		{"for nested body", `func f() { for { if true { } } }`, 3, 3},
		{"for init walked", `func f() { for i := func() int { if true { }; return 0 }(); i < 1; i++ { } }`, 3, 3},
		{"for cond walked", `func f() { for func() bool { if true { }; return false }() { } }`, 3, 3},
		{"for post walked", `func f() { for i := 0; i < 1; i = func() int { if true { }; return 1 }() { } }`, 3, 3},
		{"for cond logical", `func f(n int) { for i := 0; i < n && i < 9; i++ { } }`, 3, 2},
		{"for nested in if", `func f() { if true { for { } } }`, 3, 3},
		{"range x walked", `func f() { for range func() []int { if true { }; return nil }() { } }`, 3, 3},
		{"range nested in if", `func f(xs []int) { if true { for range xs { } } }`, 3, 3},
		{"tagless switch body nests", `func f() { switch { case true: if true { } } }`, 3, 3},
		{"switch init walked", `func f() { switch func() int { if true { }; return 0 }(); { } }`, 2, 3},
		{"switch tag walked", `func f() { switch func() int { if true { }; return 0 }() { } }`, 2, 3},
		{"switch nested in if", `func f() { if true { switch { } } }`, 2, 3},
		{"type switch", `func f(x any) { switch x.(type) { case int: } }`, 2, 1},
		{"type switch body nests", `func f(x any) { switch x.(type) { case int: if true { } } }`, 3, 3},
		{"type switch init walked", `func f(x any) { switch func() int { if true { }; return 0 }(); x.(type) { } }`, 2, 3},
		{"type switch assign walked", `func f() { switch y := func() any { if true { }; return nil }().(type) { default: _ = y } }`, 2, 3},
		{"type switch nested in if", `func f(x any) { if true { switch x.(type) { } } }`, 2, 3},
		{"select body nests", `func f(c chan int) { select { case <-c: if true { } } }`, 3, 3},
		{"select nested in if", `func f() { if true { select { } } }`, 2, 3},
		{"goto", `func f() { L: goto L }`, 1, 1},
		{"unlabelled break", `func f() { for { break } }`, 2, 1},
		{"labelled continue", `func f() { L: for { continue L } }`, 2, 2},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			fd := parseFunc(t, tt.src)
			if got := cyclomatic(fd); got != tt.cyc {
				t.Errorf("cyclomatic = %d, want %d", got, tt.cyc)
			}
			if got := cognitive(fd); got != tt.cog {
				t.Errorf("cognitive = %d, want %d", got, tt.cog)
			}
		})
	}
}

func TestFuncName(t *testing.T) {
	for src, want := range map[string]string{
		`func f() {}`:             "f",
		`func (T) f() {}`:         "T.f",
		`func (t *T) f() {}`:      "(*T).f",
		`func (t *G[K]) f() {}`:   "(*G).f",
		`func (t G[K, V]) f() {}`: "G.f",
	} {
		if got := funcName(parseFunc(t, src)); got != want {
			t.Errorf("%s: got %q want %q", src, got, want)
		}
	}
}

func TestCRAPScore(t *testing.T) {
	if got := crapScore(10, 0); got != 110 {
		t.Errorf("uncovered cc=10: got %v want 110", got)
	}
	if got := crapScore(10, 1); got != 10 {
		t.Errorf("covered cc=10: got %v want 10", got)
	}
	if got := crapScore(5, 0.5); got != 8.13 {
		t.Errorf("cc=5 half covered: got %v want 8.13", got)
	}
}

func TestCoverageFor(t *testing.T) {
	blocks := []coverBlock{
		{sl: 3, sc: 20, el: 5, ec: 2, stmts: 2, count: 1},  // inside
		{sl: 5, sc: 2, el: 6, ec: 3, stmts: 3, count: 0},   // inside, uncovered
		{sl: 10, sc: 1, el: 11, ec: 2, stmts: 4, count: 1}, // another func
	}
	total, covered := coverageFor(blocks, token.Position{Line: 3, Column: 20}, token.Position{Line: 7, Column: 1})
	if total != 5 || covered != 2 {
		t.Errorf("got total=%d covered=%d, want 5/2", total, covered)
	}
}
