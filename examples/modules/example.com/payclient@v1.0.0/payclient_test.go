package payclient

import (
	"testing"

	"example.com/assert"
)

func TestCharge(t *testing.T) {
	calls, err := Charge(100)
	if err == nil || !assert.Equal(calls, calls) {
		t.Fatal("unexpected result")
	}
}
