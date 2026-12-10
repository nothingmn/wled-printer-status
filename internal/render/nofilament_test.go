// The panel's `NO FILAMENT`: the case the operator actually hit, and the two ways it could be wrong.
//
//  1. **A busy machine with no spool.** The printer has taken a job, reports BUSY, has no
//     `/job/progress` path at all — so the frame is `progress-unknown`, the one 0.11.0 deliberately
//     left alone — reports no material and holds its nozzle at target. The panel says the two lines
//     and stops saying the print's name.
//  2. **An idle machine.** It also reports no material, and a printer reports a spool only while a
//     job runs: the panel must keep the picture it has. This is the assertion that stops the
//     sentence appearing on every machine in the room.
//
// And the precedence it sits in: a material mismatch still wins over it, and a dialog never reaches
// it at all (render.ReasonDialog is answered before any progress reason).
package render

import (
	"slices"
	"strings"
	"testing"
)

// noSpoolFrame is the operator's state: BUSY, no progress path, no material, nozzle at target, and a
// job on the bed.
func noSpoolFrame(reason Reason, name string) Frame {
	return Frame{
		Colour:  ColourBusy,
		Total:   16384,
		Percent: noPercent,
		Name:    name,
		Reason:  reason,
		Panel: PanelFacts{
			RemainingSeconds: noPercent,
			PrintingSeconds:  noPercent,
			Nozzle:           Degrees{Now: 240, Target: 240, Reported: true},
			Bed:              Degrees{Now: 23.4, Target: 0, Reported: true},
			Printer:          "Kevin",
		},
	}
}

// TestThePanelSaysNoFilamentOnABusyMachine is the report: a BUSY printer with no `/job/progress`
// path and no material, which is the progress-unknown frame 0.11.0 left alone.
func TestThePanelSaysNoFilamentOnABusyMachine(t *testing.T) {
	for _, reason := range []Reason{ReasonProgressUnknown, ReasonStarting} {
		lines, ok := noSpoolFrame(reason, waitingFile).Waiting()
		if !ok {
			t.Fatalf("a busy machine with no spool on a %q frame said nothing", reason)
		}

		want := []string{"NO FILAMENT", "LOAD IT TO START"}
		if !slices.Equal(lines, want) {
			t.Fatalf("a %q frame says %q, want %q", reason, lines, want)
		}
	}
}

// TestThePanelSaysOnlyTheFactWhenNoJobIsWaiting: the second line is an instruction to load a spool
// to start something, so a busy machine with no job on its bed gets the fact and not the
// instruction.
func TestThePanelSaysOnlyTheFactWhenNoJobIsWaiting(t *testing.T) {
	lines, ok := noSpoolFrame(ReasonProgressUnknown, "").Waiting()
	if !ok {
		t.Fatal("a busy machine with no spool and no job name said nothing")
	}

	if want := []string{"NO FILAMENT"}; !slices.Equal(lines, want) {
		t.Fatalf("the panel says %q, want %q", lines, want)
	}
}

// TestThePanelStaysQuietAboutFilamentOnAnIdleMachine is the trap: an idle or finished printer reports
// no material because it reports none unless a job is running.
func TestThePanelStaysQuietAboutFilamentOnAnIdleMachine(t *testing.T) {
	for _, reason := range []Reason{ReasonNoLiveJob, ReasonDisconnected, ReasonStale, ReasonUnknownState, ReasonDialog} {
		frame := noSpoolFrame(reason, waitingFile)

		if lines, ok := frame.Waiting(); ok {
			t.Errorf("a %q frame said %q about a machine that reports no spool when idle", reason, lines)
		}
	}
}

// TestAMismatchOutranksNoFilament keeps the precedence chain: a spool this build can name against a
// file that names another is the more useful sentence, and it is said instead.
func TestAMismatchOutranksNoFilament(t *testing.T) {
	frame := noSpoolFrame(ReasonProgressUnknown, waitingFile)
	frame.Panel.Material = "FLEX"

	lines, ok := frame.Waiting()
	if !ok {
		t.Fatal("a FLEX spool against a PETG file said nothing")
	}

	if want := []string{"FLEX LOADED", "FILE SAYS PETG"}; !slices.Equal(lines, want) {
		t.Fatalf("the panel says %q, want %q", lines, want)
	}
}

// TestHeatingIsNotSaidOverAnEmptyHead: with no spool the machine is not heating towards a print it
// cannot start, so the temperature is not the thing on the panel.
func TestHeatingIsNotSaidOverAnEmptyHead(t *testing.T) {
	frame := noSpoolFrame(ReasonStarting, waitingFile)
	frame.Panel.Nozzle = Degrees{Now: 177.3, Target: 240, Reported: true}

	lines, _ := frame.Waiting()
	for _, line := range lines {
		if strings.Contains(line, "HEATING") || strings.HasPrefix(line, "FOR ") {
			t.Fatalf("an empty head was reported as heating: %q", lines)
		}
	}
}
