## ❌ Title

The check changes one condition of the code at a time. Then a test must fail.

| Result | Changes |
|---|---|
| ✅ A test failed | 1 |
| ⚠️ No test noticed it | 1 |

Noticed: **50.00%**. The limit is 80 %.

### No test noticed these changes

| Place | Change |
|---|---|
| a.go:10 | The opposite condition, e.g. `==` → `!=` |

```text
ERROR: efficacy is below the efficacy-threshold
```
