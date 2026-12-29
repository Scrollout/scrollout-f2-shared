// Package fixtures helps tests, so it does not count.
package fixtures

import "testing"

func Name(t *testing.T) string { return t.Name() }
