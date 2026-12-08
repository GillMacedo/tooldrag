// Command billing is a made-up service that keeps its developer tools in
// tools.go, the pattern used before go.mod had tool directives.
package main

import (
	"fmt"

	"example.com/payclient"
	"example.com/retry"
)

func main() {
	calls, err := payclient.Charge(500)
	fmt.Printf("billing: retry %s made %d calls, then: %v\n", retry.Version, calls, err)
}
