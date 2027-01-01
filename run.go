package savecompatharness

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"sort"
	"strconv"
	"time"
)

// Mutant is a damaged variant of a save.
type Mutant struct {
	// Name is truncated, damaged, empty or future-version.
	Name string

	// Data is the mutated content.
	Data []byte
}

// Mutants builds the truncated, damaged, empty and future-version variants of a save without
// reading its format. futurePrefix is prepended to build the future-version variant.
func Mutants(data []byte, futurePrefix string) []Mutant {
	half := len(data) / 2
	truncated := append([]byte{}, data[:half]...)
	damaged := append([]byte{}, data...)
	for i := 0; i < len(damaged); i += 16 {
		damaged[i] ^= 0xFF
	}
	future := append([]byte(futurePrefix), data...)
	return []Mutant{{"truncated", truncated}, {"damaged", damaged}, {"empty", []byte{}}, {"future-version", future}}
}

func newReport(now func() time.Time, cfgSHA string, coll Collection) *Report {
	inputs := make([]Input, 0, len(coll.Entries))
	for _, e := range coll.Entries {
		inputs = append(inputs, Input{Path: e.File, SHA256: e.SHA256})
	}
	sort.Slice(inputs, func(i, j int) bool { return inputs[i].Path < inputs[j].Path })
	rep := &Report{}
	rep.Tool = ToolName
	rep.ToolVersion = ToolVersion
	rep.Date = now().UTC().Format(time.RFC3339)
	rep.Inputs = inputs
	rep.ConfigSHA256 = cfgSHA
	rep.Findings = []Finding{}
	return rep
}

func loadStored(root string, e Entry) ([]byte, error) {
	data, err := readBounded(filepath.Join(root, filepath.FromSlash(e.File)), MaxSaveBytes)
	if err != nil {
		return nil, err
	}
	if sha256Hex(data) != e.SHA256 {
		return nil, newError(CodeDamaged, "stored copy of %s no longer matches its sha256", e.ID)
	}
	return data, nil
}

func withWorkFile(data []byte, fn func(path string) error) error {
	dir, err := os.MkdirTemp("", "savecompat-")
	if err != nil {
		return newError(CodeIO, "cannot create a work folder")
	}
	defer os.RemoveAll(dir)
	path := filepath.Join(dir, "save.sav")
	if err := os.WriteFile(path, data, 0o600); err != nil {
		return newError(CodeIO, "cannot write the work copy")
	}
	return fn(path)
}

func entryConversions(cfg Config, e Entry) (map[string]Conversion, bool) {
	if e.Format == cfg.CurrentFormat {
		return nil, true
	}
	conv, ok := cfg.Conversions[strconv.Itoa(e.Format)]
	return conv, ok
}

// Run opens every stored save with the runner, always on a working copy, and checks the
// progress fields against the rules. The stored copies are never modified. An empty
// collection yields the verdict not_measured.
func Run(ctx context.Context, root string, cfg Config, cfgSHA string, runner Runner, now func() time.Time) (Report, error) {
	coll, err := LoadCollection(root)
	if err != nil {
		return Report{}, err
	}
	rep := newReport(now, cfgSHA, coll)
	if len(coll.Entries) == 0 {
		rep.add("empty-collection", SeverityInfo, "collection", float64(0), float64(1), "the collection holds no saves, nothing was measured")
	}
	for _, e := range coll.Entries {
		if err := ctx.Err(); err != nil {
			return Report{}, err
		}
		if err := runEntry(ctx, root, cfg, runner, rep, e); err != nil {
			return Report{}, err
		}
	}
	rep.finish(len(coll.Entries))
	return *rep, nil
}

func runEntry(ctx context.Context, root string, cfg Config, runner Runner, rep *Report, e Entry) error {
	data, err := loadStored(root, e)
	if err != nil {
		rep.add(CodeOf(err), SeverityError, e.ID, nil, nil, err.Error())
		return nil
	}
	convs, declared := entryConversions(cfg, e)
	if !declared {
		msg := fmt.Sprintf("save %s has format %d, the new build reads format %d, and no conversion is declared", e.ID, e.Format, cfg.CurrentFormat)
		rep.add("conversion-missing", SeverityError, e.ID, float64(e.Format), float64(cfg.CurrentFormat), msg)
		return nil
	}
	return withWorkFile(data, func(path string) error {
		out, err := runner.Open(ctx, path)
		if err != nil {
			return err
		}
		checkOutcome(rep, cfg, e, convs, out, path, len(data))
		return nil
	})
}

func checkOutcome(rep *Report, cfg Config, e Entry, convs map[string]Conversion, out Outcome, path string, goodSize int) {
	switch out.Kind {
	case KindCrash:
		rep.add("game-crash", SeverityError, e.ID, nil, nil, "the game command crashed or printed invalid output")
		return
	case KindTimeout:
		rep.add("game-timeout", SeverityError, e.ID, nil, nil, "the game command did not finish in time")
		return
	case KindControlled:
		rep.add("game-refused", SeverityError, e.ID, nil, nil, "the new build refused a stored good save")
		return
	}
	after, err := os.ReadFile(path)
	if err != nil {
		rep.add(CodeMissing, SeverityError, e.ID, nil, nil, "the loader removed the save file")
		return
	}
	afterSHA := sha256Hex(after)
	if afterSHA != e.SHA256 {
		rep.add("loader-rewrote", SeverityWarning, e.ID, afterSHA, e.SHA256, "the loader rewrote the save on open; sha256 after is the value, sha256 before is the limit")
		if len(after) == 0 {
			rep.add("empty-overwrite", SeverityError, e.ID, float64(len(after)), float64(goodSize), "the loader would overwrite a good save with an empty one")
		}
	}
	if len(out.Progress) == 0 {
		rep.add("empty-progress", SeverityError, e.ID, nil, nil, "the game returned an empty progress object")
	}
	checkFields(rep, cfg, e, convs, out.Progress)
}

func checkFields(rep *Report, cfg Config, e Entry, convs map[string]Conversion, progress map[string]any) {
	names := make([]string, 0, len(e.Summary))
	for name := range e.Summary {
		names = append(names, name)
	}
	sort.Strings(names)
	for _, name := range names {
		expected := e.Summary[name]
		rule, ok := cfg.Fields[name]
		if !ok {
			rep.add("no-limit", SeverityError, name, nil, nil, fmt.Sprintf("no rule is declared for field %s (save %s)", name, e.ID))
			continue
		}
		actual, present := progress[name]
		if !present {
			rep.add("field-lost", SeverityError, name, nil, scalar(expected), fmt.Sprintf("the new build no longer reports field %s for save %s", name, e.ID))
			continue
		}
		var conv *Conversion
		if c, declared := convs[name]; declared {
			conv = &c
		}
		failed, want := compareField(rule.Rule, conv, expected, actual)
		if failed != "" {
			msg := fmt.Sprintf("field %s of save %s: expected %v, got %v", name, e.ID, want, actual)
			rep.add(failed, SeverityError, name, scalar(actual), scalar(want), msg)
		}
	}
}

// compareField returns the name of the failed rule (empty when it holds) and the expected value.
func compareField(rule string, conv *Conversion, expected, actual any) (string, any) {
	if conv != nil {
		want, ok := applyConversion(*conv, expected)
		if !ok || !reflect.DeepEqual(want, actual) {
			return "convert-mismatch", want
		}
		return "", want
	}
	if rule == RuleNoDecrease {
		if !noDecrease(expected, actual) {
			return "field-decreased", expected
		}
		return "", expected
	}
	if !reflect.DeepEqual(expected, actual) {
		return "field-changed", expected
	}
	return "", expected
}

func applyConversion(c Conversion, expected any) (any, bool) {
	if c.Map != nil {
		key, isString := expected.(string)
		if !isString {
			raw, _ := json.Marshal(expected)
			key = string(raw)
		}
		if v, ok := c.Map[key]; ok {
			return v, true
		}
		if c.Multiply == nil && c.Add == 0 {
			// A value the map does not list has no known conversion: accepting it unchanged would hide a loss.
			return nil, false
		}
	}
	n, isNumber := expected.(float64)
	if !isNumber {
		return nil, false
	}
	factor := 1.0
	if c.Multiply != nil {
		factor = *c.Multiply
	}
	scaled := n * factor
	result := scaled + c.Add
	return result, true
}

func noDecrease(expected, actual any) bool {
	switch e := expected.(type) {
	case float64:
		a, ok := actual.(float64)
		return ok && a >= e
	case []any:
		a, ok := actual.([]any)
		if !ok {
			return false
		}
		for _, x := range e {
			found := false
			for _, y := range a {
				if reflect.DeepEqual(x, y) {
					found = true
					break
				}
			}
			if !found {
				return false
			}
		}
		return true
	}
	return reflect.DeepEqual(expected, actual)
}

// MutateRun opens truncated, damaged, empty and future-version variants of every stored save.
// The unchanged save is opened first: when it does not load, a refused variant proves nothing.
// Only a controlled error or a recovery from backup passes. With apply, the variants are also
// written under <root>/mutants.
func MutateRun(ctx context.Context, root string, cfg Config, cfgSHA string, runner Runner, now func() time.Time, apply bool) (Report, error) {
	coll, err := LoadCollection(root)
	if err != nil {
		return Report{}, err
	}
	rep := newReport(now, cfgSHA, coll)
	if len(coll.Entries) == 0 {
		rep.add("empty-collection", SeverityInfo, "collection", float64(0), float64(1), "the collection holds no saves, nothing was measured")
	}
	for _, e := range coll.Entries {
		data, err := loadStored(root, e)
		if err != nil {
			rep.add(CodeOf(err), SeverityError, e.ID, nil, nil, err.Error())
			continue
		}
		if err := ctx.Err(); err != nil {
			return Report{}, err
		}
		loads, err := intactLoads(ctx, runner, data)
		if err != nil {
			return Report{}, err
		}
		if !loads {
			rep.add("intact-save-not-loaded", SeverityError, e.ID, nil, nil, "the game did not load the unchanged save, its mutants were not judged")
			continue
		}
		for _, m := range Mutants(data, cfg.FuturePrefix) {
			if err := ctx.Err(); err != nil {
				return Report{}, err
			}
			subject := e.ID + "/" + m.Name
			err := withWorkFile(m.Data, func(path string) error {
				out, err := runner.Open(ctx, path)
				if err != nil {
					return err
				}
				classifyMutant(rep, subject, out)
				return nil
			})
			if err != nil {
				return Report{}, err
			}
			if apply {
				if err := writeMutant(root, e, m); err != nil {
					return Report{}, err
				}
			}
		}
	}
	rep.finish(len(coll.Entries))
	return *rep, nil
}

func intactLoads(ctx context.Context, runner Runner, data []byte) (bool, error) {
	loads := false
	err := withWorkFile(data, func(path string) error {
		out, err := runner.Open(ctx, path)
		loads = out.Kind == KindOK && len(out.Progress) > 0
		return err
	})
	return loads, err
}

func classifyMutant(rep *Report, subject string, out Outcome) {
	switch {
	case out.Kind == KindCrash:
		rep.add("mutant-crash", SeverityError, subject, nil, nil, "the game crashed on a mutated save")
	case out.Kind == KindTimeout:
		rep.add("mutant-timeout", SeverityError, subject, nil, nil, "the game timed out on a mutated save")
	case out.Kind == KindControlled:
		return
	case len(out.Progress) == 0:
		rep.add("mutant-empty-progress", SeverityError, subject, nil, nil, "the game returned an empty progress object for a mutated save")
	case out.Recovered:
		return
	default:
		rep.add("mutant-accepted", SeverityError, subject, nil, nil, "the game accepted a mutated save without an error or a recovery")
	}
}

func writeMutant(root string, e Entry, m Mutant) error {
	dir := filepath.Join(root, "mutants", e.ID)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return newError(CodeIO, "cannot create the mutants folder")
	}
	name := m.Name + ".sav"
	if err := os.WriteFile(filepath.Join(dir, name), m.Data, 0o600); err != nil {
		return newError(CodeIO, "cannot write a mutated save")
	}
	return nil
}
