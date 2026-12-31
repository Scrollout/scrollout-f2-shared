// Package recorder records the path of each call in a changed copy of Go code. "crapscore instrument" copies this file into
// each Go module of the copy, so the file uses only the standard library.
//
// A row has the number of the module, the constant 1, and the count of each outcome. Each process has a file of its own in the
// folder CRAP_PATHS. A row goes to the file only if it adds to the rank of the earlier rows of this process.
package recorder

import (
	"errors"
	"fmt"
	"os"
	"slices"
	"strconv"
	"sync"
)

// prime is the modulus of the elimination. A product of two smaller numbers is below 2^53, so the recorders of all languages can use it.
const prime = 67_108_859

// Frame has the counts of one call. Only this call uses it.
type Frame struct {
	module int
	counts []int64
	isDone bool
}

// table has the file of this process, and the rows that it needs to know the rank.
type table struct {
	// folder and faults keep the values from the start of the program, because the measured code can change them.
	folder string
	faults *os.File

	lock sync.Mutex
	// file is nil before the first row.
	file *os.File
	// reduced has the independent rows of each module, at the index of their first column that is not 0. This column has the value 1.
	reduced map[int][][]int64
}

//nolint:gochecknoglobals // The inserted code of all packages shares the one file of the process.
var rows = &table{folder: os.Getenv("CRAP_PATHS"), faults: os.Stderr, reduced: map[int][][]int64{}}

// Enter starts the frame of one call. The columns are the constant 1 and the outcomes of the module.
func Enter(module, columns int) *Frame {
	parameter("module", module > 0, "must be 1 or higher")
	parameter("columns", columns > 0, "must be 1 or higher")
	if rows.folder == "" {
		stop(errors.New("the environment variable CRAP_PATHS is missing"))
	}
	counts := make([]int64, columns)
	counts[0] = 1
	return &Frame{module: module, counts: counts}
}

// Decide counts the outcome of a condition, and gives back its value. The next column belongs to the false outcome.
func Decide[B ~bool](frame *Frame, column int, value B) B {
	parameter("frame", frame != nil, "must not be nil")
	if !value {
		column++
	}
	frame.Hit(column)
	return value
}

// Hit counts one outcome.
func (f *Frame) Hit(column int) {
	parameter("column", column > 0 && column < len(f.counts), "must be the one of an outcome")
	f.counts[column]++
}

// Done completes the path of the call. A second "Done" does nothing.
func (f *Frame) Done() {
	if f.isDone {
		return
	}
	f.isDone = true
	if err := rows.add(f); err != nil {
		stop(err)
	}
}

// DoneWith completes the path of the call, and gives back the argument of "panic".
func DoneWith(frame *Frame, value any) any {
	parameter("frame", frame != nil, "must not be nil")
	frame.Done()
	return value
}

// parameter ends the program if the value of a parameter is wrong. Only wrong inserted code can cause it. The inserted code cannot
// handle an error, and the measured code could recover a panic.
//
//assertions:check
func parameter(name string, isValid bool, rule string) {
	if !isValid {
		stop(fmt.Errorf("parameter %s: %s", name, rule))
	}
}

// stop ends the program, because a missing row would give a wrong score.
func stop(fault error) {
	// The exit code shows the fault too, so a failed write of the text changes nothing.
	_, _ = fmt.Fprintln(rows.faults, "crap recorder:", fault)
	os.Exit(1) //nolint:revive // deep-exit: the measured code must not go on.
}

// add writes the row of a call to the file if it adds to the rank.
func (t *table) add(frame *Frame) error {
	t.lock.Lock()
	defer t.lock.Unlock()
	if !t.isIndependent(frame) {
		return nil
	}
	line := strconv.AppendInt(nil, int64(frame.module), 10)
	for _, count := range frame.counts {
		line = strconv.AppendInt(append(line, '\t'), count, 10)
	}
	return t.write(append(line, '\n'))
}

// write writes to the file without a buffer, because the program can stop at any time.
func (t *table) write(line []byte) error {
	if t.file == nil {
		file, err := os.CreateTemp(t.folder, "*.tsv")
		if err != nil {
			return err
		}
		t.file = file
	}
	_, err := t.file.Write(line)
	return err
}

// isIndependent subtracts the known rows of the module from the row of a call. If a rest stays, the rest becomes a known row.
func (t *table) isIndependent(frame *Frame) bool {
	known := t.reduced[frame.module]
	if known == nil {
		known = make([][]int64, len(frame.counts))
		t.reduced[frame.module] = known
	}
	rest := slices.Clone(frame.counts)
	for column := range rest {
		// The first column is always 1. The subtraction for it brings each further number below the prime.
		factor := rest[column]
		if factor == 0 {
			continue
		}
		if known[column] == nil {
			known[column] = multiplied(rest, inverse(factor))
			return true
		}
		subtract(rest[column:], known[column][column:], factor)
	}
	return false
}

// multiplied gives the row multiplied by a factor.
func multiplied(row []int64, factor int64) []int64 {
	result := make([]int64, len(row))
	for column, value := range row {
		result[column] = value % prime * factor % prime
	}
	return result
}

// subtract subtracts another row multiplied by a factor from a row.
func subtract(row, other []int64, factor int64) {
	for column, value := range other {
		row[column] = (row[column]%prime + (prime-factor)*value) % prime
	}
}

// inverse gives the number whose product with the value is 1 modulo the prime. It is the power with the exponent prime-2.
func inverse(value int64) int64 {
	result := int64(1)
	for exponent := prime - 2; exponent > 0; exponent /= 2 {
		if exponent%2 == 1 {
			result = result * value % prime
		}
		value = value * value % prime
	}
	return result
}
