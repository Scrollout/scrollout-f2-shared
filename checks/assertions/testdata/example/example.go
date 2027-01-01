// Package example has good and wrong assertions. A wrong one has the wanted text in its comment.
package example

import (
	"errors"
	"os"
	"slices"
	"strings"

	"other.example"

	"example/platform"
)

type queue struct {
	items []string
	taken int
}

func (q *queue) isEmpty() bool { return len(q.items) == 0 }

func (q *queue) take() bool {
	q.taken++
	return true
}

func (q *queue) takeLater() bool { return q.take() }

func local(text string) bool {
	parts := strings.Split(text, ".")
	count := 0
	for range parts {
		count++
	}
	return count > 1
}

func alias(q *queue) bool {
	other := q
	other.taken = 0
	return true
}

func good(q *queue, name string) error {
	err := errors.Join(
		platform.Present("q", q), platform.Text("name", name),
		platform.Parameter("name", local(name), "set a domain"),
		platform.Parameter("q", !q.isEmpty() && slices.Contains(q.items, name), "add the name"),
	)
	name = strings.ToLower(name)
	return errors.Join(err, platform.Text("name", name))
}

func constants(name string) error {
	const isOn = true
	return errors.Join(
		platform.Parameter("a", true, "x"),           // want: always the same result
		platform.Parameter("b", isOn || false, "x"),  // want: always the same result
		platform.Text("c", "text"),                   // want: always the same result
		platform.Parameter(name, len("a") > 0, name), // want: always the same result
	)
}

func neverNil(count int, q queue, any any) error {
	return errors.Join(
		platform.Present("count", count), // want: is never nil
		platform.Present("q", q),         // want: is never nil
		platform.Present("any", any),
	)
}

func sideEffects(q *queue, wait <-chan bool) error {
	found := 0
	return errors.Join(
		platform.Parameter("a", q.take(), "x"),                               // want: side effect: q.take
		platform.Parameter("b", q.takeLater(), "x"),                          // want: side effect: q.takeLater
		platform.Parameter("c", <-wait, "x"),                                 // want: side effect: <-wait
		platform.Parameter("d", os.Remove("x") == nil, "x"),                  // want: side effect: os.Remove
		platform.Parameter("e", func() bool { found++; return true }(), "x"), // want: side effect: a write to found
		platform.Parameter("h", alias(q), "x"),                               // want: side effect: alias
		platform.Parameter("f", slices.ContainsFunc(q.items, func(x string) bool { return x == "" }), "x"),
		platform.Parameter("g", slices.ContainsFunc(q.items, func(string) bool { found++; return true }), "x"), // want: side effect: a write to found
	)
}

func twice(count int) error {
	return errors.Join(
		platform.Parameter("a", count > 0, "x"),
		platform.Parameter("b", count > 0, "y"), // want: is the same as an earlier one
	)
}

func literals(items []string) error {
	return errors.Join(
		platform.Parameter("a", slices.IsSorted(items), "x"),
		platform.Parameter("b", slices.ContainsFunc(items, func(x string) bool { return x == "" }), "x"),
		platform.Parameter("c", slices.ContainsFunc(items, func(x string) bool { return x == "a" }), "y"),
		platform.Parameter("d", slices.ContainsFunc(items, func(x string) bool { return x == "a" }), "y"), // want: is the same as an earlier one
	)
}

func outside(count int) error {
	return other.Join(
		other.Positive("a", count),
		other.Positive("b", count), // want: is the same as an earlier one
	)
}

// The same text again, but another value: each write is to a part of a variable.
func changed(q *queue, items []string, count *int) error {
	err := errors.Join(
		platform.Parameter("a", q.taken > 0, "x"), platform.Parameter("b", items[0] != "", "x"), platform.Parameter("c", *count > 0, "x"),
	)
	q.taken = 1
	items[0] = "a"
	*count = 1
	return errors.Join(
		err, platform.Parameter("a", q.taken > 0, "x"), platform.Parameter("b", items[0] != "", "x"), platform.Parameter("c", *count > 0, "x"),
	)
}

func none() { platform.Require(nil) }
