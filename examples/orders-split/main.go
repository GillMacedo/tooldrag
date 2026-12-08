// Command orders is a made-up service. It charges a card through
// example.com/payclient, which retries failed calls with example.com/retry.
package main

import (
	"fmt"

	"example.com/clock"
	"example.com/payclient"
	"example.com/retry"
)

func main() {
	calls, err := payclient.Charge(1999)
	fmt.Printf("orders: retry %s made %d calls in %s, then: %v\n", retry.Version, calls, clock.Seconds(calls), err)
}
