// Package assert has the checks of the parameters. Each error names the parameter, and never its value.
package assert

import (
	"fmt"
	"net"
	"net/url"
	"reflect"
	"slices"
	"strconv"
	"strings"
)

// Parameter gives an error that names the parameter, unless its value is valid. The rule says which values are.
// The text never has the value, because it can be a secret.
//
//assertions:check
func Parameter(name string, isValid bool, rule string) error {
	if isValid {
		return nil
	}
	return fmt.Errorf("parameter %s: %s", name, rule)
}

// Text refuses an empty text, also one with only spaces.
//
//assertions:check
func Text(name, value string) error {
	return Parameter(name, strings.TrimSpace(value) != "", "set a text")
}

// Present refuses nil, also a nil pointer or function inside an interface.
//
//assertions:check
func Present(name string, value any) error {
	found := reflect.ValueOf(value)
	canBeNil := []reflect.Kind{reflect.Chan, reflect.Func, reflect.Map, reflect.Pointer, reflect.Slice, reflect.UnsafePointer}
	isNil := !found.IsValid() || slices.Contains(canBeNil, found.Kind()) && found.IsNil()
	return Parameter(name, !isNil, "nil is not a value for it")
}

// WebAddress accepts http or https with a host. An address with a user, a query or a fragment is no base for other addresses.
//
//assertions:check
func WebAddress(name, address string) error {
	parsed, err := url.Parse(address)
	if err != nil {
		// The error of the library has the value, so it gets no place in the text.
		parsed = &url.URL{}
	}
	isWeb := parsed.Scheme == "http" || parsed.Scheme == "https"
	isBase := parsed.User == nil && !strings.ContainsAny(address, "?#")
	return Parameter(name, isWeb && isBase && parsed.Hostname() != "" && isPort(parsed.Port(), true),
		"use an address with http or https and a host, e.g. https://a.example")
}

// ListenAddress accepts an address with a port, e.g. :8080 or 127.0.0.1:8080. The port 0 takes any free one.
//
//assertions:check
func ListenAddress(name, address string) error {
	_, port, err := net.SplitHostPort(address)
	return Parameter(name, err == nil && (port == "0" || isPort(port, false)), "use an address with a port, e.g. :8080")
}

func isPort(text string, isOptional bool) bool {
	if text == "" {
		return isOptional
	}
	number, err := strconv.ParseUint(text, 10, 16)
	return err == nil && number > 0
}

// Require ends the work after a mistake of the program. It is only for functions that cannot return an error.
// The recovery is in the package platform: for a request, Observe answers with an error. For a task of a Service, the service stops
// in order, and the platform starts it again.
func Require(err error) {
	if err != nil {
		panic(err)
	}
}
