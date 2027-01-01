// Command assertions measures how many assertions the functions of one Go module have on average, and checks each one:
//
//	assertions <file with the limits> <folder of the module>
//
// An assertion is a call of a function with the comment "//assertions:check". No tool can know that a condition never
// occurs in a real execution, so the name of the called function says it. Packages that import "testing" do not count.
package main

import (
	"errors"
	"fmt"
	"io"
	"math"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

const (
	// goal is the average that the rule wants. A limit never needs to be higher.
	goal = 2
)

func main() {
	if err := run(os.Args[1:], os.Stdout); err != nil {
		_, _ = fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func run(arguments []string, out io.Writer) error {
	if len(arguments) != 2 {
		return errors.New("usage: assertions <file with the limits> <folder of the module>")
	}
	limits, err := os.ReadFile(arguments[0]) //nolint:gosec // G703: the Makefile gives this file.
	if err != nil {
		return err
	}
	folder, err := filepath.Abs(arguments[1])
	if err != nil {
		return err
	}
	limit, err := limitOf(string(limits), filepath.Base(folder))
	if err != nil {
		return err
	}
	found, err := measure(folder)
	if err != nil {
		return err
	}
	_, _ = fmt.Fprintf(out, "%d assertions in %d functions: %.2f for each. Limit: %.2f, goal: %d.\n",
		found.assertions, found.functions, found.density(), limit, goal)
	err = checkLimit(found, limit)
	for _, fault := range found.faults {
		err = errors.Join(err, errors.New(fault))
	}
	return err
}

type result struct {
	functions, assertions int
	faults                []string
}

func (r result) density() float64 { return float64(r.assertions) / float64(r.functions) }

// limitOf finds the line of a module: its folder, a tab and the limit.
func limitOf(limits, module string) (float64, error) {
	for line := range strings.Lines(limits) {
		if name, limit, _ := strings.Cut(strings.TrimSpace(line), "\t"); name == module {
			return strconv.ParseFloat(limit, 64)
		}
	}
	return 0, fmt.Errorf("the module %s has no limit", module)
}

func checkLimit(found result, limit float64) error {
	// step is how far the average can be above the limit before the limit must follow it.
	const step = 0.05
	switch {
	case found.functions == 0:
		return errors.New("the module has no function")
	case limit < 0 || limit > goal:
		return fmt.Errorf("the limit %.2f is not from 0 to %d", limit, goal)
	case found.density() < limit:
		return fmt.Errorf("%.3f assertions for each function are below the limit %.2f: add assertions, never lower the limit", found.density(), limit)
	case min(found.density(), goal) > limit+step:
		return fmt.Errorf("raise the limit %.2f to %.2f, so the average cannot fall again", limit, math.Floor(min(found.density(), goal)*100)/100)
	default:
		return nil
	}
}
