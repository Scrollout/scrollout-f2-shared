package paths_test

import (
	"fmt"
	"math/big"
	"math/rand/v2"
	"slices"
	"strings"
	"testing"

	"github.com/Scrollout/scrollout-f2-shared/checks/crapscore/paths"
	"github.com/Scrollout/scrollout-f2-shared/checks/crapscore/source"
)

// prime is the number of the recorders. A rank that uses it too can be too low.
const prime = 67_108_859

// withDecisions gives a module that has only decisions with the given numbers of outcomes.
func withDecisions(number source.Number, outcomes ...int) source.Module {
	module := source.Module{Number: number, File: "a.go", Name: fmt.Sprintf("F%d", number), Line: 1, Language: source.LanguageGo, Complexity: 1, Measured: true}
	for index, count := range outcomes {
		module.Complexity += source.Complexity(count - 1)
		module.Outcomes = append(module.Outcomes, slices.Repeat([]source.Outcome{{Decision: index + 1, Name: "one"}}, count)...)
	}
	return module
}

func newRows(t testing.TB, modules ...source.Module) *paths.Rows {
	t.Helper()
	rows, err := paths.New(modules)
	if err != nil {
		t.Fatal(err)
	}
	return rows
}

func read(t *testing.T, rows *paths.Rows, name, content string) {
	t.Helper()
	if err := rows.Read(name, strings.NewReader(content)); err != nil {
		t.Fatal(err)
	}
}

func wantTested(t *testing.T, rows *paths.Rows, module source.Number, want source.TestedPaths) {
	t.Helper()
	if got, err := rows.Tested(module); err != nil || got != want {
		t.Errorf("module %d: error %v, got %d tested paths, want %d", module, err, got, want)
	}
}

// Two conditions, one after the other: the calls gave true and true, and false and false.
func TestExampleOfTheRecorder(t *testing.T) {
	t.Parallel()
	rows := newRows(t, withDecisions(12, 2, 2))
	read(t, rows, "a.tsv", "12\t1\t1\t0\t1\t0\n12\t1\t0\t1\t0\t1\n")
	wantTested(t, rows, 12, 2)
	read(t, rows, "b.tsv", "12\t1\t1\t0\t0\t1\n")
	wantTested(t, rows, 12, 3)
	// This path is the sum of the first two without the third one.
	read(t, rows, "c.tsv", "12\t1\t0\t1\t1\t0\n")
	wantTested(t, rows, 12, 3)
}

func TestRowsOfSeveralProcesses(t *testing.T) {
	t.Parallel()
	rows := newRows(t, withDecisions(1), withDecisions(2, 2), withDecisions(3, 3), withDecisions(4, 2))
	read(t, rows, "a.tsv", "2\t1\t1\t0\n1\t1\n3\t1\t0\t1\t0\n")
	read(t, rows, "empty.tsv", "")
	read(t, rows, "b.tsv", "3\t1\t0\t1\t0\n2\t1\t1\t0\n2\t1\t0\t1\n3\t1\t0\t0\t1\n")
	wantTested(t, rows, 1, 1)
	wantTested(t, rows, 2, 2)
	wantTested(t, rows, 3, 2)
	wantTested(t, rows, 4, 0)
}

func TestEqualRowsAreOnePath(t *testing.T) {
	t.Parallel()
	rows := newRows(t, withDecisions(1, 2))
	read(t, rows, "a.tsv", strings.Repeat("1\t1\t1\t0\n", 3))
	read(t, rows, "b.tsv", strings.Repeat("1\t1\t1\t0\n", 2))
	wantTested(t, rows, 1, 1)
}

// The rank is exact: modulo the prime of the recorders, both rows are equal.
func TestRankIsExact(t *testing.T) {
	t.Parallel()
	rows := newRows(t, withDecisions(1, 2), withDecisions(2, 2))
	read(t, rows, "a.tsv", fmt.Sprintf("1\t1\t%d\t1\n1\t1\t0\t1\n", prime))
	wantTested(t, rows, 1, 2)
	// A float has no exact value for these numbers.
	read(t, rows, "b.tsv", "2\t1\t9007199254740992\t1\n2\t1\t9007199254740993\t1\n")
	wantTested(t, rows, 2, 2)
}

func TestRefusedRows(t *testing.T) {
	t.Parallel()
	for content, want := range map[string]string{
		"99\t1\n":                               "a.tsv:1: unknown module 99",
		"0\t1\n":                                "a.tsv:1: unknown module 0",
		"-12\t1\n":                              "a.tsv:1: unknown module -12",
		"12\t1\t1\t0\t1\n":                      "a.tsv:1: module 12 needs 5 columns, this row has 4",
		"12\t1\t1\t0\t1\t0\t0\n":                "a.tsv:1: module 12 needs 5 columns, this row has 6",
		"12\n":                                  "a.tsv:1: module 12 needs 5 columns, this row has 0",
		"12\t1\t1\t0\t-1\t2\n":                  "a.tsv:1: negative number -1",
		"12\t1\t1\t0\tx\t2\n":                   `a.tsv:1: "x" is not a whole number`,
		"12\t1\t1\t0\t1.5\t2\n":                 `a.tsv:1: "1.5" is not a whole number`,
		"12\t1\t1\t0\t\t2\n":                    `a.tsv:1: "" is not a whole number`,
		"\n":                                    `a.tsv:1: "" is not a whole number`,
		"12\t1\t1\t0\t9223372036854775808\t2\n": `a.tsv:1: "9223372036854775808" is not a whole number`,
		"12\t2\t1\t0\t1\t0\n":                   "a.tsv:1: the first column of module 12 must be 1",
		"12\t1\t1\t0\t1\t0":                     "a.tsv:1: the row is not complete",
	} {
		rows := newRows(t, withDecisions(12, 2, 2))
		if err := rows.Read("a.tsv", strings.NewReader(content)); err == nil || err.Error() != want {
			t.Errorf("%q gave the error %v, want %s", content, err, want)
		}
		wantTested(t, rows, 12, 0)
	}
}

func TestAllRefusedRows(t *testing.T) {
	t.Parallel()
	rows := newRows(t, withDecisions(1, 2))
	err := rows.Read("paths/b.tsv", strings.NewReader("1\t1\t1\t0\n2\t1\n1\t1\t0\t1\n1\t1\t-1\t0\n1\t1"))
	want := "paths/b.tsv:2: unknown module 2\npaths/b.tsv:4: negative number -1\npaths/b.tsv:5: the row is not complete"
	if err == nil || err.Error() != want {
		t.Errorf("got the error %v, want %s", err, want)
	}
	wantTested(t, rows, 1, 2)
}

// A module can have more columns than a usual line of a text has characters.
func TestLongRow(t *testing.T) {
	t.Parallel()
	const outcomes = 100_000
	rows := newRows(t, withDecisions(1, outcomes))
	read(t, rows, "a.tsv", "1\t1\t1"+strings.Repeat("\t0", outcomes-1)+"\n")
	wantTested(t, rows, 1, 1)
}

func TestTestedRefuses(t *testing.T) {
	t.Parallel()
	rows := newRows(t, withDecisions(1, 2))
	if _, err := rows.Tested(2); err == nil || !strings.HasPrefix(err.Error(), "parameter module: ") {
		t.Errorf("unknown module: got the error %v", err)
	}
	// Such a third row is a fault of a recorder: a condition gives one of two outcomes.
	read(t, rows, "a.tsv", "1\t1\t1\t0\n1\t1\t0\t1\n1\t1\t0\t0\n")
	want := "module 1: 3 independent paths are more than the complexity 2"
	if _, err := rows.Tested(1); err == nil || err.Error() != want {
		t.Errorf("got the error %v, want %s", err, want)
	}
}

func TestReadRefusesNoInput(t *testing.T) {
	t.Parallel()
	if err := newRows(t).Read("a.tsv", nil); err == nil || !strings.HasPrefix(err.Error(), "parameter from: ") {
		t.Errorf("got the error %v", err)
	}
}

func TestRandomMatrices(t *testing.T) {
	t.Parallel()
	random := rand.New(rand.NewPCG(1, 2)) //nolint:gosec // G404: the same numbers in each run are the goal.
	for number := range 300 {
		matrix := randomRows(random)
		decisions := slices.Repeat([]int{2}, len(matrix[0])/2)
		rows := newRows(t, withDecisions(1, decisions...))
		read(t, rows, "a.tsv", textOf(matrix))
		if got, err := rows.Tested(1); err != nil || got != rankOf(matrix) {
			t.Fatalf("matrix %d: error %v, got %d, want %d\n%s", number, err, got, rankOf(matrix), textOf(matrix))
		}
	}
}

// randomRows gives the rows of a loop with conditions in its body. The first condition is the one of the loop.
// With few iterations, many rows are equal or the sum of others.
func randomRows(random *rand.Rand) [][]int64 {
	// high is so large that a product of two numbers does not fit into 64 bits.
	const high = 1 << 40
	conditions := random.IntN(4)
	limit := []int64{2, prime * 2, high}[random.IntN(3)]
	var all [][]int64
	for range 1 + random.IntN(9) {
		iterations := random.Int64N(limit)
		row := []int64{1, iterations, 1}
		for range conditions {
			isTrue := random.Int64N(iterations + 1)
			row = append(row, isTrue, iterations-isTrue)
		}
		all = append(all, row)
	}
	return all
}

func textOf(rows [][]int64) string {
	var text strings.Builder
	for _, row := range rows {
		_, _ = text.WriteString("1")
		for _, value := range row {
			_, _ = fmt.Fprintf(&text, "\t%d", value)
		}
		_, _ = text.WriteString("\n")
	}
	return text.String()
}

// rankOf uses another method than the code: it finds the largest part of the matrix with a determinant other than 0.
// It takes one row after the other, and keeps it if the Gram determinant with the kept rows is not 0.
func rankOf(rows [][]int64) source.TestedPaths {
	var kept [][]int64
	for _, row := range rows {
		if candidate := append(slices.Clone(kept), row); determinant(products(candidate)).Sign() != 0 {
			kept = candidate
		}
	}
	return source.TestedPaths(len(kept))
}

// products gives the scalar product of each pair of rows.
func products(rows [][]int64) [][]*big.Int {
	all := make([][]*big.Int, len(rows))
	for index, row := range rows {
		for _, other := range rows {
			sum := new(big.Int)
			for column := range row {
				_ = sum.Add(sum, new(big.Int).Mul(big.NewInt(row[column]), big.NewInt(other[column])))
			}
			all[index] = append(all[index], sum)
		}
	}
	return all
}

// determinant follows the rule of Laplace for the first row.
func determinant(matrix [][]*big.Int) *big.Int {
	if len(matrix) == 0 {
		return big.NewInt(1)
	}
	sum := new(big.Int)
	for column, value := range matrix[0] {
		var smaller [][]*big.Int
		for _, row := range matrix[1:] {
			smaller = append(smaller, slices.Delete(slices.Clone(row), column, column+1))
		}
		part := new(big.Int).Mul(value, determinant(smaller))
		if column%2 == 1 {
			_ = part.Neg(part)
		}
		_ = sum.Add(sum, part)
	}
	return sum
}

// The reader never stops the program. A wrong row takes no path away, and rows that it reads a second time add none.
func FuzzRead(f *testing.F) {
	f.Add("12\t1\t1\t0\t1\t0\n12\t1\t0\t1\t0\t1\n")
	f.Add("12\t1\t1\t0\t-1\n\n99\n12\t1")
	f.Add("1\t1\n1\t9223372036854775807\n")
	f.Fuzz(func(t *testing.T, content string) {
		rows := newRows(t, withDecisions(1), withDecisions(12, 2, 2))
		read(t, rows, "b.tsv", "12\t1\t1\t0\t1\t0\n")
		first := rows.Read("a.tsv", strings.NewReader(content))
		before, faultBefore := rows.Tested(12)
		if before < 1 && faultBefore == nil {
			t.Error("the path of the first process is gone")
		}
		second := rows.Read("a.tsv", strings.NewReader(content))
		after, faultAfter := rows.Tested(12)
		if fmt.Sprint(first, before, faultBefore) != fmt.Sprint(second, after, faultAfter) {
			t.Errorf("first %v, %d, %v, then %v, %d, %v", first, before, faultBefore, second, after, faultAfter)
		}
	})
}
