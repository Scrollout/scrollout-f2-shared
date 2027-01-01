# Shared Go code of Scrollout F2

This module has the Go code that more than one service of the [Scrollout F2 gateway](https://github.com/Scrollout/scrollout-f2-gateway) uses.
Each service takes a fixed version of it, as any other dependency.

| Package | Content |
|---|---|
| `assert` | Checks of parameters. Each error names the parameter, never its value |
| `platform` | Settings, JSON log, trace context, ports with and without HTTPS, health port, orderly stop |
| `wait` | Repeats a failed step after random, growing waits |
| `identity` | HTTP client for the identity provider, with a circuit breaker |
| `postgres` | Sends the text of `.sql` files, migrates the tables, circuit breaker |
| `postgrestest`, `expect` | Only for tests: a database for each test, and helpers |

The module `checks` has four programs for the static analysis, and one for the summary of the mutation check:

| Program | Finds |
|---|---|
| `assertions` | Functions with too few assertions, and assertions that prove nothing |
| `ignoredvalues` | Ignored return values without `_ =` |
| `privatelinks` | Links that only insiders can open: another repository of the owner, or an internal address |
| `sqltext` | SQL text outside of `.sql` files |
| `mutationsummary` | Conditions that no test checks, as a table in Markdown |

## Work on it

The machine needs only Docker and `make`.

```bash
make check
```

It also shows the share of the statements that the tests run. It must be at least 90%. `go tool cover` reads the details from `.cache/go/coverage/`.

## Release

1. Merge the change into `main`.
2. Run `git fetch --tags` and `git tag --sort=-creatordate` to find the newest version.
3. Choose the next version. Use [semantic versioning](https://semver.org).
4. Set two tags on the merge commit in `main`: `v<version>` and `checks/v<version>`.
5. Push both tags.
6. In the [gateway](https://github.com/Scrollout/scrollout-f2-gateway), update the version in each `go.mod` that uses this repository, also in `tools/`.
