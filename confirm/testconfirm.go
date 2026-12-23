//go:build testconfirm

package confirm

import (
	"errors"
	"os"
)

// A build made for the tests takes the user's reply from CG_TEST_CONFIRM, and
// has no confirmation channel without it. A deploy never sets the tag.
func init() {
	GOOS = "test"
	ReadTTY = func(string) (string, error) {
		reply, given := os.LookupEnv("CG_TEST_CONFIRM")
		if !given {
			return "", errors.New("CG_TEST_CONFIRM is not set")
		}
		return reply, nil
	}
}
