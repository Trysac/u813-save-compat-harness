package savecompatharness_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	savecompatharness "github.com/Trysac/u813-save-compat-harness"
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

func TestExamplesAreComplete(t *testing.T) {
	for _, name := range []string{
		"README.md",
		"v1.summary.json", "v2.summary.json", "v3.summary.json",
		"cpp/CMakeLists.txt", "cpp/adapter.cpp", "cpp/make_save.cpp", "cpp/game_save.hpp",
		"unity/SaveCompat/GameSave.cs", "unity/SaveCompat/SaveCompatAdapter.cs",
		"unity/SaveCompat/Editor/SaveCompatExampleBuild.cs",
	} {
		info, err := os.Stat(filepath.Join("examples", filepath.FromSlash(name)))
		if err != nil {
			t.Errorf("example file: %v", err)
		} else if info.Size() == 0 {
			t.Errorf("example file %s is empty", name)
		}
	}
	raw, err := os.ReadFile(filepath.Join("examples", "limits.json"))
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err := savecompatharness.ParseConfig(raw); err != nil {
		t.Fatalf("examples/limits.json: %v", err)
	}
}
