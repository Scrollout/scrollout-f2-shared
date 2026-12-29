// Package example has calls with and without an ignored value.
package example

import (
	"context"
	"time"
)

func none() {}

func one() bool { return true }

func two() (int, error) { return 0, nil }

func calls(ctx context.Context, list []int) {
	none()
	one()       // want `the result of this call is ignored: write _ = before it`
	two()       // want `the result of this call is ignored`
	(one())     // want `the result of this call is ignored`
	go one()    // want `the result of this call is ignored`
	defer one() // want `the result of this call is ignored`
	defer none()

	timer := time.NewTimer(time.Second)
	defer timer.Stop()           // want `the result of this call is ignored`
	context.AfterFunc(ctx, none) // want `the result of this call is ignored`
	copy(list, list)             // want `the result of this call is ignored`
	recover()                    // want `the result of this call is ignored`
	clear(list)
	func() int { return 1 }() // want `the result of this call is ignored`

	_ = one()
	_, _ = two()
	defer func() { _ = timer.Stop() }()
	if one() {
		panic("used")
	}
}
