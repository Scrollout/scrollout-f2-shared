// Command examples calls each example with fixed input, and compares each result with the expected one.
package main

import (
	"fmt"

	"example.org/examples/decisions"
	"example.org/examples/exits"
)

// main never reaches its end, because exits.Stop ends the program: complexity 1, 0 paths.
func main() {
	checkConditions()
	checkLoops()
	checkBranches()
	checkFunctions()
	checkExits()
	checkFaults()
	checkCalls()
	exits.Stop(0)
}

// check compares two values as text: complexity 2. No result is wrong: 1 path.
func check(name string, got, want any) {
	if fmt.Sprint(got) != fmt.Sprint(want) {
		panic(fmt.Sprintf("%s: got %v, want %v", name, got, want))
	}
}

func checkConditions() {
	check("NIST", decisions.NIST(true, true, 5), 5)
	check("NIST", decisions.NIST(false, false, 5), 5)
	check("Grade", decisions.Grade(-1), "minus")
	check("Grade", decisions.Grade(0), "zero")
	check("Grade", decisions.Grade(1), "plus")
	check("Both", decisions.Both(true, true), "both")
	check("Both", decisions.Both(true, false), "not both")
	check("Both", decisions.Both(false, true), "not both")
	check("Either", decisions.Either(true, false), true)
	check("Either", decisions.Either(false, false), false)
	check("Mixed", decisions.Mixed(false, false, false), false)
	check("Mixed", decisions.Mixed(true, true, true), true)
	check("Mixed", decisions.Mixed(true, false, true), false)
	check("Neither", decisions.Neither(false, false), "neither")
	check("Neither", decisions.Neither(true, false), "one")
	check("Flag.With", decisions.Flag(true).With(true), true)
	check("Flag.With", decisions.Flag(false).With(true), false)
	check("Allowed", decisions.Allowed(true, 4), "allowed")
	check("Allowed", decisions.Allowed(true, 3), "refused")
}

func checkLoops() {
	check("Count", decisions.Count(0), 0)
	check("Count", decisions.Count(3), 3)
	check("Count", decisions.Count(5), 10)
	check("Forever", decisions.Forever(0), 0)
	check("Forever", decisions.Forever(2), 2)
	check("Constant", decisions.Constant(1), 1)
	check("Constant", decisions.Constant(3), 3)
	check("Sum", decisions.Sum(nil), 0)
	check("Sum", decisions.Sum([]int{1, 2}), 3)
	check("Repeat", decisions.Repeat("ab", 2), "abab")
	check("Find", decisions.Find([]int{1}, 1), 0)
	check("Find", decisions.Find([]int{1}, 2), -1)
	check("Find", decisions.Find(nil, 1), -1)
	check("Grid", decisions.Grid(nil), 0)
	check("Grid", decisions.Grid([][]int{{}}), 0)
	check("Grid", decisions.Grid([][]int{{1}}), 1)
	check("Grid", decisions.Grid([][]int{{-1}}), 0)
	check("Grid", decisions.Grid([][]int{{0}}), 0)
	check("Again", decisions.Again(1), 1)
	check("Again", decisions.Again(3), 3)
}

func checkBranches() {
	check("Day", decisions.Day(1), "Monday")
	check("Day", decisions.Day(6), "weekend")
	check("Day", decisions.Day(7), "weekend")
	check("Day", decisions.Day(3), "work")
	check("Size", decisions.Size(1), "one")
	check("Size", decisions.Size(9), "large")
	check("Month", decisions.Month(1), "January")
	check("Month", decisions.Month(2), "February")
	check("Month", decisions.Month(3), "March")
	check("Month", decisions.Month(10), "late")
	check("Kind", decisions.Kind(nil), "nothing")
	check("Kind", decisions.Kind(1), "simple 1")
	check("Kind", decisions.Kind("a"), "simple a")
	check("Kind", decisions.Kind(2.5), "other")
	check("Level", decisions.Level(-1), "minus")
	check("Level", decisions.Level(0), "low")
	check("Level", decisions.Level(1), "low")
	check("Level", decisions.Level(5), "high")
	check("Window", decisions.Window(1), false)
	check("Window", decisions.Window(4), true)
	check("Window", decisions.Window(9), false)
	full := make(chan int, 1)
	full <- 1
	check("Pick", decisions.Pick(full, nil), 1)
	full <- 1
	check("Pick", decisions.Pick(nil, full), 101)
	value, ok := decisions.Try(nil)
	check("Try", value, -1)
	check("Try", ok, false)
}

func checkFunctions() {
	check("Adder", decisions.Adder(3)(4), 7)
	check("Adder", decisions.Adder(3)(-1), 3)
	check("Nest", decisions.Nest(), 80)
	check("Twice", decisions.Twice(), 2)
	check("Largest", decisions.Largest(1), 1)
	check("Largest", decisions.Largest("a", "b"), "b")
	check("Largest", decisions.Largest(3, 1), 3)
	var stack decisions.Stack[string]
	stack.Push("a")
	item, ok := stack.Pop()
	check("Stack.Pop", item, "a")
	check("Stack.Pop", ok, true)
	item, ok = stack.Pop()
	check("Stack.Pop", item, "")
	check("Stack.Pop", ok, false)
}

func checkExits() {
	check("Started", exits.Started(), "[first second]")
	pair, single := []int{1, 2}, []int{1}
	exits.Swap(pair)
	exits.Swap(single)
	check("Swap", pair, "[2 1]")
	check("Swap", single, "[1]")
	value, err := exits.Forward(true)
	check("Forward", value, 4)
	check("Forward", err, nil)
	value, err = exits.Forward(false)
	check("Forward", value, 0)
	check("Forward", err, "refused")
	value, err = exits.Named(3)
	check("Named", value, 6)
	check("Named", err, nil)
	value, err = exits.Named(0)
	check("Named", value, -2)
	check("Named", err, "refused")
	one, highest, nothing, list := exits.Constants()
	check("Constants", one, 1)
	check("Constants", highest, 255)
	check("Constants", nothing, nil)
	check("Constants", list == nil, true)
}

// checkFaults has four functions without a name. The fault leaves each one: complexity 1, 0 paths.
func checkFaults() {
	check("Positive", exits.Positive(3), 3)
	check("Positive", exits.Caught(func() {
		exits.Positive(0)
	}), "not positive")
	check("Fail", exits.Caught(func() {
		exits.Fail("always")
	}), "always")
	check("PassOn", exits.PassOn(-1), 0)
	check("PassOn", exits.Caught(func() {
		exits.PassOn(0)
	}), "not positive")
	check("Element", exits.Caught(func() {
		exits.Element([]int{1}, 1)
	}), "runtime error: index out of range [1] with length 1")
	check("Rescue", exits.Rescue(1), "fine <nil>")
	check("Rescue", exits.Rescue(-1), "minus")
}

func checkCalls() {
	check("Depth", exits.Depth(2), 2)
	left, right := exits.Together()
	check("Together", left, "first")
	check("Together", right, "second")
	var log []string
	exits.Start(&log)
	check("Start", log, "[started deferred]")
}
