package main

import (
	"bufio"
	"fmt"
	"go/token"
	"os"
	"strings"
)

type coverBlock struct {
	sl, sc, el, ec int
	stmts, count   int
}

// parseProfile reads a go test -coverprofile file, keyed by the profile's
// file name (import path + "/" + base name). Duplicate blocks, which appear
// when packages are covered by several test binaries, keep the highest count.
func parseProfile(path string) (map[string][]coverBlock, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	type key struct {
		file           string
		sl, sc, el, ec int
	}
	merged := map[key]*coverBlock{}
	var order []key
	sc := bufio.NewScanner(f)
	sc.Buffer(make([]byte, 1024*1024), 16*1024*1024)
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if line == "" || strings.HasPrefix(line, "mode:") {
			continue
		}
		i := strings.LastIndex(line, ":")
		if i < 0 {
			continue
		}
		var b coverBlock
		if _, err := fmt.Sscanf(line[i+1:], "%d.%d,%d.%d %d %d", &b.sl, &b.sc, &b.el, &b.ec, &b.stmts, &b.count); err != nil {
			return nil, fmt.Errorf("bad profile line %q: %w", line, err)
		}
		k := key{line[:i], b.sl, b.sc, b.el, b.ec}
		if prev, ok := merged[k]; ok {
			if b.count > prev.count {
				prev.count = b.count
			}
			continue
		}
		bb := b
		merged[k] = &bb
		order = append(order, k)
	}
	if err := sc.Err(); err != nil {
		return nil, err
	}
	out := map[string][]coverBlock{}
	for _, k := range order {
		out[k.file] = append(out[k.file], *merged[k])
	}
	return out, nil
}

// coverageFor sums statements of blocks that start inside [start, end].
func coverageFor(blocks []coverBlock, start, end token.Position) (total, covered int) {
	for _, b := range blocks {
		if posBefore(b.sl, b.sc, start.Line, start.Column) || posBefore(end.Line, end.Column, b.sl, b.sc) {
			continue
		}
		total += b.stmts
		if b.count > 0 {
			covered += b.stmts
		}
	}
	return total, covered
}

func posBefore(l1, c1, l2, c2 int) bool { return l1 < l2 || (l1 == l2 && c1 < c2) }
