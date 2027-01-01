package samplegame_test

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Trysac/u813-save-compat-harness/internal/samplegame"
)

func TestGenerateParseRoundTrip(t *testing.T) {
	data := samplegame.Generate(2, 7, 300, []string{"a", "b"})
	s, err := samplegame.Parse(data)
	if err != nil {
		t.Fatal(err)
	}
	if s.Format != 2 || s.Level != 7 || s.Coins != 300 || len(s.Unlocks) != 2 {
		t.Fatalf("unexpected save %+v", s)
	}
	empty, err := samplegame.Parse(samplegame.Generate(1, 1, 1, nil))
	if err != nil || len(empty.Unlocks) != 0 {
		t.Fatalf("empty unlocks: %+v %v", empty, err)
	}
}

func TestParseRejects(t *testing.T) {
	for _, text := range []string{"", "nonsense", "format=x\nlevel=1\ncoins=1\nunlocks=", "format=1\nlevel=1", "other=1\nlevel=1\ncoins=1\nunlocks="} {
		if _, err := samplegame.Parse([]byte(text)); err == nil {
			t.Fatalf("Parse(%q) must fail", text)
		}
	}
}

func TestMain_(t *testing.T) {
	var out bytes.Buffer
	if code := samplegame.Main([]string{"bad"}, &out); code != 64 {
		t.Fatalf("bad args code = %d", code)
	}
	if code := samplegame.Main([]string{"--build", "2.0.0", filepath.Join(t.TempDir(), "none")}, &out); code != samplegame.ExitControlled {
		t.Fatalf("missing file code = %d", code)
	}
	path := filepath.Join(t.TempDir(), "s.sav")
	if err := os.WriteFile(path, samplegame.Generate(1, 3, 10, []string{"a"}), 0o600); err != nil {
		t.Fatal(err)
	}
	if code := samplegame.Main([]string{"--build", "2.0.0", path}, &out); code != 0 {
		t.Fatalf("code = %d", code)
	}
	if !strings.Contains(out.String(), `"coins":100`) {
		t.Fatalf("output %q", out.String())
	}
	if code := samplegame.Main([]string{"--build", "1.0.0", path}, &out); code != 0 {
		t.Fatalf("1.0.0 code = %d", code)
	}
}
