// Command ledger is a made-up service whose only dependency is a module its
// tools don't use, so tooldrag has nothing to report.
package main

import (
	"fmt"

	"example.com/clock"
)

func main() {
	fmt.Printf("ledger: clock %s, timeout %s\n", clock.Version, clock.Seconds(30))
}
