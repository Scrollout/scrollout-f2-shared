// Package platform has the assertions of the example.
package platform

import "errors"

// Parameter is an assertion. Its own body does not count.
//
//assertions:check
func Parameter(name string, isValid bool, rule string) error {
	if isValid {
		return nil
	}
	return errors.New(name + ": " + rule)
}

//assertions:check
func Text(name, value string) error { return Parameter(name, value != "", "set a text") }

//assertions:check
func Present(name string, value any) error { return Parameter(name, value != nil, "set a value") }

// Require is no assertion.
func Require(err error) {
	if err != nil {
		panic(err)
	}
}
