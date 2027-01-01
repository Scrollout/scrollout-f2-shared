package report_test

import (
	"math/big"
	"testing"

	"github.com/Scrollout/scrollout-f2-shared/checks/crapscore/report"
	"github.com/Scrollout/scrollout-f2-shared/checks/crapscore/source"
)

// highest is above each complexity for which a rounding error is possible.
const highest = 400

func scoreOf(t *testing.T, complexity source.Complexity, tested source.TestedPaths, isMeasured bool) report.Score {
	t.Helper()
	score, err := report.ScoreOf(source.Module{Complexity: complexity, Measured: isMeasured}, tested)
	if err != nil {
		t.Fatal(err)
	}
	return score
}

type scoreTest struct {
	complexity source.Complexity
	tested     source.TestedPaths
	text       string
	coverage   string
	isWithin   bool
	missing    source.TestedPaths
	canPass    bool
}

func (want scoreTest) check(t *testing.T, isMeasured bool) {
	t.Helper()
	score := scoreOf(t, want.complexity, want.tested, isMeasured)
	missing, canPass := score.Missing()
	got := scoreTest{want.complexity, want.tested, score.String(), score.Coverage(), score.IsWithin(), missing, canPass}
	if got != want {
		t.Errorf("got  %+v\nwant %+v", got, want)
	}
}

func TestScore(t *testing.T) {
	t.Parallel()
	for _, want := range []scoreTest{
		{1, 0, "2.00", "0.00", true, 0, true},
		{1, 1, "1.00", "1.00", true, 0, true},
		{3, 2, "3.33", "0.67", true, 0, true},
		{5, 0, "30.00", "0.00", true, 0, true},
		{6, 0, "42.00", "0.00", false, 1, true},
		{6, 1, "26.83", "0.17", true, 0, true},
		// By hand, 0.125 and 8.125 give 0.13 and 8.13.
		{8, 1, "50.88", "0.13", false, 2, true},
		{8, 7, "8.13", "0.88", true, 0, true},
		{10, 4, "31.60", "0.40", false, 1, true},
		{18, 12, "30.00", "0.67", true, 0, true},
		{19, 0, "380.00", "0.00", false, 14, true},
		{30, 29, "30.03", "0.97", false, 1, true},
		{30, 30, "30.00", "1.00", true, 0, true},
		{31, 0, "992.00", "0.00", false, 0, false},
		{31, 31, "31.00", "1.00", false, 0, false},
	} {
		want.check(t, true)
	}
}

func TestScoreWithoutAMeasurement(t *testing.T) {
	t.Parallel()
	for _, want := range []scoreTest{
		{1, 0, "2.00", "not measured", true, 0, true},
		{5, 0, "30.00", "not measured", true, 0, true},
		{6, 0, "42.00", "not measured", false, 0, false},
		{19, 0, "380.00", "not measured", false, 0, false},
	} {
		want.check(t, false)
	}
}

// The smallest number of tested paths for each complexity.
func TestNecessaryPaths(t *testing.T) {
	t.Parallel()
	for complexity, want := range map[source.Complexity]source.TestedPaths{
		1: 0, 2: 0, 3: 0, 4: 0, 5: 0, 6: 1, 7: 2, 8: 3, 10: 5, 14: 8, 18: 12, 20: 15, 25: 20, 30: 30,
	} {
		if got, canPass := scoreOf(t, complexity, 0, true).Missing(); !canPass || got != want {
			t.Errorf("complexity %d: got %d and %t, want %d", complexity, got, canPass, want)
		}
		if want > 0 {
			wantWithin(t, complexity, want-1, false)
		}
		wantWithin(t, complexity, want, true)
	}
}

func wantWithin(t *testing.T, complexity source.Complexity, tested source.TestedPaths, want bool) {
	t.Helper()
	if got := scoreOf(t, complexity, tested, true).IsWithin(); got != want {
		t.Errorf("complexity %d with %d tested paths: within the limit is %t, want %t", complexity, tested, got, want)
	}
}

// The comparison and the text agree with exact fractions. So no score above 30 shows as 30.00.
func TestEachScoreIsExact(t *testing.T) {
	t.Parallel()
	for complexity := range int64(highest) {
		for tested := range complexity + 2 {
			wantExactScore(t, complexity+1, tested)
		}
	}
}

func wantExactScore(t *testing.T, complexity, tested int64) {
	t.Helper()
	untested := complexity - tested
	exact := big.NewRat(untested*untested*untested, complexity)
	_ = exact.Add(exact, big.NewRat(complexity, 1))
	score := scoreOf(t, source.Complexity(complexity), source.TestedPaths(tested), true)
	isWithin := exact.Cmp(big.NewRat(30, 1)) <= 0
	if score.IsWithin() != isWithin || score.String() != exact.FloatString(2) || !isWithin && score.String() == "30.00" {
		t.Fatalf("complexity %d, tested paths %d: got %s and %t, want %s", complexity, tested, score, score.IsWithin(), exact)
	}
}

func TestScoreOfRefuses(t *testing.T) {
	t.Parallel()
	for name, test := range map[string]struct {
		complexity source.Complexity
		tested     source.TestedPaths
		isMeasured bool
	}{
		"no complexity":                   {0, 0, true},
		"negative number of paths":        {3, -1, true},
		"more paths than the complexity":  {3, 4, true},
		"paths of an unmeasured module":   {3, 1, false},
		"negative complexity, no measure": {-1, 0, false},
	} {
		if score, err := report.ScoreOf(source.Module{Complexity: test.complexity, Measured: test.isMeasured}, test.tested); err == nil {
			t.Errorf("%s: no error, got %v", name, score)
		}
	}
}
