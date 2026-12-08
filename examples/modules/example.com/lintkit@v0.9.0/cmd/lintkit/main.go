// Command lintkit is a made-up developer tool. It requires newer versions of
// retry and assert than the example services use.
package main

import (
	"fmt"

	"example.com/assert"
	"example.com/astutil"
	"example.com/retry"
)

func main() {
	fmt.Println(astutil.Name(), "retry", retry.Version, "assert", assert.Version)
}
