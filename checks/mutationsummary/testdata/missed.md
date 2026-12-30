## ✅ Title

The check changes one condition of the code at a time. Then a test must fail.

| Result | Changes |
|---|---|
| ✅ A test failed | 16 |
| ✅ The tests did not end | 2 |
| ⚠️ No test noticed it | 4 |

Noticed: **84.21%**. The limit is 80 %.

### No test noticed these changes

| Place | Change |
|---|---|
| internal/a/a.go:10 | The opposite condition, e.g. `==` → `!=` |
| internal/a/a.go:12 | The limit itself, e.g. `<` → `<=` |
| b.go:3 | `&&` ↔ `\|\|` |
| b.go:4 | OTHER_CHANGE |
