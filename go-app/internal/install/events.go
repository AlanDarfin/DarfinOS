// Package install contains the read-only Go side of the DarfinOS event
// contract. It mirrors the Bash producer (darfinos_event / run_step) and the
// Python reducer (apply_event) without starting processes or touching packages.
package install

import (
	"strconv"
	"strings"
)

// ContractVersion is incremented only when the wire grammar changes in an
// incompatible way. Go and Python/Bash must agree on it.
const ContractVersion = 1

const (
	StepStart     = "STEP_START"
	StepDone      = "STEP_DONE"
	StepAlready   = "STEP_ALREADY"
	StepFail      = "STEP_FAIL"
	StepSkip      = "STEP_SKIP"
	Pkg           = "PKG"
	PromptConfirm = "PROMPT_CONFIRM"
	PromptChoose  = "PROMPT_CHOOSE"
)

// Event is a parsed line from the dedicated event file descriptor.
type Event struct {
	Schema   int
	Kind     string
	Step     string
	Manager  string
	Packages []string
	Default  string
	Options  string
	Question string
	Code     int
	Raw      string
}

// Parse accepts exactly the grammar emitted by the Bash backend. Unknown or
// malformed lines are ignored so a stray PTY line can never change state.
func Parse(line string) (Event, bool) {
	raw := strings.TrimRight(line, "\r\n")
	if raw == "" {
		return Event{}, false
	}
	parts := strings.SplitN(raw, ":", 4)
	e := Event{Schema: ContractVersion, Kind: parts[0], Raw: raw}
	switch e.Kind {
	case StepStart, StepDone, StepAlready:
		if len(parts) != 2 || !validName(parts[1]) {
			return Event{}, false
		}
		e.Step = parts[1]
	case StepFail:
		if len(parts) != 3 || !validName(parts[1]) {
			return Event{}, false
		}
		code, err := strconv.Atoi(parts[2])
		if err != nil || code == 0 {
			return Event{}, false
		}
		e.Step, e.Code = parts[1], code
	case StepSkip:
		// STEP_SKIP:name:desmarcada or STEP_SKIP:name:dependencia:<dep>
		if (len(parts) != 3 && len(parts) != 4) || !validName(parts[1]) || parts[2] == "" {
			return Event{}, false
		}
		e.Step = parts[1]
	case Pkg:
		if len(parts) != 3 || !validName(parts[1]) {
			return Event{}, false
		}
		e.Manager = parts[1]
		for _, name := range strings.Fields(parts[2]) {
			if !validPackage(name) {
				return Event{}, false
			}
			e.Packages = append(e.Packages, name)
		}
		if len(e.Packages) == 0 {
			return Event{}, false
		}
	case PromptConfirm:
		if len(parts) != 3 || (parts[1] != "s" && parts[1] != "n") || parts[2] == "" {
			return Event{}, false
		}
		e.Default, e.Question = parts[1], parts[2]
	case PromptChoose:
		if len(parts) != 4 || parts[1] == "" || parts[2] == "" || parts[3] == "" {
			return Event{}, false
		}
		e.Default, e.Options, e.Question = parts[1], parts[2], parts[3]
	default:
		return Event{}, false
	}
	return e, true
}

func validName(value string) bool {
	if value == "" || len(value) > 80 {
		return false
	}
	for _, r := range value {
		if (r < 'a' || r > 'z') && (r < 'A' || r > 'Z') && (r < '0' || r > '9') && r != '_' && r != '-' {
			return false
		}
	}
	return true
}

func validPackage(value string) bool {
	if value == "" || len(value) > 120 {
		return false
	}
	for _, r := range value {
		if (r < 'a' || r > 'z') && (r < 'A' || r > 'Z') && (r < '0' || r > '9') &&
			r != '_' && r != '-' && r != '.' && r != '+' && r != '@' && r != '/' {
			return false
		}
	}
	return true
}

// Package identifies one package from the static preview. It mirrors the
// (manager, name) tuples used by the Python reducer.
type Package struct {
	Manager string
	Name    string
}

// State is the reducible view of one installation run.
type State struct {
	Statuses map[string]string
	Packages map[Package]struct{}
	Current  string
}

// NewState starts every known step as pending, like the Python cockpit.
func NewState(names []string) State {
	statuses := make(map[string]string, len(names))
	for _, name := range names {
		statuses[name] = "PEND"
	}
	return State{Statuses: statuses, Packages: map[Package]struct{}{}}
}

// Ensure registers a step seen for the first time in a live stream. The Bash
// backend knows the full plan, but a Go monitor may attach after it started.
func (s *State) Ensure(name string) {
	if s.Statuses == nil {
		s.Statuses = map[string]string{}
	}
	if _, ok := s.Statuses[name]; !ok && validName(name) {
		s.Statuses[name] = "PEND"
	}
}

// Apply reproduces DarfinOSInstallScript-TUI.py:apply_event exactly, including
// STEP_ALREADY. It returns the new current step.
func (s *State) Apply(e Event) string {
	switch e.Kind {
	case StepStart, StepDone, StepAlready, StepFail, StepSkip:
		if _, known := s.Statuses[e.Step]; !known {
			return s.Current
		}
		status := map[string]string{
			StepStart: "RUN", StepDone: "DONE", StepAlready: "ALREADY",
			StepFail: "FAIL", StepSkip: "SKIP",
		}[e.Kind]
		s.Statuses[e.Step] = status
		if e.Kind == StepStart {
			s.Current = e.Step
		}
	case Pkg:
		if s.Packages == nil {
			s.Packages = map[Package]struct{}{}
		}
		for _, name := range e.Packages {
			s.Packages[Package{Manager: e.Manager, Name: name}] = struct{}{}
		}
	}
	return s.Current
}

// Done counts DONE and ALREADY, matching both the Python cockpit and runs.go.
func (s State) Done() int {
	done := 0
	for _, status := range s.Statuses {
		if status == "DONE" || status == "ALREADY" {
			done++
		}
	}
	return done
}

// Failed counts FAIL statuses only.
func (s State) Failed() int {
	failed := 0
	for _, status := range s.Statuses {
		if status == "FAIL" {
			failed++
		}
	}
	return failed
}
