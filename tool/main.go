// Command refactor-tool computes CRAP scores, churn hotspots and mutation
// testing summaries for Go code, and implements the Claude Code hooks used by
// the go-refactor plugin. It depends only on the standard library.
package main

import (
	"fmt"
	"os"
)

const usage = `refactor-tool: CRAP, churn and mutation summaries for Go refactoring.

Usage:
  refactor-tool crap      [flags] [packages]   rank functions by CRAP score
  refactor-tool hotspots  [flags] [packages]   rank by CRAP weighted by git churn
  refactor-tool compare   -before a.json -after b.json
  refactor-tool mutants   -report gremlins.json [-match id]
  refactor-tool state     start|phase|show|end
  refactor-tool hook      pre-edit|post-edit|stop   (called by Claude Code hooks)

Run "refactor-tool <command> -h" for flags.
`

func main() {
	if len(os.Args) < 2 {
		fmt.Fprint(os.Stderr, usage)
		os.Exit(2)
	}
	args := os.Args[2:]
	var err error
	switch os.Args[1] {
	case "crap":
		err = cmdCrap(args)
	case "hotspots":
		err = cmdHotspots(args)
	case "compare":
		err = cmdCompare(args)
	case "mutants":
		err = cmdMutants(args)
	case "state":
		err = cmdState(args)
	case "hook":
		os.Exit(cmdHook(args))
	case "help", "-h", "--help":
		fmt.Print(usage)
		return
	default:
		fmt.Fprintf(os.Stderr, "unknown command %q\n\n%s", os.Args[1], usage)
		os.Exit(2)
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "refactor-tool:", err)
		os.Exit(1)
	}
}
