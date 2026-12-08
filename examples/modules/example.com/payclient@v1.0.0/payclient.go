// Package payclient is a made-up client for a payment service. It retries
// failed calls with example.com/retry.
package payclient

import (
	"errors"

	"example.com/retry"
)

// Charge tries to charge a card and returns how many calls it made.
func Charge(cents int) (calls int, err error) {
	err = retry.Do(func() error {
		calls++
		return errors.New("payment service unavailable")
	})
	return calls, err
}
