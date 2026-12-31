// Package report calculates the CRAP score of each module, and writes the report with all failures.
package report

import (
	"errors"
	"math/big"

	"github.com/Scrollout/scrollout-f2-shared/checks/crapscore/source"
)

const (
	// limit is the highest permitted score.
	limit = 30
	// decimals is the number of decimal places in each text.
	decimals = 2
)

// Score is the CRAP score of one module: (v - a)³ / v + v, for the complexity v and the tested paths a.
type Score struct {
	complexity source.Complexity
	tested     source.TestedPaths
	isMeasured bool
}

// ScoreOf refuses a complexity below 1, tested paths below 0 or above the complexity, and tested paths of a module without a
// measurement.
func ScoreOf(module source.Module, tested source.TestedPaths) (Score, error) {
	if err := errors.Join(
		source.Parameter("module", module.Complexity >= 1, "its complexity starts at 1"),
		source.Parameter("tested", tested >= 0 && int(tested) <= int(module.Complexity), "use a number from 0 to the complexity"),
		source.Parameter("tested", module.Measured || tested == 0, "a module without a measurement has no tested path"),
	); err != nil {
		return Score{}, err
	}
	return Score{complexity: module.Complexity, tested: tested, isMeasured: module.Measured}, nil
}

// IsWithin compares the score with the limit. It uses only whole numbers, so it has no rounding error.
func (s Score) IsWithin() bool {
	complexity := int(s.complexity)
	untested := complexity - int(s.tested)
	// The score is never below the complexity. So the first condition also keeps the numbers of the second one small.
	return complexity <= limit && untested*untested*untested+complexity*complexity <= limit*complexity
}

// Missing gives the smallest number of further paths. The second value is false if a split is necessary.
func (s Score) Missing() (source.TestedPaths, bool) {
	if !s.isMeasured {
		return 0, s.IsWithin()
	}
	untested := source.TestedPaths(s.complexity) - s.tested
	for further := range untested + 1 {
		if (Score{complexity: s.complexity, tested: s.tested + further, isMeasured: true}).IsWithin() {
			return further, true
		}
	}
	return 0, false
}

func (s Score) String() string { return s.exact().FloatString(decimals) }

// Coverage is the part of the independent paths that the tests executed, from 0 to 1.
func (s Score) Coverage() string {
	if !s.isMeasured {
		return "not measured"
	}
	return big.NewRat(int64(s.tested), int64(s.complexity)).FloatString(decimals)
}

func (s Score) exact() *big.Rat {
	complexity := big.NewInt(int64(s.complexity))
	untested := big.NewInt(int64(s.complexity) - int64(s.tested))
	cube := new(big.Int).Exp(untested, big.NewInt(3), nil)
	fraction := new(big.Rat).SetFrac(cube, complexity)
	return new(big.Rat).Add(fraction, new(big.Rat).SetInt(complexity))
}
