// Package exits has one small function for each way to leave a function.
// Each comment gives the complexity, and the tested paths of the calls in main.go.
package exits

import (
	"errors"
	"fmt"
	"os"
	"sync"
)

// errRefused has an initial value without a decision, which is permitted.
var errRefused = errors.New("refused")

// started shows that both functions "init" ran.
var started []string

// The two functions "init" have the names init and init#2.
func init() {
	started = append(started, "first")
}

func init() {
	started = append(started, "second")
}

// Started has no decision.
func Started() []string { return started }

// Swap ends with "return" without a value, and at the end of its body: complexity 2, 2 paths.
func Swap(values []int) {
	if len(values) < 2 {
		return
	}
	values[0], values[1] = values[1], values[0]
}

// Pair gives several results.
func Pair() (int, error) {
	return 4, nil
}

// Forward returns the results of one call: complexity 2, 2 paths.
func Forward(permitted bool) (int, error) {
	if !permitted {
		return 0, errRefused
	}
	return Pair()
}

// Named has named results, and the deferred function changes one of them after "return".
// Complexity 2, 2 paths. The deferred function has complexity 1.
func Named(n int) (result int, err error) {
	defer func() { result *= 2 }()
	if n > 0 {
		result = n
		return
	}
	return -1, errRefused
}

// Constants returns values that get their type only from the results.
func Constants() (float64, uint8, any, []int) {
	return 1, 255, nil, nil
}

// Positive has a direct "panic", which is an exit: complexity 2, 2 paths.
func Positive(n int) int {
	if n <= 0 {
		panic("not positive")
	}
	return n
}

// Fail ends with "panic" and has no "return": complexity 1, 1 path.
func Fail(text string) int {
	panic(text)
}

// PassOn is left by the fault of a called function if n is 0. This is no exit: complexity 2, 1 path.
func PassOn(n int) int {
	if n < 0 {
		return 0
	}
	return Positive(n)
}

// Element gets only an index that is too high. The fault is no exit: complexity 1, 0 paths.
func Element(values []int, index int) int {
	return values[index]
}

// Caught gets only functions with a fault, and the deferred function stops each fault.
// So Caught never reaches an exit: complexity 1, 0 paths. A score of 1^3 / 1 + 1 = 2.
// The path of the deferred function counts: complexity 2. The value is never nil: 1 path.
func Caught(action func()) (text string) {
	defer func() {
		if fault := recover(); fault != nil {
			text = fmt.Sprint(fault)
		}
	}()
	action()
	return "no fault"
}

// Rescue stops its own direct "panic". The "panic" is an exit all the same: complexity 2, 2 paths.
func Rescue(n int) (text string) {
	defer func() { text += fmt.Sprint(recover()) }()
	if n < 0 {
		panic("minus")
	}
	return "fine "
}

// Depth calls itself. Each call is a path of its own: complexity 2, 2 paths in one call from outside.
func Depth(n int) int {
	if n == 0 {
		return 0
	}
	return 1 + Depth(n-1)
}

// Meet waits between its two decisions, until the other call is there too: complexity 3.
// The calls give true and false, and false and true: 2 paths.
func Meet(first, second bool, wait func()) string {
	text := ""
	if first {
		text += "first"
	}
	wait()
	if second {
		text += "second"
	}
	return text
}

// Together starts two calls of Meet at the same time. It and its two functions have no decision.
func Together() (left, right string) {
	var meeting, group sync.WaitGroup
	meeting.Add(2)
	wait := func() {
		meeting.Done()
		meeting.Wait()
	}
	group.Go(func() {
		left = Meet(true, false, wait)
	})
	right = Meet(false, true, wait)
	group.Wait()
	return left, right
}

// Serve never ends, because the channel is nil. The loop adds 0: complexity 1, 0 paths.
func Serve(in <-chan int) {
	for {
		<-in
	}
}

// Start has "go" and "defer", which add 0: complexity 1, 1 path.
func Start(log *[]string) {
	defer func() { *log = append(*log, "deferred") }()
	go Serve(nil)
	*log = append(*log, "started")
}

// Stop ends the program in a call of a library. This is no exit: complexity 1, 0 paths.
func Stop(code int) {
	os.Exit(code)
}
