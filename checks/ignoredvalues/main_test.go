package main

import (
	"testing"

	"golang.org/x/tools/go/analysis/analysistest"
)

func TestIgnoredValues(t *testing.T) {
	t.Parallel()
	_ = analysistest.Run(t, analysistest.TestData(), analyzer(), "example")
}
