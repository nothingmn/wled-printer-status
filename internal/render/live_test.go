// The Overview's one live line, tested as the pure function it is.
//
// Five questions, and each is a way the line could mislead:
//
//  1. **Every clause it knows.** Both heaters reported and a spool in the head: the line carries the
//     state, the nozzle, the bed and nothing about filament, in that order and in that spelling.
//  2. **A clause it does not know.** A heater the machine has not reported omits its clause rather
//     than printing a dash or a zero — a temperature nobody measured is not zero degrees.
//  3. **The filament trap.** `material` is empty on every idle and finished machine, because the
//     printer only reports a spool while a job runs. The sentence is said only while the machine is
//     BUSY or PRINTING.
//  4. **The operator's own line.** Today's measured values, built exactly as he asked for it.
//  5. **No state, no line.** A line that begins with a guess is a line about nothing.
package render

import (
	"strings"
	"testing"
)

// liveFrame is a frame carrying the readings a panel would draw: both heaters, and whatever the
// machine reported for material.
func liveFrame(material string, nozzleNow, nozzleTarget, bedNow, bedTarget float64) Frame {
	return Frame{
		Colour: ColourBusy,
		Total:  16384,
		Reason: ReasonProgressUnknown,
		Panel: PanelFacts{
			RemainingSeconds: noPercent,
			PrintingSeconds:  noPercent,
			Nozzle:           Degrees{Now: nozzleNow, Target: nozzleTarget, Reported: true},
			Bed:              Degrees{Now: bedNow, Target: bedTarget, Reported: true},
			Material:         material,
			Printer:          "Kevin",
		},
	}
}

// TestTheLiveLineSaysEveryClauseItKnows is the whole line with a spool in the head: the state leads,
// the two heaters follow in their fixed order, and nothing is claimed about filament because the
// machine reported one.
func TestTheLiveLineSaysEveryClauseItKnows(t *testing.T) {
	got := liveFrame("PETG", 239.9, 240, 23.4, 0).LiveLine("BUSY")
	want := "BUSY · nozzle 240/240 °C · bed 23/0 °C"

	if got != want {
		t.Fatalf("the line is %q, want %q", got, want)
	}
}

// TestTheLiveLineDropsAClauseItDoesNotKnow is the rule that a missing value omits its clause. Four
// cases: no bed, no nozzle, neither, and a heater reported at zero, which is a number and is drawn.
func TestTheLiveLineDropsAClauseItDoesNotKnow(t *testing.T) {
	both := liveFrame("PETG", 239.9, 240, 23.4, 60)

	noBed := both
	noBed.Panel.Bed = Degrees{}

	noNozzle := both
	noNozzle.Panel.Nozzle = Degrees{}

	neither := both
	neither.Panel.Nozzle, neither.Panel.Bed = Degrees{}, Degrees{}

	off := liveFrame("PETG", 0, 0, 0, 0)

	cases := []struct {
		name  string
		frame Frame
		want  string
	}{
		{"a bed the machine has not reported", noBed, "BUSY · nozzle 240/240 °C"},
		{"a nozzle the machine has not reported", noNozzle, "BUSY · bed 23/60 °C"},
		{"neither heater reported", neither, "BUSY"},
		{"both heaters off and reported", off, "BUSY · nozzle 0/0 °C · bed 0/0 °C"},
	}

	for _, one := range cases {
		if got := one.frame.LiveLine("BUSY"); got != one.want {
			t.Errorf("%s: the line is %q, want %q", one.name, got, one.want)
		}
	}
}

// TestTheLiveLineSaysNothingAboutFilamentWhenItCannotKnow is the trap, written out: an empty
// `material` means "the machine did not report a spool", and on an idle, finished or unreachable
// machine that is silence rather than an empty head.
func TestTheLiveLineSaysNothingAboutFilamentWhenItCannotKnow(t *testing.T) {
	frame := liveFrame("", 23.4, 0, 23.4, 0)

	for _, state := range []string{"IDLE", "READY", "FINISHED", "STOPPED", "ATTENTION", "idle", ""} {
		got := frame.LiveLine(state)

		if got != "" && strings.Contains(strings.ToLower(got), "filament") {
			t.Errorf("an %q machine with no reported spool said %q", state, got)
		}
	}

	// And the two states in which the machine would have spoken: the sentence is there.
	for _, state := range []string{"BUSY", "PRINTING", "printing"} {
		if got, want := frame.LiveLine(state), strings.ToUpper(state)+" · nozzle 23/0 °C · bed 23/0 °C · no filament loaded"; got != want {
			t.Errorf("a %s machine with no reported spool said %q, want %q", state, got, want)
		}
	}
}

// TestTheLiveLineIsTheLineTheOperatorAskedFor pins the operator's own example: today's measured
// values on a busy machine with no spool, 239.9 degrees of nozzle and 23.4 of bed, and the exact
// sentence he wrote in the request.
func TestTheLiveLineIsTheLineTheOperatorAskedFor(t *testing.T) {
	got := liveFrame("", 239.9, 240, 23.4, 0).LiveLine("BUSY")
	want := "BUSY · nozzle 240/240 °C · bed 23/0 °C · no filament loaded"

	if got != want {
		t.Fatalf("the line is %q, want %q", got, want)
	}
}

// TestTheLiveLineNeedsAState is the one clause that is never dropped and never guessed: no state,
// no line, and no leading separator either.
func TestTheLiveLineNeedsAState(t *testing.T) {
	frame := liveFrame("PETG", 239.9, 240, 23.4, 0)

	for _, state := range []string{"", "   ", "\t"} {
		if got := frame.LiveLine(state); got != "" {
			t.Errorf("a printer with state %q drew the line %q", state, got)
		}
	}
}
