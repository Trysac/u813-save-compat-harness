package savecompatharness

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
)

// CodeUsage marks a wrong command line or wrong arguments.
const CodeUsage = "usage"

// CodeConfig marks an invalid limits file.
const CodeConfig = "config"

// CodeMissing marks a save or manifest that does not exist.
const CodeMissing = "missing"

// CodeDamaged marks a save or manifest whose content cannot be trusted.
const CodeDamaged = "damaged"

// CodeLocked marks a save that is in use or cannot be opened.
const CodeLocked = "locked"

// CodeLimit marks an input that exceeds a size or count limit.
const CodeLimit = "limit"

// CodeRunner marks a game command that cannot be started.
const CodeRunner = "runner"

// CodeIO marks a failed write.
const CodeIO = "io"

// MaxSaveBytes is the largest save the harness reads.
const MaxSaveBytes = 67108864

// MaxConfigBytes is the largest limits or summary file the harness reads.
const MaxConfigBytes = 1048576

// MaxManifestBytes is the largest collection manifest the harness reads.
const MaxManifestBytes = 16777216

// MaxEntries is the largest number of saves in one collection.
const MaxEntries = 10000

// MaxOutputBytes is the largest game output the harness keeps.
const MaxOutputBytes = 1048576

// MaxJSONDepth is the deepest nesting accepted in any JSON input.
const MaxJSONDepth = 32

// Error is the single error type of the library.
type Error struct {
	// Code is a stable machine-readable identifier.
	Code string

	// Message is a human-readable text of at most 200 characters.
	Message string
}

// Error implements the error interface.
func (e *Error) Error() string {
	return e.Code + ": " + e.Message
}

// CodeOf returns the code of a library error, or an empty string for any other error.
func CodeOf(err error) string {
	var e *Error
	if errors.As(err, &e) {
		return e.Code
	}
	return ""
}

func newError(code, format string, args ...any) *Error {
	return &Error{Code: code, Message: truncate(fmt.Sprintf(format, args...), 200)}
}

func truncate(s string, n int) string {
	r := []rune(s)
	if len(r) <= n {
		return s
	}
	return string(r[:n])
}

func sha256Hex(b []byte) string {
	sum := sha256.Sum256(b)
	return hex.EncodeToString(sum[:])
}

// readBounded reads a whole file of at most limit bytes and maps failures to typed errors.
func readBounded(path string, limit int64) ([]byte, error) {
	name := filepath.Base(path)
	lock := path + ".lock"
	if _, err := os.Stat(lock); err == nil {
		return nil, newError(CodeLocked, "%s is locked by a .lock file", name)
	}
	f, err := os.Open(path)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, newError(CodeMissing, "%s does not exist", name)
	}
	if err != nil {
		return nil, newError(CodeLocked, "%s cannot be opened", name)
	}
	defer f.Close()
	extra := limit + 1
	data, err := io.ReadAll(io.LimitReader(f, extra))
	if err != nil {
		return nil, newError(CodeDamaged, "%s cannot be read", name)
	}
	if int64(len(data)) > limit {
		return nil, newError(CodeLimit, "%s exceeds %d bytes", name, limit)
	}
	return data, nil
}
