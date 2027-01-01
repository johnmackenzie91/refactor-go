# Contributing

## Reporting a bug

Open an issue on the [issue tracker](https://github.com/johnmackenzie91/refactor-go/issues).

Please include:

- the plugin version, shown by `claude plugin list`
- the command you ran, such as `/go-refactor:assess ./...`
- what happened, and what you expected instead
- the output of `claude --version` and `go version`, plus `gremlins --version` if the problem is with mutation testing

## Making a change

For anything large, open an issue first so we can agree on the approach. [Development](docs/development.md) explains how to set up the tools and load the plugin from a clone.

Before opening a pull request against `main`, run these from the repository root:

```bash
(cd tool && go vet ./... && go test -race ./...)
shellcheck scripts/*.sh
claude plugin validate .
```

CI runs all of these except `claude plugin validate .`.

If you change the helper in `tool/`, add or update tests to cover it.

Write commit messages in the style of the existing history: a type, an optional scope and a short summary. For example:

```text
fix(scripts): quote shell arguments flagged by shellcheck
```
