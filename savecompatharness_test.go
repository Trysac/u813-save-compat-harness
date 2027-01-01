package savecompatharness_test

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"testing"
	"time"
	"unicode/utf8"

	sc "github.com/Trysac/u813-save-compat-harness"
)

var gameBin string

var cliBin string

func TestMain(m *testing.M) {
	dir, err := os.MkdirTemp("", "sch-bin-")
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	suffix := ""
	if runtime.GOOS == "windows" {
		suffix = ".exe"
	}
	gameName := "samplegame" + suffix
	cliName := "savecompat" + suffix
	gameBin = filepath.Join(dir, gameName)
	cliBin = filepath.Join(dir, cliName)
	builds := [][2]string{{gameBin, "./cmd/samplegame"}, {cliBin, "./cmd/savecompat"}}
	for _, b := range builds {
		out, err := exec.Command("go", "build", "-o", b[0], b[1]).CombinedOutput()
		if err != nil {
			fmt.Fprintf(os.Stderr, "build failed: %v\n%s\n", err, out)
			os.RemoveAll(dir)
			os.Exit(1)
		}
	}
	code := m.Run()
	os.RemoveAll(dir)
	os.Exit(code)
}

func fixedNow() time.Time {
	return time.Date(2025, 1, 2, 3, 4, 5, 0, time.UTC)
}

func sha(b []byte) string {
	sum := sha256.Sum256(b)
	return hex.EncodeToString(sum[:])
}

type fakeRunner func(path string) (sc.Outcome, error)

func (f fakeRunner) Open(_ context.Context, path string) (sc.Outcome, error) {
	return f(path)
}

func okRunner(progress map[string]any) fakeRunner {
	return func(string) (sc.Outcome, error) {
		return sc.Outcome{Kind: sc.KindOK, Progress: progress}, nil
	}
}

func mustConfig(t *testing.T, text string) (sc.Config, string) {
	t.Helper()
	cfg, digest, err := sc.ParseConfig([]byte(text))
	if err != nil {
		t.Fatalf("ParseConfig: %v", err)
	}
	return cfg, digest
}

func addSave(t *testing.T, root, version string, format int, data []byte, summary map[string]any) sc.Entry {
	t.Helper()
	src := filepath.Join(t.TempDir(), "in.sav")
	if err := os.WriteFile(src, data, 0o600); err != nil {
		t.Fatal(err)
	}
	entry, err := sc.Add(root, sc.AddOptions{SavePath: src, Version: version, Format: format, Summary: summary, Apply: true})
	if err != nil {
		t.Fatalf("Add: %v", err)
	}
	return entry
}

func findRule(rep sc.Report, rule string) *sc.Finding {
	for i := range rep.Findings {
		if rep.Findings[i].Rule == rule {
			return &rep.Findings[i]
		}
	}
	return nil
}

func wantCode(t *testing.T, err error, code string) {
	t.Helper()
	var e *sc.Error
	if !errors.As(err, &e) || e.Code != code {
		t.Fatalf("error = %v, want code %s", err, code)
	}
	if len(e.Message) > 200 {
		t.Fatalf("message longer than 200 characters: %d", len(e.Message))
	}
}

func loadSchema(t *testing.T) map[string]any {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join("docs", "schemas", "c5-tool-report.v1.schema.json"))
	if err != nil {
		t.Fatal(err)
	}
	var schema map[string]any
	if err := json.Unmarshal(raw, &schema); err != nil {
		t.Fatal(err)
	}
	return schema
}

func reportDoc(t *testing.T, rep sc.Report) any {
	t.Helper()
	raw, err := json.Marshal(rep)
	if err != nil {
		t.Fatal(err)
	}
	var doc any
	if err := json.Unmarshal(raw, &doc); err != nil {
		t.Fatal(err)
	}
	return doc
}

func assertSchema(t *testing.T, rep sc.Report) {
	t.Helper()
	if err := validate(loadSchema(t), reportDoc(t, rep), "$"); err != nil {
		t.Fatalf("report does not match the schema: %v", err)
	}
}

func typeMatches(t any, v any) bool {
	var names []string
	switch tt := t.(type) {
	case string:
		names = []string{tt}
	case []any:
		for _, n := range tt {
			names = append(names, n.(string))
		}
	}
	for _, n := range names {
		var ok bool
		switch n {
		case "string":
			_, ok = v.(string)
		case "number":
			_, ok = v.(float64)
		case "boolean":
			_, ok = v.(bool)
		case "null":
			ok = v == nil
		case "object":
			_, ok = v.(map[string]any)
		case "array":
			_, ok = v.([]any)
		}
		if ok {
			return true
		}
	}
	return false
}

func validate(s map[string]any, v any, path string) error {
	if t, ok := s["type"]; ok && !typeMatches(t, v) {
		return fmt.Errorf("%s: wrong type", path)
	}
	if e, ok := s["enum"].([]any); ok {
		found := false
		for _, x := range e {
			if x == v {
				found = true
			}
		}
		if !found {
			return fmt.Errorf("%s: not in enum", path)
		}
	}
	switch x := v.(type) {
	case string:
		n := float64(utf8.RuneCountInString(x))
		if m, ok := s["minLength"].(float64); ok && n < m {
			return fmt.Errorf("%s: too short", path)
		}
		if m, ok := s["maxLength"].(float64); ok && n > m {
			return fmt.Errorf("%s: too long", path)
		}
		if p, ok := s["pattern"].(string); ok && !regexp.MustCompile(p).MatchString(x) {
			return fmt.Errorf("%s: pattern mismatch", path)
		}
		if s["format"] == "date-time" {
			if _, err := time.Parse(time.RFC3339, x); err != nil {
				return fmt.Errorf("%s: bad date-time", path)
			}
		}
	case []any:
		if items, ok := s["items"].(map[string]any); ok {
			for i, el := range x {
				if err := validate(items, el, fmt.Sprintf("%s[%d]", path, i)); err != nil {
					return err
				}
			}
		}
	case map[string]any:
		props, _ := s["properties"].(map[string]any)
		if req, ok := s["required"].([]any); ok {
			for _, r := range req {
				if _, has := x[r.(string)]; !has {
					return fmt.Errorf("%s: missing %v", path, r)
				}
			}
		}
		if s["additionalProperties"] == false {
			for k := range x {
				if _, known := props[k]; !known {
					return fmt.Errorf("%s: unexpected key %s", path, k)
				}
			}
		}
		for k, ps := range props {
			if val, has := x[k]; has {
				if err := validate(ps.(map[string]any), val, path+"."+k); err != nil {
					return err
				}
			}
		}
	}
	return nil
}

func TestSchemaFile(t *testing.T) {
	schema := loadSchema(t)
	if schema["title"] != "tool-report.v1" {
		t.Fatalf("title = %v", schema["title"])
	}
	if schema["$id"] != "https://portafolio.local/contratos/juegos/tool-report.v1.schema.json" {
		t.Fatalf("id = %v", schema["$id"])
	}
	if req, _ := schema["required"].([]any); len(req) != 8 {
		t.Fatalf("required = %v", schema["required"])
	}
}

func TestValidatorRejects(t *testing.T) {
	schema := loadSchema(t)
	root := t.TempDir()
	cfg, digest := mustConfig(t, `{"current_format":1,"fields":{"x":{"rule":"equal"}}}`)
	rep, err := sc.Run(context.Background(), root, cfg, digest, okRunner(nil), fixedNow)
	if err != nil {
		t.Fatal(err)
	}
	mutations := map[string]func(m map[string]any){
		"extra key":       func(m map[string]any) { m["extra"] = 1 },
		"bad sha":         func(m map[string]any) { m["config_sha256"] = "abc" },
		"newline summary": func(m map[string]any) { m["summary"] = "a\nb" },
		"bad verdict":     func(m map[string]any) { m["verdict"] = "ok" },
		"null inputs":     func(m map[string]any) { m["inputs"] = nil },
		"bad date":        func(m map[string]any) { m["date"] = "yesterday" },
		"missing tool":    func(m map[string]any) { delete(m, "tool") },
	}
	for name, mutate := range mutations {
		doc := reportDoc(t, rep).(map[string]any)
		mutate(doc)
		if err := validate(schema, doc, "$"); err == nil {
			t.Fatalf("%s must be rejected", name)
		}
	}
}

func TestAddStoresCopyShaAndSummary(t *testing.T) {
	root := t.TempDir()
	data := []byte("save-bytes-1")
	src := filepath.Join(t.TempDir(), "in.sav")
	if err := os.WriteFile(src, data, 0o600); err != nil {
		t.Fatal(err)
	}
	summary := map[string]any{"level": float64(3), "coins": float64(10)}
	opts := sc.AddOptions{SavePath: src, Version: "1.2.0", Format: 1, Summary: summary}
	dry, err := sc.Add(root, opts)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(root, "collection.json")); err == nil {
		t.Fatal("a dry run must not modify the collection")
	}
	opts.Apply = true
	entry, err := sc.Add(root, opts)
	if err != nil {
		t.Fatal(err)
	}
	if entry.ID != dry.ID || entry.SHA256 != sha(data) || entry.Version != "1.2.0" {
		t.Fatalf("entry = %+v", entry)
	}
	copied, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(entry.File)))
	if err != nil || string(copied) != string(data) {
		t.Fatalf("stored copy differs: %v", err)
	}
	coll, err := sc.LoadCollection(root)
	if err != nil || len(coll.Entries) != 1 {
		t.Fatalf("collection = %+v, %v", coll, err)
	}
	if coll.Entries[0].Summary["coins"] != float64(10) || coll.Entries[0].SHA256 != sha(data) {
		t.Fatalf("manifest entry = %+v", coll.Entries[0])
	}
	if _, err := sc.Add(root, opts); err != nil {
		t.Fatal(err)
	}
	coll, _ = sc.LoadCollection(root)
	if len(coll.Entries) != 1 {
		t.Fatalf("adding the same save twice must be idempotent, got %d", len(coll.Entries))
	}
	orig, _ := os.ReadFile(src)
	if sha(orig) != sha(data) {
		t.Fatal("the original save changed")
	}
}

func TestAddErrors(t *testing.T) {
	root := t.TempDir()
	dir := t.TempDir()
	good := filepath.Join(dir, "good.sav")
	empty := filepath.Join(dir, "empty.sav")
	locked := filepath.Join(dir, "locked.sav")
	lockFile := locked + ".lock"
	for path, content := range map[string]string{good: "x", empty: "", locked: "y", lockFile: ""} {
		if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	sum := map[string]any{"a": float64(1)}
	_, err := sc.Add(root, sc.AddOptions{SavePath: good, Version: "1.2", Format: 1, Summary: sum})
	wantCode(t, err, sc.CodeUsage)
	long := strings.Repeat("v", 300)
	_, err = sc.Add(root, sc.AddOptions{SavePath: good, Version: long, Format: 1, Summary: sum})
	wantCode(t, err, sc.CodeUsage)
	_, err = sc.Add(root, sc.AddOptions{SavePath: good, Version: "1.2.0", Format: 0, Summary: sum})
	wantCode(t, err, sc.CodeUsage)
	_, err = sc.Add(root, sc.AddOptions{SavePath: good, Version: "1.2.0", Format: 1})
	wantCode(t, err, sc.CodeUsage)
	_, err = sc.Add(root, sc.AddOptions{SavePath: filepath.Join(dir, "none.sav"), Version: "1.2.0", Format: 1, Summary: sum})
	wantCode(t, err, "missing")
	if _, err = sc.Add(root, sc.AddOptions{SavePath: good, Version: "1.2.0", Format: 1, Summary: sum, Apply: true}); err != nil {
		t.Fatal(err)
	}
	_, err = sc.Add(root, sc.AddOptions{SavePath: good, Version: "1.2.0", Format: 2, Summary: sum, Apply: true})
	wantCode(t, err, sc.CodeUsage)
	other := map[string]any{"a": float64(2)}
	_, err = sc.Add(root, sc.AddOptions{SavePath: good, Version: "1.2.0", Format: 1, Summary: other, Apply: true})
	wantCode(t, err, sc.CodeUsage)
	_, err = sc.Add(root, sc.AddOptions{SavePath: empty, Version: "1.2.0", Format: 1, Summary: sum})
	wantCode(t, err, "damaged")
	_, err = sc.Add(root, sc.AddOptions{SavePath: locked, Version: "1.2.0", Format: 1, Summary: sum})
	wantCode(t, err, "locked")
}

func TestAddIOError(t *testing.T) {
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "saves"), []byte("file"), 0o600); err != nil {
		t.Fatal(err)
	}
	src := filepath.Join(t.TempDir(), "in.sav")
	if err := os.WriteFile(src, []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	_, err := sc.Add(root, sc.AddOptions{SavePath: src, Version: "1.0.0", Format: 1, Summary: map[string]any{"a": float64(1)}, Apply: true})
	wantCode(t, err, sc.CodeIO)
}

func TestLoadCollectionCorrupt(t *testing.T) {
	bad := []string{
		`{not json`,
		`{"entries":[],"other":1}`,
		`{"entries":[]}{"entries":[]}`,
		`{"entries":[{"id":"x"}]}`,
	}
	for _, text := range bad {
		root := t.TempDir()
		if err := os.WriteFile(filepath.Join(root, "collection.json"), []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
		_, err := sc.LoadCollection(root)
		wantCode(t, err, "damaged")
	}
	root := t.TempDir()
	digest := strings.Repeat("a", 64)
	inconsistent := `{"entries":[{"id":"1.0.0-aaaaaaaaaaaa","version":"1.0.0","format":1,"file":"../x","sha256":"` + digest + `","summary":{"a":1}}]}`
	if err := os.WriteFile(filepath.Join(root, "collection.json"), []byte(inconsistent), 0o600); err != nil {
		t.Fatal(err)
	}
	_, err := sc.LoadCollection(root)
	wantCode(t, err, "damaged")
}

const validCfg = `{"current_format":2,"fields":{"level":{"rule":"no-decrease"},"coins":{"rule":"equal"}},"conversions":{"1":{"coins":{"multiply":10}}}}`

func TestParseConfigValid(t *testing.T) {
	cfg, digest := mustConfig(t, validCfg)
	if digest != sha([]byte(validCfg)) {
		t.Fatalf("digest = %s", digest)
	}
	if cfg.Timeout() != 5*time.Second || cfg.FuturePrefix != sc.DefaultFuturePrefix {
		t.Fatalf("defaults not applied: %+v", cfg)
	}
}

func TestParseConfigInvalid(t *testing.T) {
	bad := []string{
		`{"bogus":1}`,
		`{"current_format":0,"fields":{"a":{"rule":"equal"}}}`,
		`{"current_format":1,"fields":{}}`,
		`{"current_format":1,"fields":{"a":{"rule":"weird"}}}`,
		`{"current_format":1,"fields":{"a":{"rule":"equal"}},"conversions":{"x":{}}}`,
		`{"current_format":1,"fields":{"a":{"rule":"equal"}},"conversions":{"1":{"zzz":{}}}}`,
		`{"current_format":1,"fields":{"a":{"rule":"equal"}},"timeout_ms":-1}`,
		`{"current_format":1,"fields":{"a":{"rule":"equal"}},"timeout_ms":700000}`,
		`{"current_format":1,"fields":{"a":{"rule":"equal"}}} trailing`,
		"not json",
	}
	for _, text := range bad {
		_, _, err := sc.ParseConfig([]byte(text))
		wantCode(t, err, "config")
	}
	_, _, err := sc.ParseConfig([]byte(strings.Repeat("[", 40)))
	wantCode(t, err, "config")
	size := sc.MaxConfigBytes + 1
	_, _, err = sc.ParseConfig([]byte(strings.Repeat(" ", size)))
	wantCode(t, err, "limit")
}

func TestParseSummary(t *testing.T) {
	m, err := sc.ParseSummary([]byte(`{"level":3}`))
	if err != nil || m["level"] != float64(3) {
		t.Fatalf("summary = %v, %v", m, err)
	}
	for _, text := range []string{`[]`, `null`, `{}`, `nope`, strings.Repeat("[", 40)} {
		_, err := sc.ParseSummary([]byte(text))
		wantCode(t, err, "usage")
	}
	size := sc.MaxConfigBytes + 1
	_, err = sc.ParseSummary([]byte(strings.Repeat(" ", size)))
	wantCode(t, err, "limit")
}

func TestExitCodes(t *testing.T) {
	cases := map[string]int{"pass": 0, "advisory": 0, "fail": 1, "not_measured": 3, "other": 2}
	for verdict, want := range cases {
		if got := sc.ExitCode(verdict); got != want {
			t.Fatalf("ExitCode(%s) = %d, want %d", verdict, got, want)
		}
	}
	if sc.CombineExit() != 3 || sc.CombineExit(0, 0) != 0 || sc.CombineExit(0, 1) != 1 {
		t.Fatal("basic combinations are wrong")
	}
	if sc.CombineExit(1, 3) != 3 || sc.CombineExit(1, 2, 3) != 2 {
		t.Fatal("2 must win over 3, and 3 over 1")
	}
}

func TestErrorType(t *testing.T) {
	e := &sc.Error{Code: "x", Message: "m"}
	if e.Error() != "x: m" {
		t.Fatalf("Error() = %q", e.Error())
	}
	if sc.CodeOf(nil) != "" || sc.CodeOf(errors.New("plain")) != "" || sc.CodeOf(e) != "x" {
		t.Fatal("CodeOf is wrong")
	}
}
