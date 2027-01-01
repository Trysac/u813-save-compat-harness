package savecompatharness_test

import (
	"os"
	"strings"
	"testing"
)

// The examples/ adapters are maintained outside this test; the library must not depend on u726.
func TestNoU726Dependency(t *testing.T) {
	raw, err := os.ReadFile("go.mod")
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(raw), "u726") {
		t.Fatal("go.mod must not depend on u726; examples/ only holds adapters")
	}
}
