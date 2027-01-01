package savecompatharness

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"time"
)

const usageText = `usage: savecompat <command> [flags]

commands:
  add     --root R --save FILE --version X.Y.Z [--format N] --summary FILE [--apply]
  run     --root R --config FILE [--json] -- GAME-COMMAND [ARGS...]
  mutate  --root R --config FILE [--json] [--apply] -- GAME-COMMAND [ARGS...]

exit codes: 0 pass or advisory, 1 error findings, 2 usage or configuration, 3 not measured.
nothing is modified without --apply.
`

// Main runs the savecompat command line and returns the process exit code.
func Main(args []string, stdout, stderr io.Writer, now func() time.Time) int {
	if now == nil {
		now = time.Now
	}
	if len(args) == 0 {
		fmt.Fprint(stderr, usageText)
		return 2
	}
	var code int
	var err error
	switch args[0] {
	case "add":
		code, err = cmdAdd(args[1:], stdout, stderr)
	case "run", "mutate":
		code, err = cmdCheck(args[0], args[1:], stdout, stderr, now)
	case "help", "-h", "--help":
		fmt.Fprint(stdout, usageText)
		return 0
	default:
		fmt.Fprintf(stderr, "unknown command %q\n%s", truncate(args[0], 50), usageText)
		return 2
	}
	if err != nil {
		fmt.Fprintf(stderr, "error: %v\n", err)
		return 2
	}
	return code
}

func flagResult(err error) (int, error) {
	if errors.Is(err, flag.ErrHelp) {
		return 0, nil
	}
	return 2, nil
}

func cmdAdd(args []string, stdout, stderr io.Writer) (int, error) {
	set := flag.NewFlagSet("add", flag.ContinueOnError)
	set.SetOutput(stderr)
	root := set.String("root", "", "collection folder")
	save := set.String("save", "", "save file to store")
	version := set.String("version", "", "game version that wrote the save, for example 1.2.0")
	format := set.Int("format", 1, "save format number of that version")
	summaryPath := set.String("summary", "", "JSON file with the expected progress summary")
	apply := set.Bool("apply", false, "write the copy; without it nothing is modified")
	if err := set.Parse(args); err != nil {
		return flagResult(err)
	}
	if *root == "" || *save == "" || *version == "" || *summaryPath == "" {
		return 0, newError(CodeUsage, "add needs --root, --save, --version and --summary")
	}
	raw, err := readBounded(*summaryPath, MaxConfigBytes)
	if err != nil {
		return 0, err
	}
	summary, err := ParseSummary(raw)
	if err != nil {
		return 0, err
	}
	entry, err := Add(*root, AddOptions{SavePath: *save, Version: *version, Format: *format, Summary: summary, Apply: *apply})
	if err != nil {
		return 0, err
	}
	mode := "dry run (use --apply to store)"
	if *apply {
		mode = "stored"
	}
	fmt.Fprintf(stdout, "%s: %s\nversion: %s\nformat: %d\nsha256: %s\nfile: %s\n", mode, entry.ID, entry.Version, entry.Format, entry.SHA256, entry.File)
	return 0, nil
}

func cmdCheck(name string, args []string, stdout, stderr io.Writer, now func() time.Time) (int, error) {
	set := flag.NewFlagSet(name, flag.ContinueOnError)
	set.SetOutput(stderr)
	root := set.String("root", "", "collection folder")
	cfgPath := set.String("config", "", "limits file")
	asJSON := set.Bool("json", false, "print the JSON report on stdout and the summary on stderr")
	apply := new(bool)
	if name == "mutate" {
		apply = set.Bool("apply", false, "also write the mutated saves under <root>/mutants")
	}
	if err := set.Parse(args); err != nil {
		return flagResult(err)
	}
	if *root == "" || *cfgPath == "" || set.NArg() == 0 {
		return 0, newError(CodeUsage, "%s needs --root, --config and a game command after --", name)
	}
	raw, err := readBounded(*cfgPath, MaxConfigBytes)
	if err != nil {
		return 0, err
	}
	cfg, digest, err := ParseConfig(raw)
	if err != nil {
		return 0, err
	}
	runner := ExecRunner{Command: set.Args(), Timeout: cfg.Timeout()}
	var rep Report
	if name == "mutate" {
		rep, err = MutateRun(context.Background(), *root, cfg, digest, runner, now, *apply)
	} else {
		rep, err = Run(context.Background(), *root, cfg, digest, runner, now)
	}
	if err != nil {
		return 0, err
	}
	if *asJSON {
		doc, _ := rep.JSON()
		fmt.Fprintln(stdout, string(doc))
		fmt.Fprint(stderr, rep.Text())
	} else {
		fmt.Fprint(stdout, rep.Text())
	}
	return ExitCode(rep.Verdict), nil
}
