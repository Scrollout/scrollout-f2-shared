// Package other has assertions for other modules.
package other

import "errors"

// Positive is an assertion. It does not count as a function of the module that uses it.
//
//assertions:check
func Positive(name string, value int) error {
	if value > 0 {
		return nil
	}
	return errors.New(name)
}

// Join is no assertion.
func Join(faults ...error) error { return errors.Join(faults...) }
