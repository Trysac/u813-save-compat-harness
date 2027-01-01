// Command savecompat adds saves to a collection, runs them against a new build and mutates them.
package main

import (
	"os"
	"time"

	savecompatharness "github.com/Trysac/u813-save-compat-harness"
)

func main() {
	os.Exit(savecompatharness.Main(os.Args[1:], os.Stdout, os.Stderr, time.Now))
}
