// Package expect has the helpers of the tests.
package expect

import (
	"encoding/json"
	"fmt"
	"reflect"
	"strings"
	"testing"
)

// Must gives the value of a call that has correct parameters.
func Must[T any](value T, err error) T {
	if err != nil {
		panic(err)
	}
	return value
}

// NoError ends the test at an error.
func NoError(t testing.TB, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

// Equal compares two values with all their parts.
func Equal(t testing.TB, what string, got, want any) {
	t.Helper()
	if !reflect.DeepEqual(got, want) {
		t.Errorf("%s = %+v, want %+v", what, got, want)
	}
}

// WrongCall is one use of a function with one wrong value.
type WrongCall struct {
	Function, Parameter string
	Call                func() error
}

// RefuseAll needs an error or a clear panic that names the parameter. A fault of the runtime does not count.
func RefuseAll(t testing.TB, calls []WrongCall) {
	t.Helper()
	for _, wrong := range calls {
		if err := faultOf(wrong.Call); err == nil || !strings.Contains(err.Error(), "parameter "+wrong.Parameter+":") {
			t.Errorf("%s with a wrong %s: %v", wrong.Function, wrong.Parameter, err)
		}
	}
}

func faultOf(call func() error) (err error) {
	defer func() {
		if fault := recover(); fault != nil {
			err = fmt.Errorf("panic: %v", fault)
		}
	}()
	return call()
}

// KnownSenders needs the address of the sender in each warning and error of a log.
func KnownSenders(t testing.TB, log string) {
	t.Helper()
	for text := range strings.Lines(log) {
		var line map[string]any
		NoError(t, json.Unmarshal([]byte(text), &line))
		if (line["level"] == "WARN" || line["level"] == "ERROR") && line["sourceAddress"] == nil {
			t.Errorf("the entry does not name the sender: %s", text)
		}
	}
}
