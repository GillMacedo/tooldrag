// Package clock is a made-up library for tooldrag's examples.
package clock

// Version is the version of this module.
const Version = "v1.0.0"

// Seconds returns n seconds as a string.
func Seconds(n int) string {
	return itoa(n) + "s"
}

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	s := ""
	for n > 0 {
		s = string(rune('0'+n%10)) + s
		n /= 10
	}
	return s
}
