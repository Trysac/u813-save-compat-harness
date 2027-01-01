package savecompatharness_test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	sc "github.com/Trysac/u813-save-compat-harness"
	"github.com/Trysac/u813-save-compat-harness/internal/samplegame"
)

func runWith(t *testing.T, cfgText string, r sc.Runner, root string) sc.Report {
	t.Helper()
	cfg, digest := mustConfig(t, cfgText)
	rep, err := sc.Run(context.Background(), root, cfg, digest, r, fixedNow)
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	assertSchema(t, rep)
	if strings.Contains(rep.Summary, "\n") {
		t.Fatal("summary must be one line")
	}
	return rep
}

type fieldCase struct {
	name, cfg string

	exp, act any

	want string
}

func TestFieldRules(t *testing.T) {
	eq := `{"current_format":1,"fields":{"x":{"rule":"equal"}}}`
	nd := `{"current_format":1,"fields":{"x":{"rule":"no-decrease"}}}`
	cv := `{"current_format":2,"fields":{"x":{"rule":"equal"}},"conversions":{"1":{"x":{"multiply":10}}}}`
	cvAdd := `{"current_format":2,"fields":{"x":{"rule":"equal"}},"conversions":{"1":{"x":{"add":1}}}}`
	cvMap := `{"current_format":2,"fields":{"x":{"rule":"equal"}},"conversions":{"1":{"x":{"map":{"old":"new"}}}}}`
	cases := []fieldCase{
		{"equal passes", eq, float64(5), float64(5), ""},
		{"equal fails", eq, float64(5), float64(6), "field-changed"},
		{"equal list passes", eq, []any{"a"}, []any{"a"}, ""},
		{"no-decrease grows", nd, float64(5), float64(6), ""},
		{"no-decrease same", nd, float64(5), float64(5), ""},
		{"no-decrease drops", nd, float64(5), float64(4), "field-decreased"},
		{"no-decrease list superset", nd, []any{"a"}, []any{"a", "b"}, ""},
		{"no-decrease list loses", nd, []any{"a", "b"}, []any{"a"}, "field-decreased"},
		{"no-decrease list type", nd, []any{"a"}, "a", "field-decreased"},
		{"no-decrease type change", nd, float64(5), "5", "field-decreased"},
		{"no-decrease string same", nd, "a", "a", ""},
		{"convert mapped number passes", `{"current_format":2,"fields":{"x":{"rule":"equal"}},"conversions":{"1":{"x":{"map":{"5":6}}}}}`, float64(5), float64(6), ""},
		{"convert multiply passes", cv, float64(5), float64(50), ""},
		{"convert multiply fails", cv, float64(5), float64(5), "convert-mismatch"},
		{"convert add passes", cvAdd, float64(5), float64(6), ""},
		{"convert map passes", cvMap, "old", "new", ""},
		{"convert map fails", cvMap, "old", "old", "convert-mismatch"},
		{"convert number missing from the map", cvMap, float64(5), float64(5), "convert-mismatch"},
		{"convert of a string fails", cvAdd, "s", "s", "convert-mismatch"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			root := t.TempDir()
			data := []byte(fmt.Sprintf("save-%s", c.name))
			addSave(t, root, "1.0.0", 1, data, map[string]any{"x": c.exp})
			rep := runWith(t, c.cfg, okRunner(map[string]any{"x": c.act}), root)
			if c.want == "" {
				if rep.Verdict != "pass" || len(rep.Findings) != 0 {
					t.Fatalf("want pass, got %s %+v", rep.Verdict, rep.Findings)
				}
				return
			}
			f := findRule(rep, c.want)
			if f == nil || f.Severity != "error" || f.Subject != "x" || rep.Verdict != "fail" {
				t.Fatalf("want rule %s, got %s %+v", c.want, rep.Verdict, rep.Findings)
			}
		})
	}
}

func TestFieldLostAndNoLimit(t *testing.T) {
	root := t.TempDir()
	summary := map[string]any{"level": float64(3), "coins": float64(10), "mystery": float64(1)}
	addSave(t, root, "1.2.0", 1, []byte("save-lost"), summary)
	cfg := `{"current_format":1,"fields":{"level":{"rule":"no-decrease"},"coins":{"rule":"equal"}}}`
	rep := runWith(t, cfg, okRunner(map[string]any{"level": float64(3)}), root)
	lost := findRule(rep, "field-lost")
	if lost == nil || lost.Subject != "coins" || lost.Value != nil || rep.Verdict != "fail" {
		t.Fatalf("field-lost: %+v verdict %s", rep.Findings, rep.Verdict)
	}
	if lost.Limit != float64(10) {
		t.Fatalf("the limit must be the expected value, got %v", lost.Limit)
	}
	noLimit := findRule(rep, "no-limit")
	if noLimit == nil || noLimit.Subject != "mystery" || noLimit.Severity != "error" {
		t.Fatalf("no-limit: %+v", rep.Findings)
	}
}

func TestConversionMissing(t *testing.T) {
	root := t.TempDir()
	addSave(t, root, "1.0.0", 1, []byte("old-format"), map[string]any{"x": float64(1)})
	calls := 0
	counting := fakeRunner(func(string) (sc.Outcome, error) {
		calls++
		return sc.Outcome{Kind: sc.KindOK, Progress: map[string]any{"x": float64(1)}}, nil
	})
	missing := `{"current_format":2,"fields":{"x":{"rule":"equal"}}}`
	rep := runWith(t, missing, counting, root)
	f := findRule(rep, "conversion-missing")
	if f == nil || rep.Verdict != "fail" || calls != 0 {
		t.Fatalf("conversion-missing: %+v verdict %s calls %d", rep.Findings, rep.Verdict, calls)
	}
	declared := `{"current_format":2,"fields":{"x":{"rule":"equal"}},"conversions":{"1":{}}}`
	rep = runWith(t, declared, counting, root)
	if rep.Verdict != "pass" || calls != 1 {
		t.Fatalf("declared conversion: %s calls %d", rep.Verdict, calls)
	}
}

func TestLoaderRewriteAndEmptyOverwrite(t *testing.T) {
	cfg := `{"current_format":1,"fields":{"x":{"rule":"equal"}}}`
	progress := map[string]any{"x": float64(1)}
	summary := map[string]any{"x": float64(1)}

	root := t.TempDir()
	e := addSave(t, root, "1.0.0", 1, []byte("original-bytes"), summary)
	rewrite := fakeRunner(func(path string) (sc.Outcome, error) {
		if err := os.WriteFile(path, []byte("other"), 0o600); err != nil {
			return sc.Outcome{}, err
		}
		return sc.Outcome{Kind: sc.KindOK, Progress: progress}, nil
	})
	rep := runWith(t, cfg, rewrite, root)
	f := findRule(rep, "loader-rewrote")
	if f == nil || f.Severity != "warning" || f.Limit != e.SHA256 || f.Value != sha([]byte("other")) {
		t.Fatalf("loader-rewrote: %+v", rep.Findings)
	}
	if rep.Verdict != "advisory" || findRule(rep, "empty-overwrite") != nil {
		t.Fatalf("verdict %s %+v", rep.Verdict, rep.Findings)
	}
	stored, _ := os.ReadFile(filepath.Join(root, filepath.FromSlash(e.File)))
	if sha(stored) != e.SHA256 {
		t.Fatal("the stored original changed")
	}

	truncate := fakeRunner(func(path string) (sc.Outcome, error) {
		if err := os.WriteFile(path, nil, 0o600); err != nil {
			return sc.Outcome{}, err
		}
		return sc.Outcome{Kind: sc.KindOK, Progress: progress}, nil
	})
	rep = runWith(t, cfg, truncate, root)
	if findRule(rep, "empty-overwrite") == nil || findRule(rep, "loader-rewrote") == nil || rep.Verdict != "fail" {
		t.Fatalf("empty-overwrite: %+v", rep.Findings)
	}

	remove := fakeRunner(func(path string) (sc.Outcome, error) {
		if err := os.Remove(path); err != nil {
			return sc.Outcome{}, err
		}
		return sc.Outcome{Kind: sc.KindOK, Progress: progress}, nil
	})
	rep = runWith(t, cfg, remove, root)
	if findRule(rep, "missing") == nil || rep.Verdict != "fail" {
		t.Fatalf("removed save: %+v", rep.Findings)
	}
}

func TestGameOutcomes(t *testing.T) {
	cfg := `{"current_format":1,"fields":{"x":{"rule":"equal"}}}`
	root := t.TempDir()
	addSave(t, root, "1.0.0", 1, []byte("outcomes"), map[string]any{"x": float64(1)})
	wants := map[sc.Kind]string{sc.KindCrash: "game-crash", sc.KindTimeout: "game-timeout", sc.KindControlled: "game-refused"}
	for kind, rule := range wants {
		runner := fakeRunner(func(string) (sc.Outcome, error) {
			return sc.Outcome{Kind: kind}, nil
		})
		rep := runWith(t, cfg, runner, root)
		if findRule(rep, rule) == nil || rep.Verdict != "fail" {
			t.Fatalf("%s: %+v", rule, rep.Findings)
		}
	}
}

func TestStoredProblems(t *testing.T) {
	cfg := `{"current_format":1,"fields":{"x":{"rule":"equal"}}}`
	summary := map[string]any{"x": float64(1)}
	progress := okRunner(map[string]any{"x": float64(1)})
	for _, code := range []string{"missing", "damaged", "locked"} {
		root := t.TempDir()
		e := addSave(t, root, "1.0.0", 1, []byte("stored-"+code), summary)
		name := e.ID + ".sav"
		stored := filepath.Join(root, "saves", name)
		switch code {
		case "missing":
			os.Remove(stored)
		case "damaged":
			os.WriteFile(stored, []byte("tampered"), 0o600)
		case "locked":
			lock := stored + ".lock"
			os.WriteFile(lock, nil, 0o600)
		}
		rep := runWith(t, cfg, progress, root)
		f := findRule(rep, code)
		if f == nil || f.Severity != "error" || rep.Verdict != "fail" || f.Value != nil {
			t.Fatalf("%s: %+v verdict %s", code, rep.Findings, rep.Verdict)
		}
	}
}

func TestEmptyCollectionIsNotMeasured(t *testing.T) {
	cfg := `{"current_format":1,"fields":{"x":{"rule":"equal"}}}`
	rep := runWith(t, cfg, okRunner(nil), t.TempDir())
	if rep.Verdict != "not_measured" || sc.ExitCode(rep.Verdict) != 3 || rep.Inputs == nil || len(rep.Inputs) != 0 {
		t.Fatalf("empty collection: %+v", rep)
	}
	lines := strings.Split(rep.Text(), "\n")
	if lines[1] != "verdict: not_measured" {
		t.Fatalf("text = %q", rep.Text())
	}
	doc, err := rep.JSON()
	if err != nil || !strings.Contains(string(doc), `"verdict": "not_measured"`) {
		t.Fatalf("json = %s %v", doc, err)
	}
}

func TestRunErrors(t *testing.T) {
	cfgText := `{"current_format":1,"fields":{"x":{"rule":"equal"}}}`
	cfg, digest := mustConfig(t, cfgText)
	root := t.TempDir()
	addSave(t, root, "1.0.0", 1, []byte("errors"), map[string]any{"x": float64(1)})
	boom := errors.New("boom")
	failing := fakeRunner(func(string) (sc.Outcome, error) {
		return sc.Outcome{}, boom
	})
	if _, err := sc.Run(context.Background(), root, cfg, digest, failing, fixedNow); !errors.Is(err, boom) {
		t.Fatalf("runner error must propagate, got %v", err)
	}
	if _, err := sc.MutateRun(context.Background(), root, cfg, digest, failing, fixedNow, false); !errors.Is(err, boom) {
		t.Fatalf("runner error must propagate from mutate, got %v", err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := sc.Run(ctx, root, cfg, digest, okRunner(nil), fixedNow); !errors.Is(err, context.Canceled) {
		t.Fatalf("cancel must propagate, got %v", err)
	}
	if _, err := sc.MutateRun(ctx, root, cfg, digest, okRunner(nil), fixedNow, false); !errors.Is(err, context.Canceled) {
		t.Fatalf("cancel must propagate from mutate, got %v", err)
	}
	badRoot := t.TempDir()
	if err := os.WriteFile(filepath.Join(badRoot, "collection.json"), []byte("{"), 0o600); err != nil {
		t.Fatal(err)
	}
	_, err := sc.Run(context.Background(), badRoot, cfg, digest, okRunner(nil), fixedNow)
	wantCode(t, err, "damaged")
	_, err = sc.MutateRun(context.Background(), badRoot, cfg, digest, okRunner(nil), fixedNow, false)
	wantCode(t, err, "damaged")
}

func TestMutants(t *testing.T) {
	data := []byte("0123456789abcdef0123456789abcdef0123")
	ms := sc.Mutants(data, "FUT\n")
	if len(ms) != 4 {
		t.Fatalf("got %d mutants", len(ms))
	}
	names := []string{"truncated", "damaged", "empty", "future-version"}
	for i, m := range ms {
		if m.Name != names[i] {
			t.Fatalf("mutant %d is %s", i, m.Name)
		}
	}
	if len(ms[0].Data) != len(data)/2 || string(ms[0].Data) != string(data[:len(data)/2]) {
		t.Fatal("truncated mutant is wrong")
	}
	if len(ms[1].Data) != len(data) || string(ms[1].Data) == string(data) {
		t.Fatal("damaged mutant must differ and keep the length")
	}
	if len(ms[2].Data) != 0 || !strings.HasPrefix(string(ms[3].Data), "FUT\n") {
		t.Fatal("empty or future-version mutant is wrong")
	}
}

// seqRunner loads the unchanged save, which is opened before each group of four mutants, and answers the mutants in order.
func seqRunner(outs []sc.Outcome) fakeRunner {
	i, opened := 0, 0
	return func(string) (sc.Outcome, error) {
		opened++
		if opened%5 == 1 {
			return sc.Outcome{Kind: sc.KindOK, Progress: map[string]any{"x": float64(1)}}, nil
		}
		idx := i % len(outs)
		i++
		return outs[idx], nil
	}
}

func TestMutateRunClassification(t *testing.T) {
	cfgText := `{"current_format":1,"fields":{"x":{"rule":"equal"}}}`
	cfg, digest := mustConfig(t, cfgText)
	root := t.TempDir()
	e := addSave(t, root, "1.0.0", 1, []byte("mutate-me-please-0123456789"), map[string]any{"x": float64(1)})
	progress := map[string]any{"x": float64(1)}

	controlled := []sc.Outcome{{Kind: sc.KindControlled}}
	rep, err := sc.MutateRun(context.Background(), root, cfg, digest, seqRunner(controlled), fixedNow, false)
	if err != nil || rep.Verdict != "pass" || len(rep.Findings) != 0 {
		t.Fatalf("controlled: %+v %v", rep, err)
	}
	assertSchema(t, rep)
	if _, err := os.Stat(filepath.Join(root, "mutants")); err == nil {
		t.Fatal("mutants must not be written without apply")
	}

	mixed := []sc.Outcome{{Kind: sc.KindCrash}, {Kind: sc.KindTimeout}, {Kind: sc.KindOK, Progress: map[string]any{}}, {Kind: sc.KindOK, Progress: progress}}
	rep, err = sc.MutateRun(context.Background(), root, cfg, digest, seqRunner(mixed), fixedNow, true)
	if err != nil || rep.Verdict != "fail" {
		t.Fatalf("mixed: %+v %v", rep, err)
	}
	assertSchema(t, rep)
	for _, rule := range []string{"mutant-crash", "mutant-timeout", "mutant-empty-progress", "mutant-accepted"} {
		if findRule(rep, rule) == nil {
			t.Fatalf("missing %s in %+v", rule, rep.Findings)
		}
	}
	if f := findRule(rep, "mutant-accepted"); f.Severity != "error" || f.Subject != e.ID+"/future-version" {
		t.Fatalf("accepted finding: %+v", f)
	}
	for _, name := range []string{"truncated", "damaged", "empty", "future-version"} {
		file := name + ".sav"
		if _, err := os.Stat(filepath.Join(root, "mutants", e.ID, file)); err != nil {
			t.Fatalf("mutant file %s not written: %v", name, err)
		}
	}

	recovered := []sc.Outcome{{Kind: sc.KindOK, Progress: progress, Recovered: true}}
	rep, err = sc.MutateRun(context.Background(), root, cfg, digest, seqRunner(recovered), fixedNow, false)
	if err != nil || rep.Verdict != "pass" {
		t.Fatalf("recovered: %+v %v", rep, err)
	}

	onlyAccepted := []sc.Outcome{{Kind: sc.KindOK, Progress: progress}}
	rep, _ = sc.MutateRun(context.Background(), root, cfg, digest, seqRunner(onlyAccepted), fixedNow, false)
	if rep.Verdict != "fail" {
		t.Fatalf("accepted mutants must fail, got %s", rep.Verdict)
	}
}

func TestMutateRunNeedsTheUnchangedSaveToLoad(t *testing.T) {
	cfg, digest := mustConfig(t, `{"current_format":1,"fields":{"x":{"rule":"equal"}}}`)
	root := t.TempDir()
	e := addSave(t, root, "1.0.0", 1, []byte("mutate-me-please-0123456789"), map[string]any{"x": float64(1)})
	for _, out := range []sc.Outcome{
		{Kind: sc.KindControlled}, {Kind: sc.KindCrash}, {Kind: sc.KindTimeout}, {Kind: sc.KindOK},
	} {
		opened := 0
		runner := fakeRunner(func(string) (sc.Outcome, error) {
			opened++
			return out, nil
		})
		rep, err := sc.MutateRun(context.Background(), root, cfg, digest, runner, fixedNow, false)
		f := findRule(rep, "intact-save-not-loaded")
		if err != nil || rep.Verdict != "fail" || f == nil || f.Subject != e.ID || opened != 1 {
			t.Fatalf("%s: opened %d, %+v %v", out.Kind, opened, rep, err)
		}
		assertSchema(t, rep)
	}
}

func TestMutateRunSeesMutantsAndStoredProblems(t *testing.T) {
	cfgText := `{"current_format":1,"fields":{"x":{"rule":"equal"}},"future_prefix":"NEXT\n"}`
	cfg, digest := mustConfig(t, cfgText)
	root := t.TempDir()
	data := []byte("see-the-mutants-0123456789")
	e := addSave(t, root, "1.0.0", 1, data, map[string]any{"x": float64(1)})
	var seen [][]byte
	recorder := fakeRunner(func(path string) (sc.Outcome, error) {
		raw, err := os.ReadFile(path)
		if bytes.Equal(raw, data) {
			return sc.Outcome{Kind: sc.KindOK, Progress: map[string]any{"x": float64(1)}}, err
		}
		seen = append(seen, raw)
		return sc.Outcome{Kind: sc.KindControlled}, err
	})
	if _, err := sc.MutateRun(context.Background(), root, cfg, digest, recorder, fixedNow, false); err != nil {
		t.Fatal(err)
	}
	want := sc.Mutants(data, "NEXT\n")
	if len(seen) != len(want) {
		t.Fatalf("saw %d mutants", len(seen))
	}
	for i := range want {
		if !bytes.Equal(seen[i], want[i].Data) {
			t.Fatalf("mutant %s differs", want[i].Name)
		}
	}
	stored := filepath.Join(root, filepath.FromSlash(e.File))
	if err := os.WriteFile(stored, []byte("tampered"), 0o600); err != nil {
		t.Fatal(err)
	}
	rep, err := sc.MutateRun(context.Background(), root, cfg, digest, recorder, fixedNow, false)
	if err != nil || findRule(rep, "damaged") == nil || rep.Verdict != "fail" {
		t.Fatalf("damaged stored copy: %+v %v", rep, err)
	}
	empty := t.TempDir()
	rep, err = sc.MutateRun(context.Background(), empty, cfg, digest, recorder, fixedNow, false)
	if err != nil || rep.Verdict != "not_measured" {
		t.Fatalf("empty collection: %+v %v", rep, err)
	}
}

func gameRunner(build string, timeout time.Duration) sc.ExecRunner {
	return sc.ExecRunner{Command: []string{gameBin, "--build", build}, Timeout: timeout}
}

func openBuild(t *testing.T, build string, save []byte, timeout time.Duration) sc.Outcome {
	t.Helper()
	path := filepath.Join(t.TempDir(), "save.sav")
	if err := os.WriteFile(path, save, 0o600); err != nil {
		t.Fatal(err)
	}
	out, err := gameRunner(build, timeout).Open(context.Background(), path)
	if err != nil {
		t.Fatalf("Open(%s): %v", build, err)
	}
	return out
}

func TestExecRunner(t *testing.T) {
	v1 := samplegame.Generate(1, 3, 10, []string{"a", "b"})
	v2 := samplegame.Generate(2, 7, 300, []string{"a"})
	short := 300 * time.Millisecond
	out := openBuild(t, "2.0.0", v1, 0)
	if out.Kind != sc.KindOK || out.Progress["coins"] != float64(100) || out.Recovered {
		t.Fatalf("2.0.0: %+v", out)
	}
	if out := openBuild(t, "crash", v1, 0); out.Kind != sc.KindCrash {
		t.Fatalf("crash: %+v", out)
	}
	if out := openBuild(t, "hang", v1, short); out.Kind != sc.KindTimeout {
		t.Fatalf("hang: %+v", out)
	}
	if out := openBuild(t, "flood", v1, 0); out.Kind != sc.KindCrash {
		t.Fatalf("flood: %+v", out)
	}
	if out := openBuild(t, "garbage", v1, 0); out.Kind != sc.KindCrash {
		t.Fatalf("garbage: %+v", out)
	}
	if out := openBuild(t, "engine-lines", v1, 0); out.Kind != sc.KindOK || out.Progress["level"] != float64(4) {
		t.Fatalf("engine-lines: %+v", out)
	}
	if out := openBuild(t, "two-marked", v1, 0); out.Kind != sc.KindCrash {
		t.Fatalf("two-marked: %+v", out)
	}
	if out := openBuild(t, "marked-garbage", v1, 0); out.Kind != sc.KindCrash {
		t.Fatalf("marked-garbage: %+v", out)
	}
	if out := openBuild(t, "softerror", v1, 0); out.Kind != sc.KindControlled {
		t.Fatalf("softerror: %+v", out)
	}
	if out := openBuild(t, "1.0.0", v2, 0); out.Kind != sc.KindControlled {
		t.Fatalf("1.0.0 on a format 2 save: %+v", out)
	}
	if out := openBuild(t, "recover", []byte("garbage"), 0); out.Kind != sc.KindOK || !out.Recovered || len(out.Progress) != 1 {
		t.Fatalf("recover: %+v", out)
	}
	if out := openBuild(t, "empty-progress", v1, 0); out.Kind != sc.KindOK || len(out.Progress) != 0 {
		t.Fatalf("empty-progress: %+v", out)
	}
	missing, err := gameRunner("2.0.0", 0).Open(context.Background(), filepath.Join(t.TempDir(), "none"))
	if err != nil || missing.Kind != sc.KindControlled {
		t.Fatalf("missing save: %+v %v", missing, err)
	}
}

func TestExecRunnerErrors(t *testing.T) {
	_, err := sc.ExecRunner{}.Open(context.Background(), "x")
	wantCode(t, err, "usage")
	none := sc.ExecRunner{Command: []string{filepath.Join(t.TempDir(), "no-such-game")}}
	_, err = none.Open(context.Background(), "x")
	wantCode(t, err, "runner")
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := gameRunner("2.0.0", 0).Open(ctx, "x"); !errors.Is(err, context.Canceled) {
		t.Fatalf("err = %v", err)
	}
}

const sampleCfg = `{"current_format":2,"fields":{"level":{"rule":"no-decrease"},"coins":{"rule":"equal"},"unlocks":{"rule":"no-decrease"}},"conversions":{"1":{"coins":{"multiply":10}}},"timeout_ms":300}`

const sampleNoConv = `{"current_format":2,"fields":{"level":{"rule":"no-decrease"},"coins":{"rule":"equal"},"unlocks":{"rule":"no-decrease"}},"timeout_ms":300}`

func sampleRoot(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	addSave(t, root, "1.0.0", 1, samplegame.Generate(1, 3, 10, []string{"a", "b"}), map[string]any{"level": float64(3), "coins": float64(10), "unlocks": []any{"a", "b"}})
	addSave(t, root, "1.1.0", 1, samplegame.Generate(1, 5, 20, []string{"a", "b", "c"}), map[string]any{"level": float64(5), "coins": float64(20), "unlocks": []any{"a", "b", "c"}})
	addSave(t, root, "2.0.0", 2, samplegame.Generate(2, 7, 300, []string{"a", "b", "c", "d"}), map[string]any{"level": float64(7), "coins": float64(300), "unlocks": []any{"a", "b", "c", "d"}})
	return root
}

func runSample(t *testing.T, root, cfgText, build string) sc.Report {
	t.Helper()
	cfg, _ := mustConfig(t, cfgText)
	return runWith(t, cfgText, gameRunner(build, cfg.Timeout()), root)
}

func TestSampleGameThreeVersionsPass(t *testing.T) {
	root := sampleRoot(t)
	rep := runSample(t, root, sampleCfg, "2.0.0")
	if rep.Verdict != "pass" || len(rep.Findings) != 0 || len(rep.Inputs) != 3 {
		t.Fatalf("sample game: %s %+v", rep.Verdict, rep.Findings)
	}
	if sc.ExitCode(rep.Verdict) != 0 {
		t.Fatal("pass must exit 0")
	}
	coll, err := sc.LoadCollection(root)
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range coll.Entries {
		raw, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(e.File)))
		if err != nil || sha(raw) != e.SHA256 {
			t.Fatalf("original %s changed: %v", e.ID, err)
		}
	}
}

func TestSampleGameFailingFixtures(t *testing.T) {
	rep := runSample(t, sampleRoot(t), sampleCfg, "drop-coins")
	lost := findRule(rep, "field-lost")
	if lost == nil || lost.Subject != "coins" || rep.Verdict != "fail" {
		t.Fatalf("drop-coins: %s %+v", rep.Verdict, rep.Findings)
	}
	rep = runSample(t, sampleRoot(t), sampleNoConv, "2.0.0")
	if findRule(rep, "conversion-missing") == nil || rep.Verdict != "fail" {
		t.Fatalf("no conversion: %s %+v", rep.Verdict, rep.Findings)
	}
	rep = runSample(t, sampleRoot(t), sampleCfg, "rewrite")
	if findRule(rep, "loader-rewrote") == nil || rep.Verdict != "advisory" {
		t.Fatalf("rewrite: %s %+v", rep.Verdict, rep.Findings)
	}
	rep = runSample(t, sampleRoot(t), sampleCfg, "empty-overwrite")
	if findRule(rep, "empty-overwrite") == nil || rep.Verdict != "fail" {
		t.Fatalf("empty-overwrite: %s %+v", rep.Verdict, rep.Findings)
	}
	rep = runSample(t, sampleRoot(t), sampleCfg, "crash")
	if findRule(rep, "game-crash") == nil || rep.Verdict != "fail" {
		t.Fatalf("crash: %s %+v", rep.Verdict, rep.Findings)
	}
	root := t.TempDir()
	addSave(t, root, "1.0.0", 1, samplegame.Generate(1, 3, 10, []string{"a"}), map[string]any{"level": float64(3)})
	rep = runSample(t, root, sampleCfg, "hang")
	if findRule(rep, "game-timeout") == nil || rep.Verdict != "fail" {
		t.Fatalf("hang: %s %+v", rep.Verdict, rep.Findings)
	}
}

func mutateSample(t *testing.T, root, build string) sc.Report {
	t.Helper()
	cfg, digest := mustConfig(t, sampleCfg)
	rep, err := sc.MutateRun(context.Background(), root, cfg, digest, gameRunner(build, cfg.Timeout()), fixedNow, false)
	if err != nil {
		t.Fatal(err)
	}
	assertSchema(t, rep)
	return rep
}

func TestMutateSampleGame(t *testing.T) {
	wants := map[string]string{"2.0.0": "pass", "recover": "pass", "lenient": "fail", "crash": "fail", "empty-progress": "fail"}
	for build, verdict := range wants {
		root := t.TempDir()
		addSave(t, root, "1.0.0", 1, samplegame.Generate(1, 3, 10, []string{"a", "b"}), map[string]any{"level": float64(3)})
		rep := mutateSample(t, root, build)
		if rep.Verdict != verdict {
			t.Fatalf("%s: verdict %s, want %s: %+v", build, rep.Verdict, verdict, rep.Findings)
		}
	}
	root := t.TempDir()
	addSave(t, root, "1.0.0", 1, samplegame.Generate(1, 3, 10, []string{"a"}), map[string]any{"level": float64(3)})
	rep := mutateSample(t, root, "hang")
	if findRule(rep, "intact-save-not-loaded") == nil || rep.Verdict != "fail" {
		t.Fatalf("hang: %+v", rep.Findings)
	}
}

func cli(args ...string) (int, string, string) {
	var out, errb bytes.Buffer
	code := sc.Main(args, &out, &errb, fixedNow)
	return code, out.String(), errb.String()
}

func writeFile(t *testing.T, dir, name, content string) string {
	t.Helper()
	path := filepath.Join(dir, name)
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestCLIUsage(t *testing.T) {
	if code, _, errOut := cli(); code != 2 || !strings.HasPrefix(errOut, "usage:") {
		t.Fatalf("no args: %d %q", code, errOut)
	}
	if code, out, _ := cli("help"); code != 0 || !strings.HasPrefix(out, "usage:") {
		t.Fatalf("help: %d %q", code, out)
	}
	if code, _, _ := cli("bogus"); code != 2 {
		t.Fatalf("unknown command: %d", code)
	}
	if code, _, _ := cli("run", "-h"); code != 0 {
		t.Fatalf("run -h: %d", code)
	}
	if code, _, _ := cli("add", "--nope"); code != 2 {
		t.Fatalf("bad flag: %d", code)
	}
	var out, errb bytes.Buffer
	if code := sc.Main([]string{"help"}, &out, &errb, nil); code != 0 {
		t.Fatalf("nil clock: %d", code)
	}
}

func TestCLIAdd(t *testing.T) {
	dir := t.TempDir()
	root := filepath.Join(dir, "coll")
	save := writeFile(t, dir, "slot1.sav", "save-from-cli")
	summary := writeFile(t, dir, "summary.json", `{"level":3}`)
	args := []string{"add", "--root", root, "--save", save, "--version", "1.2.0", "--format", "1", "--summary", summary}
	code, out, _ := cli(args...)
	if code != 0 || !strings.HasPrefix(out, "dry run") {
		t.Fatalf("dry run: %d %q", code, out)
	}
	if _, err := os.Stat(filepath.Join(root, "collection.json")); err == nil {
		t.Fatal("dry run wrote the manifest")
	}
	code, out, _ = cli(append(args, "--apply")...)
	if code != 0 || !strings.HasPrefix(out, "stored: 1.2.0-") {
		t.Fatalf("apply: %d %q", code, out)
	}
	if code, _, _ := cli("add", "--root", root); code != 2 {
		t.Fatalf("missing flags: %d", code)
	}
	missing := filepath.Join(dir, "none.json")
	if code, _, _ := cli("add", "--root", root, "--save", save, "--version", "1.2.0", "--summary", missing); code != 2 {
		t.Fatalf("missing summary file: %d", code)
	}
	bad := writeFile(t, dir, "bad.json", `[]`)
	if code, _, _ := cli("add", "--root", root, "--save", save, "--version", "1.2.0", "--summary", bad); code != 2 {
		t.Fatalf("bad summary: %d", code)
	}
	if code, _, _ := cli("add", "--root", root, "--save", save, "--version", "nope", "--summary", summary); code != 2 {
		t.Fatalf("bad version: %d", code)
	}
}

func TestCLIRunAndMutate(t *testing.T) {
	dir := t.TempDir()
	cfg := writeFile(t, dir, "limits.json", sampleCfg)
	root := sampleRoot(t)
	game := []string{"--", gameBin, "--build", "2.0.0"}
	code, out, _ := cli(append([]string{"run", "--root", root, "--config", cfg}, game...)...)
	if code != 0 || !strings.Contains(out, "\nverdict: pass\n") {
		t.Fatalf("run: %d %q", code, out)
	}
	code, out, errOut := cli(append([]string{"run", "--root", root, "--config", cfg, "--json"}, game...)...)
	if code != 0 || !strings.Contains(errOut, "verdict: pass") {
		t.Fatalf("run --json: %d %q", code, errOut)
	}
	var rep sc.Report
	if err := json.Unmarshal([]byte(out), &rep); err != nil || rep.Verdict != "pass" {
		t.Fatalf("json output: %v %q", err, out)
	}
	assertSchema(t, rep)

	code, _, _ = cli("run", "--root", root, "--config", cfg, "--", gameBin, "--build", "drop-coins")
	if code != 1 {
		t.Fatalf("drop-coins exit = %d", code)
	}
	code, _, _ = cli("run", "--root", t.TempDir(), "--config", cfg, "--", gameBin, "--build", "2.0.0")
	if code != 3 {
		t.Fatalf("empty collection exit = %d", code)
	}
	if code, _, _ := cli("run", "--root", root, "--config", cfg); code != 2 {
		t.Fatalf("no game command: %d", code)
	}
	if code, _, _ := cli("run", "--root", root, "--config", filepath.Join(dir, "none.json"), "--", gameBin); code != 2 {
		t.Fatalf("missing config: %d", code)
	}
	badCfg := writeFile(t, dir, "bad.json", `{}`)
	if code, _, _ := cli("run", "--root", root, "--config", badCfg, "--", gameBin); code != 2 {
		t.Fatalf("invalid config: %d", code)
	}
	missingGame := filepath.Join(dir, "no-such-game")
	if code, _, _ := cli("run", "--root", root, "--config", cfg, "--", missingGame); code != 2 {
		t.Fatalf("missing game: %d", code)
	}
	if code, _, _ := cli("run", "--root", filepath.Join(dir, "x"), "--config", cfg, "--apply", "--", gameBin); code != 2 {
		t.Fatalf("run must not accept --apply: %d", code)
	}

	mroot := t.TempDir()
	e := addSave(t, mroot, "1.0.0", 1, samplegame.Generate(1, 3, 10, []string{"a"}), map[string]any{"level": float64(3)})
	code, out, _ = cli("mutate", "--root", mroot, "--config", cfg, "--", gameBin, "--build", "2.0.0")
	if code != 0 || !strings.Contains(out, "verdict: pass") {
		t.Fatalf("mutate: %d %q", code, out)
	}
	if _, err := os.Stat(filepath.Join(mroot, "mutants")); err == nil {
		t.Fatal("mutate without --apply must not write")
	}
	code, _, _ = cli("mutate", "--root", mroot, "--config", cfg, "--apply", "--", gameBin, "--build", "2.0.0")
	if code != 0 {
		t.Fatalf("mutate --apply: %d", code)
	}
	if _, err := os.Stat(filepath.Join(mroot, "mutants", e.ID, "future-version.sav")); err != nil {
		t.Fatalf("mutants not written: %v", err)
	}
}

func TestCLIProcess(t *testing.T) {
	dir := t.TempDir()
	cfg := writeFile(t, dir, "limits.json", sampleCfg)
	root := sampleRoot(t)
	cmd := exec.Command(cliBin, "run", "--root", root, "--config", cfg, "--json", "--", gameBin, "--build", "2.0.0")
	var stdout bytes.Buffer
	cmd.Stdout = &stdout
	if err := cmd.Run(); err != nil {
		t.Fatalf("process failed: %v", err)
	}
	var rep sc.Report
	if err := json.Unmarshal(stdout.Bytes(), &rep); err != nil || rep.Verdict != "pass" {
		t.Fatalf("process output: %v %q", err, stdout.String())
	}
	assertSchema(t, rep)

	codes := map[string][]string{
		"1": {"run", "--root", root, "--config", cfg, "--", gameBin, "--build", "drop-coins"},
		"2": {"run", "--root", root},
		"3": {"run", "--root", t.TempDir(), "--config", cfg, "--", gameBin, "--build", "2.0.0"},
	}
	for want, args := range codes {
		err := exec.Command(cliBin, args...).Run()
		var exit *exec.ExitError
		if !errors.As(err, &exit) || fmt.Sprint(exit.ExitCode()) != want {
			t.Fatalf("args %v: error %v, want exit code %s", args, err, want)
		}
	}
}
