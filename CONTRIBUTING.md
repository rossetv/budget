# Contributing

Pull requests are welcome. For anything big, open a draft first so we can agree on the approach.
Report security problems [privately](SECURITY.md).

## Where things are

![The packages: web and mcp ask view, which uses rules and planner and reads store; web asks weather, for a rounded place and only once someone allowed their location; reader, fx, prices and alerts work in the background; store keeps everything in SQLite](docs/code-map.svg)

These are folders in `internal/`. The types they share are in `internal/model`, and every path and rule between them is
in the [contract](docs/contract.md), a reference to look things up in.

## Run and check

| Command | Does |
|---|---|
| `go run ./cmd/dev` | runs the app on http://127.0.0.1:8080 with a pretend bank; `-state x` lists what else it can show |
| `make check` | secret scan, gofmt, vet, lint and tests |
| `make browser` | walks what can become of a goal's save, then opens the app in headless Chrome, on a phone and a computer, light and dark |
| `JOBS=7 node test/browser/run.mjs` | the browser checks alone, seven shards side by side; `MODULE=name` or `ONLY=pattern` narrows them |
| `make hooks` | runs `make check` and the secret scan before each push |

You need Go 1.27.5, with `gitleaks` and `golangci-lint` on your `PATH`.

## Send it

- Branch from `main` as `fix/…`, `feat/…` or `ci/…`, with one logical change per pull request.
- Write [Conventional Commits](https://www.conventionalcommits.org/): `fix(web): show category names in full`.
- Test new behaviour, and add a regression test for a bug fix.
- For a bug, say which image (`sha-<commit>`) you ran, and leave secrets out of the logs.
