// Package retry is a made-up library for tooldrag's examples.
package retry

// Version is the version of this module.
const Version = "v1.4.0"

// Attempts is how many times Do calls f before it gives up.
func Attempts() int { return 5 }

// Do calls f until it returns nil, at most Attempts times.
func Do(f func() error) error {
	var err error
	for i := 0; i < Attempts(); i++ {
		if err = f(); err == nil {
			return nil
		}
	}
	return err
}
