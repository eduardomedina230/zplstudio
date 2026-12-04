# Contributing

Thanks for helping zplstudio read more of the ZPL that shows up on real labels.

## Setup

Go 1.27 or newer. Clone the repository and run:

```bash
go test -race ./...
make lint
```

`make lint` checks formatting and runs `go vet`, `staticcheck`, and `govulncheck` at the versions CI uses. Docker is optional and used by `make docker-build`.

The preview page is plain HTML, CSS, and JavaScript in `web/`. There is no frontend build.

## Tests

```bash
make test
make fuzz
```

`make fuzz` runs the parser and renderer fuzzers for 30 seconds each. They must not panic.

Golden images live in `testdata/golden/` and match every file in `examples/` at 8 dpmm. After a renderer change that should alter those images:

```bash
make golden
```

That is `go test ./... -update`. Review the PNG diff before committing it.

## Adding a ZPL command

1. **Parser.** Handle the command in `internal/parser`. Keep the printer state that later fields need, and append a `model.Warning` for a parameter this version does not apply. Do not panic.
2. **Model.** If the command draws something new, extend `internal/model` rather than overloading an unrelated element.
3. **Renderer.** Draw it in `internal/render`. Honor dots, `^FO` / `^FT`, and `^FR` the way the neighboring elements do. Keep the output deterministic.
4. **Test.** Add a unit test that locks the parsed values, next to the other command tests.
5. **Golden.** Put a small `.zpl` in `examples/` when the command is visible, run `make golden`, and commit the PNG.
6. **Docs.** Add a row to the table in `docs/supported-commands.md` and the summary table in `README.md`. Use `supported`, `partial`, or `planned`, and describe any limit in the notes.

A useful first change is a single barcode, code page, or client SDK that the roadmap already names. Look for issues labeled `good first issue`.

## Reporting an unsupported command

Open an issue with the unsupported-command template. Include the command and a short label with personal data removed. Unknown commands already render the rest of the label and record a warning.

## Conduct and security

This project uses the [Contributor Covenant 2.1](CODE_OF_CONDUCT.md). Report vulnerabilities in private; see [SECURITY.md](SECURITY.md).
