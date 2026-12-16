package identifier

import (
	"regexp"
	"testing"
)

func TestShortBusinessCodes(t *testing.T) {
	for _, prefix := range []string{"PDT", "BSK"} {
		pattern := regexp.MustCompile("^" + prefix + "-[A-Z0-9]{6}$")
		for i := 0; i < 100; i++ {
			value, err := NewBusiness(prefix)
			if err != nil || !pattern.MatchString(value) {
				t.Fatalf("NewBusiness(%q) = %q, %v", prefix, value, err)
			}
		}
	}
}
