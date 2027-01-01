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

The module `checks` has five programs for the static analysis, and one for the summary of the mutation check:

| Program | Finds |
|---|---|
| `assertions` | Functions with too few assertions, and assertions that prove nothing |
| `ignoredvalues` | Ignored return values without `_ =` |
| `privatelinks` | Links that only insiders can open: another repository of the owner, or an internal address |
| `sqltext` | SQL text outside of `.sql` files |
| `crapscore` | Functions whose complexity is too high for their tested paths: a CRAP score above 30 |
| `mutationsummary` | Conditions that no test checks, as a table in Markdown |

## Work on it

The machine needs only Docker and `make`.

```bash
make check
```

### CRAP score

`make check-crap` calculates the CRAP (Change Risk Anti-Patterns) score of each function: complexity² × (1 − coverage)³ + complexity.
The coverage is the number of tested basis paths divided by the complexity. The tests run in a changed copy that records each decision.

- **A score above 30 fails the check.** The output names the function and the missing paths. Add a test for another path, or split the function.
- **Shell, awk, and SQL have no measured coverage.** So their complexity can be at most 5.
- **`crap.yaml`** has the kind of each file, the groups of tests that count, and the accepted deviations. If you add a new kind of file, add a pattern for it.
- **All scores** are in `.cache/crap/report.tsv`.

## Release

- Use [semantic versioning](https://semver.org).
- Set two tags on the same commit: `v<version>` and `checks/v<version>`.
- Then update the version in each service.
