// Package paths calculates the tested paths of each module from the rows of the recorders.
//
// A row has the counts of one call: the constant 1, and how often each outcome of each decision occurred. The number of
// independent paths is the rank of the matrix of all rows (NIST SP 500-235, sections 2.3 and 9.1).
package paths

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"math/big"
	"slices"
	"strconv"
	"strings"

	"github.com/Scrollout/scrollout-f2-shared/checks/crapscore/source"
)

// Rows has the independent rows of each module, from all processes.
type Rows struct {
	// modules has the number of a module as a row has it, so no number of a row changes in a conversion.
	modules map[int64]*matrix
}

// matrix has only the rows that are independent. So it has at most as many rows as columns.
type matrix struct {
	complexity source.Complexity
	columns    int
	rows       []row
}

// row starts with zeros. Its first other number is 1, in the column pivot. Each later row of the matrix has 0 in this column.
type row struct {
	pivot  int
	values []*big.Rat
}

// New starts without a row.
func New(modules []source.Module) (*Rows, error) {
	all := make(map[int64]*matrix, len(modules))
	for _, module := range modules {
		all[int64(module.Number)] = &matrix{complexity: module.Complexity, columns: module.Columns()}
	}
	if err := source.Parameter("modules", len(all) == len(modules), "each module needs a number of its own"); err != nil {
		return nil, err
	}
	return &Rows{modules: all}, nil
}

// Read adds the rows of one process. It gives all wrong rows, and none of them counts. The name is only for the messages.
func (r *Rows) Read(name string, from io.Reader) error {
	if err := errors.Join(
		source.Parameter("name", name != "", "an empty name is no file"),
		source.Parameter("from", from != nil, "nil is not a value for it"),
	); err != nil {
		return err
	}
	var faults []error
	// A Scanner has a limit for the length of a line.
	lines := bufio.NewReader(from)
	for number := 1; ; number++ {
		line, err := lines.ReadString('\n')
		if err != nil && !errors.Is(err, io.EOF) {
			return errors.Join(append(faults, fmt.Errorf("%s:%d: %w", name, number, err))...)
		}
		text, isComplete := strings.CutSuffix(line, "\n")
		if isComplete {
			err = r.add(text)
		} else if text != "" {
			err = errors.New("the row is not complete")
		}
		if err != nil && !errors.Is(err, io.EOF) {
			faults = append(faults, fmt.Errorf("%s:%d: %w", name, number, err))
		}
		if !isComplete {
			return errors.Join(faults...)
		}
	}
}

// add gives the first fault of a wrong row.
func (r *Rows) add(line string) error {
	var numbers []int64
	for text := range strings.SplitSeq(line, "\t") {
		number, err := strconv.ParseInt(text, 10, 64)
		if err != nil {
			return fmt.Errorf("%q is not a whole number", text)
		}
		numbers = append(numbers, number)
	}
	module, counts := numbers[0], numbers[1:]
	known, isKnown := r.modules[module]
	if !isKnown {
		return fmt.Errorf("unknown module %d", module)
	}
	if len(counts) != known.columns {
		return fmt.Errorf("module %d needs %d columns, this row has %d", module, known.columns, len(counts))
	}
	if index := slices.IndexFunc(counts, func(count int64) bool { return count < 0 }); index >= 0 {
		return fmt.Errorf("negative number %d", counts[index])
	}
	if counts[0] != 1 {
		return fmt.Errorf("the first column of module %d must be 1", module)
	}
	known.add(counts)
	return nil
}

// add is one step of the Gaussian elimination. It keeps the row only if it is independent of the other rows.
// The fractions are exact, so the order of the rows does not change their number.
func (m *matrix) add(counts []int64) {
	values := make([]*big.Rat, len(counts))
	for column, count := range counts {
		values[column] = new(big.Rat).SetInt64(count)
	}
	for _, known := range m.rows {
		factor := values[known.pivot]
		if factor.Sign() == 0 {
			continue
		}
		for column := known.pivot; column < len(values); column++ {
			if known.values[column].Sign() != 0 {
				product := new(big.Rat).Mul(factor, known.values[column])
				values[column] = new(big.Rat).Sub(values[column], product)
			}
		}
	}
	pivot := slices.IndexFunc(values, func(value *big.Rat) bool { return value.Sign() != 0 })
	if pivot < 0 {
		return
	}
	first := values[pivot]
	for column := pivot; column < len(values); column++ {
		values[column] = new(big.Rat).Quo(values[column], first)
	}
	m.rows = append(m.rows, row{pivot: pivot, values: values})
}

// Tested gives the rank of all rows of a module, with exact numbers. Without a row, it is 0.
func (r *Rows) Tested(module source.Number) (source.TestedPaths, error) {
	known, isKnown := r.modules[int64(module)]
	if err := source.Parameter("module", isKnown, "no module has this number"); err != nil {
		return 0, err
	}
	// Only a fault of a recorder or of a reader can cause it.
	if len(known.rows) > int(known.complexity) {
		return 0, fmt.Errorf("module %d: %d independent paths are more than the complexity %d", module, len(known.rows), known.complexity)
	}
	return source.TestedPaths(len(known.rows)), nil
}
