package main

import (
	"go/ast"
	"go/token"
)

// cyclomatic returns McCabe complexity: 1 + decision points. Function
// literals are counted as part of the enclosing function.
func cyclomatic(fn ast.Node) int {
	c := 1
	ast.Inspect(fn, func(n ast.Node) bool {
		switch n := n.(type) {
		case *ast.IfStmt, *ast.ForStmt, *ast.RangeStmt:
			c++
		case *ast.CaseClause:
			if n.List != nil { // default clause has no list
				c++
			}
		case *ast.CommClause:
			if n.Comm != nil {
				c++
			}
		case *ast.BinaryExpr:
			if n.Op == token.LAND || n.Op == token.LOR {
				c++
			}
		}
		return true
	})
	return c
}

// cognitive returns cognitive complexity following the SonarSource rules
// (as adapted for Go by gocognit): structural increments plus nesting
// penalties, flat increments for else/else-if, labelled jumps, sequences of
// mixed logical operators and direct recursion.
func cognitive(fd *ast.FuncDecl) int {
	c := &cogState{name: fd.Name.Name, seen: map[*ast.BinaryExpr]bool{}}
	if fd.Recv != nil && len(fd.Recv.List) > 0 && len(fd.Recv.List[0].Names) > 0 {
		c.recv = fd.Recv.List[0].Names[0].Name
	}
	if fd.Body != nil {
		ast.Walk(cogVisitor{c: c}, fd.Body)
	}
	return c.score
}

type cogState struct {
	name, recv string
	score      int
	seen       map[*ast.BinaryExpr]bool
}

type cogVisitor struct {
	c       *cogState
	nesting int
}

func (v cogVisitor) inner() cogVisitor { return cogVisitor{v.c, v.nesting + 1} }

func (v cogVisitor) Visit(n ast.Node) ast.Visitor {
	switch n := n.(type) {
	case *ast.IfStmt:
		v.ifStmt(n, false)
		return nil
	case *ast.ForStmt:
		v.structure(n.Body, n.Init, n.Cond, n.Post)
		return nil
	case *ast.RangeStmt:
		v.structure(n.Body, n.X)
		return nil
	case *ast.SwitchStmt:
		v.structure(n.Body, n.Init, n.Tag)
		return nil
	case *ast.TypeSwitchStmt:
		v.structure(n.Body, n.Init, n.Assign)
		return nil
	case *ast.SelectStmt:
		v.structure(n.Body)
		return nil
	case *ast.FuncLit:
		ast.Walk(v.inner(), n.Body)
		return nil
	case *ast.BranchStmt:
		if n.Tok == token.GOTO || n.Label != nil {
			v.c.score++
		}
	case *ast.BinaryExpr:
		if (n.Op == token.LAND || n.Op == token.LOR) && !v.c.seen[n] {
			v.c.logical(n)
		}
	case *ast.CallExpr:
		if v.c.isRecursive(n) {
			v.c.score++
		}
	}
	return v
}

// structure scores a loop, switch or select: one increment plus the current
// nesting, its header clauses walked at this depth (nil ones skipped) and its
// body one level deeper.
func (v cogVisitor) structure(body *ast.BlockStmt, clauses ...ast.Node) {
	v.c.score += 1 + v.nesting
	for _, cl := range clauses {
		if cl != nil {
			ast.Walk(v, cl)
		}
	}
	ast.Walk(v.inner(), body)
}

func (v cogVisitor) ifStmt(n *ast.IfStmt, elseIf bool) {
	if elseIf {
		v.c.score++
	} else {
		v.c.score += 1 + v.nesting
	}
	if n.Init != nil {
		ast.Walk(v, n.Init)
	}
	ast.Walk(v, n.Cond)
	ast.Walk(v.inner(), n.Body)
	switch e := n.Else.(type) {
	case *ast.IfStmt:
		v.ifStmt(e, true)
	case *ast.BlockStmt:
		v.c.score++
		ast.Walk(v.inner(), e)
	}
}

// logical adds one point per run of identical logical operators in a chain,
// so "a && b && c" is 1 and "a && b || c" is 2. Parenthesised groups are
// separate chains and are scored when visited.
func (c *cogState) logical(b *ast.BinaryExpr) {
	var ops []token.Token
	var walk func(e ast.Expr)
	walk = func(e ast.Expr) {
		if x, ok := e.(*ast.BinaryExpr); ok && (x.Op == token.LAND || x.Op == token.LOR) {
			c.seen[x] = true
			walk(x.X)
			ops = append(ops, x.Op)
			walk(x.Y)
		}
	}
	walk(b)
	var last token.Token
	for _, op := range ops {
		if op != last {
			c.score++
			last = op
		}
	}
}

func (c *cogState) isRecursive(call *ast.CallExpr) bool {
	switch f := call.Fun.(type) {
	case *ast.Ident:
		return c.recv == "" && f.Name == c.name
	case *ast.SelectorExpr:
		id, ok := f.X.(*ast.Ident)
		return ok && c.recv != "" && id.Name == c.recv && f.Sel.Name == c.name
	}
	return false
}

// funcName renders a function as Name, T.Name or (*T).Name.
func funcName(fd *ast.FuncDecl) string {
	if fd.Recv == nil || len(fd.Recv.List) == 0 {
		return fd.Name.Name
	}
	t := fd.Recv.List[0].Type
	star := false
	if s, ok := t.(*ast.StarExpr); ok {
		star, t = true, s.X
	}
	switch x := t.(type) {
	case *ast.IndexExpr:
		t = x.X
	case *ast.IndexListExpr:
		t = x.X
	}
	name := "?"
	if id, ok := t.(*ast.Ident); ok {
		name = id.Name
	}
	if star {
		return "(*" + name + ")." + fd.Name.Name
	}
	return name + "." + fd.Name.Name
}
