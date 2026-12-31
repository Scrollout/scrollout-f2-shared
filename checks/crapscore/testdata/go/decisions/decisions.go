// Package decisions has one small function for each rule that adds to the complexity.
// Each comment gives the complexity, and the tested paths of the calls in main.go.
package decisions

import (
	"cmp"
	"fmt"
)

// NIST is the example of NIST SP 500-235, section 5.2. It is wrong if only one of the conditions is true.
// Complexity 3. The calls give true and true, and false and false: each branch, but only 2 of 3 paths.
func NIST(first, second bool, a int) int {
	if first {
		a++
	}
	if second {
		a--
	}
	return a
}

// Grade has "if" and "else if": complexity 3. Each outcome occurs: 3 paths.
func Grade(n int) string {
	if n < 0 {
		return "minus"
	} else if n == 0 {
		return "zero"
	} else {
		return "plus"
	}
}

// Count has a loop with a condition: complexity 2.
// 0, 3, and 5 iterations give the rows (1 0 1), (1 3 1), and (1 5 1). Their rank is 2.
func Count(n int) int {
	sum := 0
	for i := 0; i < n; i++ {
		sum += i
	}
	return sum
}

// Forever has a loop without a condition, which adds 0. Only the "if" counts: complexity 2, 2 paths.
func Forever(limit int) int {
	n := 0
	for {
		if n >= limit {
			return n
		}
		n++
	}
}

// Constant has a loop with a constant condition, which counts: complexity 3.
// The condition is never false, so only 2 paths are possible.
func Constant(limit int) int {
	n := 0
	for true {
		n++
		if n >= limit {
			break
		}
	}
	return n
}

// Sum has a loop over a list: complexity 2. An empty list and two values give 2 paths.
func Sum(values []int) int {
	sum := 0
	for _, value := range values {
		sum += value
	}
	return sum
}

// Repeat has a loop over a range of numbers: complexity 2. One call gives 1 path.
func Repeat(text string, n int) string {
	all := ""
	for range n {
		all += text
	}
	return all
}

// Find leaves a loop over a list with "return": complexity 3.
// Found, not found, and an empty list give 3 paths.
func Find(values []int, wanted int) int {
	for i, value := range values {
		if value == wanted {
			return i
		}
	}
	return -1
}

// Both has "&&" in a condition: complexity 3. All 3 ways through the condition occur.
func Both(first, second bool) string {
	if first && second {
		return "both"
	}
	return "not both"
}

// Either has "||" outside a condition. Only the left part is a decision: complexity 2, 2 paths.
func Either(first, second bool) bool {
	return first || second
}

// Mixed has two operators outside a condition: complexity 3. "!" adds 0. 3 paths.
func Mixed(a, b, c bool) bool {
	return a && (b || !c)
}

// Neither has "!" around a condition with two parts: complexity 3. The second part is never true: 2 paths.
func Neither(first, second bool) string {
	if !(first || second) {
		return "neither"
	}
	return "one"
}

// Flag is an own Boolean type.
type Flag bool

// With returns a value of the own type: complexity 2, 2 paths.
func (f Flag) With(other Flag) Flag {
	return f && other
}

// Allowed joins the own type with a comparison, which has no type of its own: complexity 3.
// The first part is never false: 2 paths.
func Allowed(f Flag, n int) string {
	if f && n > 3 {
		return "allowed"
	}
	return "refused"
}

// Day has a "switch" with a value and a default branch: 3 outcomes, complexity 3.
// Two values for one branch are one outcome. 3 paths.
func Day(n int) string {
	switch n {
	default:
		return "work"
	case 1:
		return "Monday"
	case 6, 7:
		return "weekend"
	}
}

// Size has a "switch" without a default branch. The implicit one counts: 3 outcomes, complexity 3.
// The second branch never runs: 2 paths.
func Size(n int) string {
	size := "large"
	switch n {
	case 1:
		size = "one"
	case 2:
		size = "two"
	}
	return size
}

// Month has 9 branches and the implicit one: complexity 10. 4 of them run: 4 paths, score 6^3 / 10 + 10.
func Month(n int) string {
	name := "late"
	switch n {
	case 1:
		name = "January"
	case 2:
		name = "February"
	case 3:
		name = "March"
	case 4:
		name = "April"
	case 5:
		name = "May"
	case 6:
		name = "June"
	case 7:
		name = "July"
	case 8:
		name = "August"
	case 9:
		name = "September"
	}
	return name
}

// Kind has a "switch" over types: 3 branches and the implicit one, complexity 4.
// No call gives an error value: 3 paths.
func Kind(value any) string {
	switch v := value.(type) {
	case nil:
		return "nothing"
	case int, string:
		return fmt.Sprintf("simple %v", v)
	case error:
		return v.Error()
	}
	return "other"
}

// Level has a "switch" without a value. Each condition has two outcomes, and the comma counts as "||".
// So there are 3 decisions: complexity 4. 4 paths.
func Level(n int) string {
	switch {
	case n < 0:
		return "minus"
	case n == 0, n == 1:
		return "low"
	default:
		return "high"
	}
}

// Window has "&&" in a case of a "switch" without a value: complexity 3.
// The missing default branch adds nothing, because it is the false outcome. 3 paths.
func Window(n int) bool {
	switch {
	case n > 2 && n < 6:
		return true
	}
	return false
}

// Pick has a "select" with two cases and no implicit outcome: complexity 2, 2 paths.
func Pick(first, second <-chan int) int {
	select {
	case value := <-first:
		return value
	case value := <-second:
		return value + 100
	}
}

// Try has a "select" with one case and a default branch: complexity 2. Only the default branch runs: 1 path.
func Try(in <-chan int) (int, bool) {
	select {
	case value, ok := <-in:
		return value, ok
	default:
		return -1, false
	}
}

// Grid has two loops and two conditions: complexity 5. The label adds 0.
// Five lists give 5 paths: empty, one empty row, a sum, a skipped row, and a stop.
func Grid(rows [][]int) int {
	sum := 0
rows:
	for _, row := range rows {
		for _, value := range row {
			if value < 0 {
				continue rows
			}
			if value == 0 {
				break rows
			}
			sum += value
		}
	}
	return sum
}

// Again has a "goto", which adds 0: complexity 2. No repetition and two repetitions give 2 paths.
func Again(attempts int) int {
	tries := 0
again:
	tries++
	if tries < attempts {
		goto again
	}
	return tries
}

// Adder has no decision. The "if" belongs to the function without a name: complexity 1 and 2.
func Adder(n int) func(int) int {
	return func(m int) int {
		if m < 0 {
			return n
		}
		return n + m
	}
}

// Nest has two functions without a name, and the first one has one of its own: Nest/1, Nest/1/1, and Nest/2.
func Nest() int {
	first := func() int {
		inner := func() int {
			return 7
		}
		return inner() + 1
	}
	second := func(n int) int {
		return n * 10
	}
	return second(first())
}

// Twice is on the same line as the function without a name in it.
func Twice() int { return func() int { return 2 }() }

// Largest is a generic function with a loop and a condition: complexity 3. It runs for two types. 3 paths.
func Largest[T cmp.Ordered](largest T, rest ...T) T {
	for _, value := range rest {
		if value > largest {
			largest = value
		}
	}
	return largest
}

// Stack is a generic type.
type Stack[T any] struct {
	items []T
}

// Push is a method without a decision.
func (s *Stack[T]) Push(item T) {
	s.items = append(s.items, item)
}

// Pop is a method of a generic type: complexity 2, 2 paths.
func (s *Stack[T]) Pop() (T, bool) {
	if len(s.items) == 0 {
		var zero T
		return zero, false
	}
	last := s.items[len(s.items)-1]
	s.items = s.items[:len(s.items)-1]
	return last, true
}

// Five runs in no call. Complexity 5 and 0 paths give a score of exactly 30, which is within the limit.
func Five(a, b, c, d bool) bool {
	if a && b && c && d {
		return true
	}
	return false
}

// Six runs in no call. Complexity 6 and 0 paths give a score of 42.
func Six(a, b, c, d, e bool) bool {
	if a && b || c && d || e {
		return true
	}
	return false
}
