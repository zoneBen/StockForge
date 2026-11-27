// Package clock provides an injectable UTC clock so domain logic is testable.
package clock

import "time"

// Clock returns the current UTC time.
type Clock interface {
	Now() time.Time
}

// System is the production clock. All values are UTC.
type System struct{}

// Now returns the current time in UTC.
func (System) Now() time.Time { return time.Now().UTC() }

// Func adapts a function to the Clock interface (tests).
type Func func() time.Time

// Now calls the underlying function and normalizes to UTC.
func (f Func) Now() time.Time { return f().UTC() }
