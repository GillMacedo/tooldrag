package main

import (
	"testing"

	"example.com/assert"
	"example.com/payclient"
	"example.com/retry"
)

func TestChargeRetries(t *testing.T) {
	calls, _ := payclient.Charge(1)
	if !assert.Equal(calls, retry.Attempts()) {
		t.Fatalf("got %d calls, want %d", calls, retry.Attempts())
	}
}
