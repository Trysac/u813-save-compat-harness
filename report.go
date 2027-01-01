package savecompatharness

import (
	"encoding/json"
	"fmt"
	"strings"
)

// ToolName is the tool field of every report.
const ToolName = "save-compat-harness"

// ToolVersion is the tool_version field of every report.
const ToolVersion = "0.1.0"

// VerdictPass means no finding of severity error or warning.
const VerdictPass = "pass"

// VerdictFail means at least one finding of severity error.
const VerdictFail = "fail"

// VerdictAdvisory means warnings only.
const VerdictAdvisory = "advisory"

// VerdictNotMeasured means nothing was measured.
const VerdictNotMeasured = "not_measured"

// SeverityInfo is the lowest severity.
const SeverityInfo = "info"

// SeverityWarning marks a finding that does not fail the run.
const SeverityWarning = "warning"

// SeverityError marks a finding that fails the run.
const SeverityError = "error"

// Input is one checked file.
type Input struct {
	// Path is relative to the collection root.
	Path string `json:"path"`

	// SHA256 is the digest of the file.
	SHA256 string `json:"sha256"`
}

// Finding is one observation of a rule.
type Finding struct {
	// Rule names the rule.
	Rule string `json:"rule"`

	// Severity is info, warning or error.
	Severity string `json:"severity"`

	// Subject is what the finding is about.
	Subject string `json:"subject"`

	// Value is the measure; nil when it could not be measured.
	Value any `json:"value"`

	// Limit is the reference the value was compared with.
	Limit any `json:"limit"`

	// Message explains the finding.
	Message string `json:"message"`
}

// Report is the tool-report.v1 document.
type Report struct {
	// Tool is the tool name.
	Tool string `json:"tool"`

	// ToolVersion is the tool version.
	ToolVersion string `json:"tool_version"`

	// Date is an RFC 3339 date-time.
	Date string `json:"date"`

	// Inputs lists the checked saves.
	Inputs []Input `json:"inputs"`

	// ConfigSHA256 is the digest of the limits file.
	ConfigSHA256 string `json:"config_sha256"`

	// Verdict is pass, fail, advisory or not_measured.
	Verdict string `json:"verdict"`

	// Findings lists every observation.
	Findings []Finding `json:"findings"`

	// Summary is a one-line description.
	Summary string `json:"summary"`
}

func (r *Report) add(rule, severity, subject string, value, limit any, message string) {
	if subject == "" {
		subject = "collection"
	}
	if message == "" {
		message = rule
	}
	f := Finding{Rule: rule, Severity: severity, Subject: truncate(subject, 300), Value: value, Limit: limit, Message: truncate(message, 300)}
	r.Findings = append(r.Findings, f)
}

func (r *Report) finish(count int) {
	errs, warns := 0, 0
	for _, f := range r.Findings {
		switch f.Severity {
		case SeverityError:
			errs++
		case SeverityWarning:
			warns++
		}
	}
	switch {
	case errs > 0:
		r.Verdict = VerdictFail
	case count == 0:
		r.Verdict = VerdictNotMeasured
	case warns > 0:
		r.Verdict = VerdictAdvisory
	default:
		r.Verdict = VerdictPass
	}
	r.Summary = fmt.Sprintf("%s: %d saves checked, %d errors, %d warnings", r.Verdict, count, errs, warns)
}

// JSON renders the report as indented JSON.
func (r Report) JSON() ([]byte, error) {
	return json.MarshalIndent(r, "", "  ")
}

// Text renders a readable summary.
func (r Report) Text() string {
	var b strings.Builder
	fmt.Fprintf(&b, "%s %s\nverdict: %s\n", r.Tool, r.ToolVersion, r.Verdict)
	for _, f := range r.Findings {
		fmt.Fprintf(&b, "[%s] %s %s: %s\n", f.Severity, f.Rule, f.Subject, f.Message)
	}
	fmt.Fprintf(&b, "%s\n", r.Summary)
	return b.String()
}

// ExitCode maps a verdict to a process exit code: 0 pass or advisory, 1 fail, 3 not measured.
func ExitCode(verdict string) int {
	switch verdict {
	case VerdictPass, VerdictAdvisory:
		return 0
	case VerdictFail:
		return 1
	case VerdictNotMeasured:
		return 3
	}
	return 2
}

// CombineExit merges the exit codes of a batch: 2 wins, then 3, then 1. Empty input is 3.
func CombineExit(codes ...int) int {
	if len(codes) == 0 {
		return 3
	}
	has := map[int]bool{}
	for _, c := range codes {
		has[c] = true
	}
	switch {
	case has[2]:
		return 2
	case has[3]:
		return 3
	case has[1]:
		return 1
	}
	return 0
}

func scalar(v any) any {
	switch t := v.(type) {
	case nil, bool, string, float64:
		return t
	}
	raw, _ := json.Marshal(v)
	return truncate(string(raw), 100)
}
