// Package samplegame is a synthetic game used to test the harness. Its text save format and
// its behaviours are invented for the tests and contain nothing from any real game.
package samplegame

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"strconv"
	"strings"
	"time"
)

// ExitControlled is the exit code of a controlled refusal.
const ExitControlled = 10

var errBadSave = errors.New("bad save")

// Save is the parsed sample save.
type Save struct {
	// Format is the save format number.
	Format int

	// Level is the player level.
	Level int

	// Coins is the stored coin count.
	Coins int

	// Unlocks lists unlocked items.
	Unlocks []string
}

// Generate builds the bytes of a sample save.
func Generate(format, level, coins int, unlocks []string) []byte {
	text := fmt.Sprintf("format=%d\nlevel=%d\ncoins=%d\nunlocks=%s\n", format, level, coins, strings.Join(unlocks, ","))
	return []byte(text)
}

// Parse reads a sample save and rejects anything that is not complete.
func Parse(data []byte) (Save, error) {
	var s Save
	seen := map[string]bool{}
	for _, line := range strings.Split(strings.TrimSuffix(string(data), "\n"), "\n") {
		key, val, ok := strings.Cut(line, "=")
		if !ok {
			return Save{}, errBadSave
		}
		var err error
		switch key {
		case "format":
			s.Format, err = strconv.Atoi(val)
		case "level":
			s.Level, err = strconv.Atoi(val)
		case "coins":
			s.Coins, err = strconv.Atoi(val)
		case "unlocks":
			s.Unlocks = []string{}
			if val != "" {
				s.Unlocks = strings.Split(val, ",")
			}
		default:
			return Save{}, errBadSave
		}
		if err != nil {
			return Save{}, errBadSave
		}
		seen[key] = true
	}
	if len(seen) != 4 {
		return Save{}, errBadSave
	}
	return s, nil
}

// Main runs one build of the sample game: args are --build NAME SAVEPATH.
func Main(args []string, stdout io.Writer) int {
	if len(args) != 3 || args[0] != "--build" {
		return 64
	}
	build, path := args[1], args[2]
	switch build {
	case "crash":
		return 139
	case "hang":
		time.Sleep(time.Minute)
		return 0
	case "flood":
		_, _ = io.WriteString(stdout, strings.Repeat("x", 2097152))
		return 0
	case "garbage":
		_, _ = io.WriteString(stdout, "not json")
		return 0
	case "engine-lines":
		_, _ = io.WriteString(stdout, "[Engine] start {\"level\":9}\n\nsavecompat:{\"level\":4}\r\n[Engine] stop\n")
		return 0
	case "two-marked":
		_, _ = io.WriteString(stdout, "savecompat:{\"level\":4}\nsavecompat:{\"level\":5}\n")
		return 0
	case "marked-garbage":
		_, _ = io.WriteString(stdout, "{\"level\":4}\nsavecompat:not json\n")
		return 0
	case "softerror":
		_, _ = io.WriteString(stdout, `{"error":"refused"}`)
		return 0
	case "empty-progress":
		_, _ = io.WriteString(stdout, `{}`)
		return 0
	case "lenient":
		_, _ = io.WriteString(stdout, `{"level":1}`)
		return 0
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return ExitControlled
	}
	save, err := Parse(data)
	if err != nil {
		if build == "recover" {
			_, _ = io.WriteString(stdout, `{"level":1,"recovered_from_backup":true}`)
			return 0
		}
		return ExitControlled
	}
	maxFormat := 2
	if build == "1.0.0" {
		maxFormat = 1
	}
	if save.Format < 1 || save.Format > maxFormat {
		return ExitControlled
	}
	coins := save.Coins
	if save.Format == 1 && maxFormat == 2 {
		coins = save.Coins * 10
	}
	progress := map[string]any{"level": save.Level, "coins": coins, "unlocks": save.Unlocks}
	switch build {
	case "drop-coins":
		delete(progress, "coins")
	case "rewrite":
		_ = os.WriteFile(path, Generate(2, save.Level, coins, save.Unlocks), 0o600)
	case "empty-overwrite":
		_ = os.WriteFile(path, nil, 0o600)
	}
	_ = json.NewEncoder(stdout).Encode(progress)
	return 0
}
