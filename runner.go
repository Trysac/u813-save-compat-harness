package savecompatharness

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"os/exec"
	"path/filepath"
	"time"
)

// Kind classifies what happened when the game command opened a save.
type Kind string

// KindOK means the command printed a progress object.
const KindOK Kind = "ok"

// KindControlled means the game refused the save with a controlled error.
const KindControlled Kind = "controlled"

// KindCrash means the command failed in any other way.
const KindCrash Kind = "crash"

// KindTimeout means the command did not finish in time.
const KindTimeout Kind = "timeout"

// ExitControlled is the exit code by which the game reports a controlled refusal.
const ExitControlled = 10

// ProgressPrefix starts the one output line that holds the progress object when the game also prints other lines.
// Engines write their own start-up lines to the standard output, so a real player cannot print the object alone.
const ProgressPrefix = "savecompat:"

const keyRecovered = "recovered_from_backup"

const keyError = "error"

// Outcome is the result of opening one save.
type Outcome struct {
	// Kind classifies the result.
	Kind Kind

	// Progress holds the progress fields when Kind is KindOK.
	Progress map[string]any

	// Recovered is true when the game reported a recovery from backup.
	Recovered bool
}

// Runner opens a save with the new build of the game.
type Runner interface {
	// Open opens the save at savePath, a working copy, and reports what happened.
	Open(ctx context.Context, savePath string) (Outcome, error)
}

// ExecRunner runs the game command with the save path as its only extra argument.
type ExecRunner struct {
	// Command is the executable and its fixed arguments.
	Command []string

	// Timeout bounds one run; five seconds when zero.
	Timeout time.Duration
}

type capBuffer struct {
	buf  bytes.Buffer
	over bool
}

func (c *capBuffer) Write(p []byte) (int, error) {
	room := MaxOutputBytes - c.buf.Len()
	if len(p) > room {
		c.over = true
		c.buf.Write(p[:room])
		return len(p), nil
	}
	c.buf.Write(p)
	return len(p), nil
}

// Open implements Runner. It never parses the save; it only reads the command output.
func (r ExecRunner) Open(ctx context.Context, savePath string) (Outcome, error) {
	if len(r.Command) == 0 || r.Command[0] == "" {
		return Outcome{}, newError(CodeUsage, "the game command is empty")
	}
	timeout := r.Timeout
	if timeout <= 0 {
		timeout = 5 * time.Second
	}
	cctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	args := append([]string{}, r.Command[1:]...)
	args = append(args, savePath)
	cmd := exec.CommandContext(cctx, r.Command[0], args...)
	out := &capBuffer{}
	cmd.Stdout = out
	cmd.WaitDelay = time.Second
	err := cmd.Run()
	if ctx.Err() != nil {
		return Outcome{}, ctx.Err()
	}
	if err != nil && cctx.Err() == context.DeadlineExceeded {
		return Outcome{Kind: KindTimeout}, nil
	}
	if err != nil {
		var exit *exec.ExitError
		if !errors.As(err, &exit) {
			return Outcome{}, newError(CodeRunner, "cannot start the game command %s", filepath.Base(r.Command[0]))
		}
		if exit.ExitCode() == ExitControlled {
			return Outcome{Kind: KindControlled}, nil
		}
		return Outcome{Kind: KindCrash}, nil
	}
	if out.over {
		return Outcome{Kind: KindCrash}, nil
	}
	return parseOutcome(out.buf.Bytes()), nil
}

// progressJSON returns the progress object's text: the rest of the single line that starts with ProgressPrefix, or the
// whole output when no line has the prefix. Two marked lines are ambiguous and give nothing.
func progressJSON(data []byte) []byte {
	var marked []byte
	found := false
	for _, line := range bytes.Split(data, []byte("\n")) {
		rest, ok := bytes.CutPrefix(bytes.TrimSpace(line), []byte(ProgressPrefix))
		if !ok {
			continue
		}
		if found {
			return nil
		}
		marked, found = rest, true
	}
	if found {
		return marked
	}
	return data
}

func parseOutcome(output []byte) Outcome {
	data := progressJSON(output)
	if !jsonDepthOK(data, MaxJSONDepth) {
		return Outcome{Kind: KindCrash}
	}
	var m map[string]any
	if err := json.Unmarshal(data, &m); err != nil || m == nil {
		return Outcome{Kind: KindCrash}
	}
	if _, has := m[keyError]; has {
		return Outcome{Kind: KindControlled}
	}
	recovered, _ := m[keyRecovered].(bool)
	delete(m, keyRecovered)
	return Outcome{Kind: KindOK, Progress: m, Recovered: recovered}
}
