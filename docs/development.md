# Development

To work on the plugin itself, install the pinned Go toolchain with [mise](https://mise.jdx.dev). The version lives in `mise.toml` and matches `go.work`:

```bash
mise install
```

Then, from the root of your clone, check your tools, and validate and load the plugin:

```bash
./scripts/check-deps.sh
claude plugin validate .
claude --plugin-dir .
```

Run the helper's tests with `cd tool && go test ./...`.
