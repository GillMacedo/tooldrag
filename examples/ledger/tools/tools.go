//go:build tools

// Package tools records the developer tools this module builds with
// go run, so go.mod pins their versions.
package tools

import (
	_ "example.com/lintkit/cmd/lintkit"
)
