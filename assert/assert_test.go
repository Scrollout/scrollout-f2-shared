package assert_test

import (
	"strings"
	"testing"

	"github.com/Scrollout/scrollout-f2-shared/assert"
)

func TestWebAddress(t *testing.T) {
	t.Parallel()
	for address, valid := range map[string]bool{
		"https://b.example": true, "http://b.example:8081": true, "https://b.example/realms/f2": true, "http://[2001:db8::1]:80/": true,
		"": false, "b.example": false, "b.example:80": false, "//b.example": false, "/path": false, "https://": false, "https://:80": false,
		"ftp://b.example": false, "https://b.example:0": false, "https://b.example:65536": false, "https://b.example:x": false,
		"https://user@b.example": false, "https://b.example?a=1": false, "https://b.example?": false, "https://b.example#a": false,
		" https://b.example": false, "https://b.example\n": false, //nolint:gocritic // mapKey: the space is the fault that the test needs.
	} {
		err := assert.WebAddress("address", address)
		if (err == nil) != valid {
			t.Errorf("%q: %v", address, err)
		}
		if err != nil && strings.Contains(err.Error(), "b.example") {
			t.Errorf("%q has the value", err)
		}
	}
}
