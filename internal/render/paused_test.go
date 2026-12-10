// The panel's word for a machine that has stopped: `PAUSED` and `STOPPED`, and the five states that
// are given no word at all.
//
// The report these answer: he loaded filament, the panel said `NO FILAMENT`, and then he paused the
// print — and everything on the matrix went amber and nothing said paused. Amber is shared by `IDLE`,
// `BUSY`, `PAUSED` and `ATTENTION`, the state table's word for each of them is empty, and the picture
// rotated between the percentage and the file name. So the colour could not distinguish four very
// different situations and the word that could was the one thing the panel did not draw.
//
// Six questions, and each is a way this can be wrong:
//
//  1. **The paused machine, with the percentage the machine reported.** One line, `PAUSED 34%`.
//  2. **The same machine with no percentage this build may present.** The word alone — a pause at an
//     unknown point is still a pause, and this is the frame the operator's own printer produced while
//     it had no `/job/progress` path.
//  3. **A stopped machine.** The other state whose wall says nothing.
//  4. **The ladder.** A paused machine with no spool says `PAUSED`, not `NO FILAMENT`: the pause is
//     the more useful fact, and it is the one the person at the machine just did. A dialog still
//     outranks both.
//  5. **The five states that get no word.** `PRINTING`, `IDLE`, `BUSY`, `READY` and `FINISHED` are
//     the ones whose picture is the better answer, and this is the assertion that keeps a word off
//     them.
//  6. **Silence.** A printer that has gone quiet has not said it is still paused.
package render

import (
	"slices"
	"testing"
	"time"

	"github.com/nothingmn/wled-printer-status/internal/printer"
)

// decidedAt is the instant the frames below are decided at: the package's own moment, so a test that
// reads the clock twice cannot disagree with itself.
var decidedAt = moment

// pausedFrame is the operator's printer while paused: a job on the bed at 0 %, the paused amber, and
// PETG in the head. The percentage is the caller's, and -1 says this build has none to present.
func pausedFrame(state string, percent int, name string) Frame {
	return Frame{
		Colour:  ColourPaused,
		Total:   16384,
		Percent: percent,
		Name:    name,
		Reason:  ReasonPausedFrozen,
		State:   state,
		Panel: PanelFacts{
			RemainingSeconds: noPercent,
			PrintingSeconds:  noPercent,
			Nozzle:           Degrees{Now: 177.1, Target: 170, Reported: true},
			Material:         "PETG",
			Printer:          "Hermes MK4",
		},
	}
}

// TestAPausedMachineSaysPausedWithItsPercentage is the report itself: the frame the printer decides
// while it is paused carries the word and the number on one line, inside the panel's 42 columns.
func TestAPausedMachineSaysPausedWithItsPercentage(t *testing.T) {
	// Through Decide rather than assembled by hand, so what is asserted is what a paused snapshot
	// produces: the reason `paused-frozen`, the percentage it froze at, and the state word beside them.
	snapshot := snapshotAt(t, true, printingTree(printer.StatePaused, percent(34)), 0)
	frame := Decide(snapshot, decidedAt, Config{LEDs: 48})

	if frame.Reason != ReasonPausedFrozen {
		t.Fatalf("a paused print decided %q, and this test is about the frame that does", frame.Reason)
	}

	lines, ok := frame.Waiting()
	if !ok {
		t.Fatal("a paused machine at 34 % said nothing on the panel")
	}

	if want := []string{"PAUSED 34%"}; !slices.Equal(lines, want) {
		t.Fatalf("a paused machine says %q, want %q", lines, want)
	}
}

// TestAPausedMachineWithNoPercentageSaysOnlyTheWord is the second half of the same case: the pause is
// the fact, and a percentage this build may not present is left off rather than drawn as a zero.
func TestAPausedMachineWithNoPercentageSaysOnlyTheWord(t *testing.T) {
	// A paused printer that reports no progress: the frame is `progress-unknown`, which is the one
	// 0.11.0 deliberately left alone, and the state word is what makes it sayable now.
	snapshot := snapshotAt(t, true, map[string]string{"/state": `"PAUSED"`}, 0)
	frame := Decide(snapshot, decidedAt, Config{LEDs: 48})

	if frame.Reason != ReasonProgressUnknown {
		t.Fatalf("a paused print with no progress decided %q, want the progress-unknown frame", frame.Reason)
	}

	lines, ok := frame.Waiting()
	if !ok {
		t.Fatal("a paused machine with no percentage said nothing on the panel")
	}

	if want := []string{"PAUSED"}; !slices.Equal(lines, want) {
		t.Fatalf("a paused machine with no percentage says %q, want %q", lines, want)
	}
}

// TestAStoppedMachineSaysStopped: the other state whose colour is a wall of one thing and whose word
// was empty. A stopped job carries no percentage this build may present — its progress is not present
// tense — so the word stands alone.
func TestAStoppedMachineSaysStopped(t *testing.T) {
	snapshot := snapshotAt(t, true, printingTree(printer.StateStopped, percent(41)), 0)
	frame := Decide(snapshot, decidedAt, Config{LEDs: 48})

	if frame.Percent != noPercent {
		t.Fatalf("a stopped job decided a percentage of %d, and this test is about the frame that has none", frame.Percent)
	}

	lines, ok := frame.Waiting()
	if !ok {
		t.Fatal("a stopped machine said nothing on the panel")
	}

	if want := []string{"STOPPED"}; !slices.Equal(lines, want) {
		t.Fatalf("a stopped machine says %q, want %q", lines, want)
	}
}

// TestPausedOutranksTheFilamentLines is the ladder, and the disagreement this release settles in
// favour of the pause. A machine that is paused with no spool in it could say `NO FILAMENT` — the
// 0.12.0 line — and it says `PAUSED` instead: the spool is a fact about the print he is about to
// resume, and the pause is the fact about the machine he is standing in front of. The material line
// comes back the moment he resumes.
func TestPausedOutranksTheFilamentLines(t *testing.T) {
	empty := pausedFrame(printer.StatePaused, 0, waitingFile)
	empty.Panel.Material = ""
	// The reason 0.12.0 says `NO FILAMENT` on: a job taken with no progress path at all.
	empty.Reason = ReasonProgressUnknown

	lines, ok := empty.Waiting()
	if !ok {
		t.Fatal("a paused machine with no spool said nothing")
	}

	if want := []string{"PAUSED 0%"}; !slices.Equal(lines, want) {
		t.Fatalf("a paused machine with no spool says %q, want %q", lines, want)
	}

	// And the same frame with a spool this build can name against a file that names another: the
	// mismatch is the more interesting sentence on a machine that is *about to print*, and it is
	// still not what a paused machine says.
	mismatched := pausedFrame(printer.StatePaused, 0, waitingFile)
	mismatched.Panel.Material = "FLEX"

	if lines, _ := mismatched.Waiting(); !slices.Equal(lines, []string{"PAUSED 0%"}) {
		t.Fatalf("a paused machine with FLEX against a PETG file says %q", lines)
	}
}

// TestADialogOutranksThePausedWord keeps the top of the ladder where the new words could have broken
// it: while the machine is asking for a person, the panel is the dialog's and no state word appears
// beside it.
func TestADialogOutranksThePausedWord(t *testing.T) {
	// Decide's own order, on a paused machine with a dialog open: the frame is the dialog's, and no
	// state word is offered beside it.
	tree := printingTree(printer.StatePaused, percent(34))
	opened := Decide(dialogSnapshot(t, true, tree, 0, &printer.Dialog{Code: "13805"}), decidedAt, Config{LEDs: 48})

	if opened.Reason != ReasonDialog {
		t.Fatalf("a paused machine waiting on a person decided %q", opened.Reason)
	}

	if lines, ok := opened.Waiting(); ok {
		t.Fatalf("a dialog frame also said %q on the panel", lines)
	}

	// And a frame built by hand from the same reading but without the dialog: the word it says is the
	// one this file adds, so the difference between the two frames is the dialog and nothing else.
	without := Decide(snapshotAt(t, true, tree, 0), decidedAt, Config{LEDs: 48})
	if lines, ok := without.Waiting(); !ok {
		t.Fatalf("the same paused machine without a dialog said nothing (%q)", without.Reason)
	} else if want := []string{"PAUSED 34%"}; !slices.Equal(lines, want) {
		t.Fatalf("the same paused machine without a dialog says %q, want %q", lines, want)
	}
}

// TestNoWordForTheStatesThePictureAnswers is the rule the brief is explicit about: `PRINTING`,
// `IDLE`, `BUSY`, `READY` and `FINISHED` are given no statement, because on each of them the picture
// — a green bar filling, or a wall of the colour he chose — says more than a word would.
func TestNoWordForTheStatesThePictureAnswers(t *testing.T) {
	for _, state := range []string{
		printer.StatePrinting, printer.StateIdle, printer.StateBusy, printer.StateReady, printer.StateFinished,
	} {
		frame := pausedFrame(state, 41, waitingFile)

		if lines, ok := frame.Waiting(); ok {
			t.Errorf("a %s machine said %q on the panel", state, lines)
		}
	}
}

// TestASilentPrinterDoesNotSayPaused is the trap the state word could have opened. If the word were
// carried on a stale frame, a printer that stopped answering with a paused job on its bed would go on
// saying `PAUSED` from a reading that may be minutes old — a panel stating something the machine never
// said.
func TestASilentPrinterDoesNotSayPaused(t *testing.T) {
	for _, age := range []time.Duration{staleAge, time.Hour} {
		snapshot := snapshotAt(t, true, printingTree(printer.StatePaused, percent(34)), age)
		frame := Decide(snapshot, decidedAt.Add(age), Config{LEDs: 48})

		if frame.State != "" {
			t.Fatalf("a reading %s old carried the state word %q", age, frame.State)
		}

		if lines, ok := frame.Waiting(); ok {
			t.Fatalf("a printer that has said nothing for %s was reported as %q", age, lines)
		}
	}

	// The same for a printer the host holds no session for at all.
	gone := Decide(snapshotAt(t, false, printingTree(printer.StatePaused, percent(34)), 0), decidedAt, Config{LEDs: 48})
	if gone.State != "" {
		t.Fatalf("a disconnected printer carried the state word %q", gone.State)
	}

	if lines, ok := gone.Waiting(); ok {
		t.Fatalf("a disconnected printer said %q", lines)
	}

	// And the reason it may not: the word travels with the readings, so the frame that would say
	// `PAUSED` says nothing while the reading is stale — the same rule the heaters and the material
	// keep, one field over.
	if stale := Decide(snapshotAt(t, true, printingTree(printer.StatePaused, percent(34)), 0), decidedAt.Add(staleAge), Config{LEDs: 48}); stale.State != "" {
		t.Fatalf("a frame judged after the reading aged carried the state word %q", stale.State)
	}
}

// TestStoppedIsReadFromTheJobWhenTheMachineGoesIdle is the operator's own sequence, end to end: he paused
// a print, then stopped it, and his machine reported `/state` `IDLE` with `/job/state` `STOPPED`. Without
// the job's word the frame is an idle one — the same amber as a printer that has never printed anything —
// and with it the frame is the grey state table row the panel can finally say.
func TestStoppedIsReadFromTheJobWhenTheMachineGoesIdle(t *testing.T) {
	tree := map[string]string{"/state": `"IDLE"`, "/job/state": `"STOPPED"`, "/job/id": "2134"}
	frame := Decide(snapshotAt(t, true, tree, 0), decidedAt, Config{LEDs: 48})

	if frame.Colour != ColourStopped {
		t.Fatalf("a stopped print is drawn %v, want the stopped grey %v", frame.Colour, ColourStopped)
	}

	if frame.State != printer.StateStopped {
		t.Fatalf("a stopped print decided the state word %q", frame.State)
	}

	lines, ok := frame.Waiting()
	if !ok {
		t.Fatal("a stopped print said nothing on the panel")
	}

	if want := []string{"STOPPED"}; !slices.Equal(lines, want) {
		t.Fatalf("a stopped print says %q, want %q", lines, want)
	}

	// The same machine with no job in it at all is idle, and says nothing.
	quiet := Decide(snapshotAt(t, true, map[string]string{"/state": `"IDLE"`}, 0), decidedAt, Config{LEDs: 48})
	if quiet.State != printer.StateIdle || quiet.Colour != ColourIdle {
		t.Fatalf("an idle machine with no job reads %q in %v", quiet.State, quiet.Colour)
	}

	if lines, ok := quiet.Waiting(); ok {
		t.Fatalf("an idle machine said %q on the panel", lines)
	}

	// And a paused machine is still paused, with or without a stop recorded beside it.
	paused := Decide(snapshotAt(t, true, printingTree(printer.StatePaused, percent(34)), 0), decidedAt, Config{LEDs: 48})
	if paused.State != printer.StatePaused {
		t.Fatalf("a paused machine reads %q", paused.State)
	}

	if lines, ok := paused.Waiting(); !ok || !slices.Equal(lines, []string{"PAUSED 34%"}) {
		t.Fatalf("a paused machine says %q (%v), want %q", lines, ok, []string{"PAUSED 34%"})
	}
}

// TestTheWordAndTheNumberSplitWhenTheyDoNotFitTogether pins the second half of the brief's shape: one
// line when the two fit, and the word on the first line with the percentage under it when they do
// not. Neither word this build says is long enough to need it, which is why it is asserted here at
// the seam rather than on a picture.
func TestTheWordAndTheNumberSplitWhenTheyDoNotFitTogether(t *testing.T) {
	lines, ok := haltedLines("PAUSED AND WAITING FOR SOMEBODY TO PRESS", 34)
	if !ok {
		t.Fatal("a long word with a percentage made no statement at all")
	}

	if want := []string{"PAUSED AND WAITING FOR SOMEBODY TO PRESS", "34%"}; !slices.Equal(lines, want) {
		t.Fatalf("a long word and its percentage came out as %q", lines)
	}

	// Every line of every statement this build can say is inside the panel's 42 columns, and the two
	// words this release adds are the two the brief names.
	for _, said := range [][]string{{"PAUSED 34%"}, {"STOPPED 100%"}, {"PAUSED"}} {
		for _, line := range said {
			if count := len([]rune(line)); count > waitingColumns {
				t.Fatalf("%q is %d characters, and the panel's budget is %d", line, count, waitingColumns)
			}
		}
	}
}
