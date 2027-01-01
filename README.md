# go-refactor

[![CI](https://github.com/johnmackenzie91/refactor-go/actions/workflows/ci.yml/badge.svg)](https://github.com/johnmackenzie91/refactor-go/actions/workflows/ci.yml)
[![License: MIT](https://img.shields.io/badge/license-MIT-blue.svg)](LICENSE)

A Claude Code plugin for guarded, metrics-driven refactoring of Go code.

## Features

- **CRAP + churn** decide *where* to refactor.
- **Mutation testing** (gremlins) proves the tests actually pin behaviour down before anything changes.
- **Hooks** enforce the workflow: tests and production code change in separate phases, tests run after every edit, and Claude can't finish with a red suite.

## Requirements

- Go 1.21 or newer (the helper is built from source on first use and cached in `~/.cache/go-refactor`)
- git (churn hotspots, diff-scoped mutation)
- gremlins for mutation testing (optional, see Install)

## Install

1. Add the marketplace from inside Claude Code:

   ```text
   /plugin marketplace add https://github.com/johnmackenzie91/refactor-go.git
   ```

2. Install the plugin:

   ```text
   /plugin install go-refactor@johnmackenzie91
   ```

3. Optionally, install gremlins for mutation testing:

   ```bash
   go install github.com/go-gremlins/gremlins/cmd/gremlins@latest
   ```

   `/go-refactor:assess` and `/go-refactor:refactor` check for go, git and gremlins when they start.

## Documentation

- [Usage](docs/usage.md): start here. Run `/go-refactor:assess ./...` to find a target, then refactor it. Also covers the skills, the agent and each stage of a refactor.
- [How the guard works](docs/guard.md): what the hooks block and run, and how to switch the guard off if you abandon a refactor.
- [Multi-module repos and custom builds](docs/multi-module.md): how package patterns map to modules, and how to set your own build and test commands.
- [The helper](docs/helper.md): the `refactor-tool.sh` and `mutate.sh` commands, and which scripts run when.
- [Development](docs/development.md): load the plugin from a clone and run the helper's tests.
- [Known limitations](docs/limitations.md): what the guard, mutation testing and coverage don't cover.

## Issues and contributing

Report bugs and request features on the [issue tracker](https://github.com/johnmackenzie91/refactor-go/issues). Before sending a change, see [CONTRIBUTING.md](CONTRIBUTING.md).
