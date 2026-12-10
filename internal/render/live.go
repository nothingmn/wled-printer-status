// The Overview screen's one live line: what the printer is doing, and as much of the rest of what
// it truthfully knows as it has told this module.
//
// # The symptom this answers
//
// The Overview row said a state word and a percentage. Between the stages a print goes through —
// a machine that has taken a job and is heating, a machine waiting on a person, a print at 0 % —
// the word alone is nearly nothing, and the numbers the printer had already reported (both heaters
// and whether a spool is loaded) sat in the payload unread. The operator asked for them on one line,
// in a fixed order, with a clause dropped rather than shown empty.
//
// # The rules, which are the whole of this file
//
//   - **The state leads.** It is the machine's own word, uppercased, and it is the only clause that
//     is always there: an unknown state draws no line at all, because a line whose first word is a
//     guess is a line about nothing.
//   - **Each later clause appears only when its values are known**, in the fixed order nozzle, bed,
//     filament. A heater the machine has not reported omits its clause; it is never printed as
//     `0/0 °C` and never as a dash.
//   - **A temperature is `now/target`,** whole degrees, one spelling: `240/240 °C`. A target of zero
//     is a heater that is off and is printed as `0`, not as "off" — it is a number the machine gave.
//   - **Filament is the one clause that is not about a reading being present.** The printer reports a
//     spool only while a job is in progress, so an empty material on an idle or finished machine is
//     silence and not an empty spool. `no filament loaded` is said only while the machine is BUSY or
//     PRINTING and has reported no material — the one state in which the machine would have said.
//
// Nothing here reads a clock, asks a light or fetches anything: the line is built from the frame the
// status route already carries, which is what makes it update on the same poll as the rest of the
// screen.
package render

import (
	"math"
	"strconv"
	"strings"
)

const (
	// LiveLineSeparator is what sits between the clauses. It is one spelling in one place so that
	// the Overview, a log line and a test cannot disagree about the spacing.
	LiveLineSeparator = " · "

	// liveNoFilament is the clause a busy machine with no spool earns. Words, not a code: it is
	// read by a person deciding whether to walk over with a spool.
	liveNoFilament = "no filament loaded"

	liveNozzle  = "nozzle "
	liveBed     = "bed "
	liveDegrees = " °C"
)

// LiveLine is the Overview's one line for this frame and the state the machine reported, or the
// empty string when even the state is unknown.
//
// state is the printer's own word (`BUSY`, `PRINTING`, `IDLE`, …) as the status route carries it,
// which is the one fact here that does not come from the frame: the frame says what the light draws,
// and a state word is what the machine says about itself.
func (f Frame) LiveLine(state string) string {
	lead := strings.ToUpper(strings.TrimSpace(state))
	if lead == "" {
		return ""
	}

	clauses := make([]string, 0, 4)
	clauses = append(clauses, lead)

	if f.Panel.Nozzle.Reported {
		clauses = append(clauses, liveNozzle+liveDegreesOf(f.Panel.Nozzle))
	}

	if f.Panel.Bed.Reported {
		clauses = append(clauses, liveBed+liveDegreesOf(f.Panel.Bed))
	}

	if speaksOfFilament(lead) && strings.TrimSpace(f.Panel.Material) == "" {
		clauses = append(clauses, liveNoFilament)
	}

	return strings.Join(clauses, LiveLineSeparator)
}

// speaksOfFilament reports whether this state is one in which the machine would have reported a
// spool if one were loaded.
//
// It is the trap this file exists to keep: a printer reports its material only while a job is in
// progress, so an idle or finished machine reports none whatever is in the head. Reading that
// silence as "no filament" would put the sentence on the Overview of every machine in the room that
// is not printing.
func speaksOfFilament(state string) bool {
	switch state {
	case "BUSY", "PRINTING":
		return true
	}

	return false
}

// liveDegreesOf is one heater as `now/target °C`, in whole degrees.
func liveDegreesOf(degrees Degrees) string {
	return liveWhole(degrees.Now) + "/" + liveWhole(degrees.Target) + liveDegrees
}

// liveWhole is one temperature in whole degrees: the nearest degree, and never a minus sign in
// front of a zero. A heater held at -0.4 °C by a cold room is zero degrees and not `-0`.
func liveWhole(celsius float64) string {
	rounded := math.Round(celsius)
	if rounded == 0 {
		return "0"
	}

	return strconv.FormatFloat(rounded, 'f', 0, 64)
}
