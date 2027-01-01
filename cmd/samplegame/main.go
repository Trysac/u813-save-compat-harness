// Command samplegame is a synthetic sample game used by the tests: it prints progress JSON for a save.
package main

import (
	"os"

	"github.com/Trysac/u813-save-compat-harness/internal/samplegame"
)

func main() {
	os.Exit(samplegame.Main(os.Args[1:], os.Stdout))
}
