// The pre-print statement's words, and the parse behind them.
//
// Four questions, and each is a way this could be wrong:
//
//  1. **The live case.** A `BUSY` printer at 0 % with `FLEX` loaded and a file that says `PETG` says
//     the two lines, and they are those two lines: the operator has to be able to read the panel and
//     know what the machine is about to do with the wrong filament.
//  2. **A material that matches.** No mismatch is claimed; the heating line stands in its place, and
//     at temperature the panel says nothing at all — today's picture.
//  3. **The parse.** A `-CF` suffix and a lower-case name, and a name with no material token in it.
//  4. **The budget.** Both lines fit the panel's 42 columns, pinned as a test so that a longer
//     sentence fails here rather than on the wall.
package render

import (
	"slices"
	"testing"
)

// waitingFile is the operator's own job: the file name the machine reported while he was changing
// filament, verbatim.
const waitingFile = "L50_sealFlashlight_1_0.4n_0.2mm_PETG_MK4IS_8m.gcode"

// waitingFrame is the frame that file and a printer with a spool in it decide: a job taken and not
// started, the loaded material, and the nozzle climbing to it.
func waitingFrame(loaded string, nozzleNow, nozzleTarget float64, name string) Frame {
	return Frame{
		Colour:  ColourIdle,
		Total:   16384,
		Percent: 0,
		Name:    name,
		Reason:  ReasonStarting,
		Panel: PanelFacts{
			RemainingSeconds: noPercent,
			PrintingSeconds:  noPercent,
			Nozzle:           Degrees{Now: nozzleNow, Target: nozzleTarget, Reported: true},
			Material:         loaded,
			Printer:          "Kevin",
		},
	}
}

// TestThePanelNamesTheMismatchWhileThePrinterWaits is the operator's own change, and the whole of
// what this release is for: FLEX in the head, PETG in the file name, the nozzle climbing, and the
// panel saying which is which in plain words rather than the print's name.
func TestThePanelNamesTheMismatchWhileThePrinterWaits(t *testing.T) {
	lines, ok := waitingFrame("FLEX", 177.3, 240, waitingFile).Waiting()
	if !ok {
		t.Fatal("a FLEX spool against a file that says PETG was not mentioned at all")
	}

	want := []string{"FLEX LOADED", "FILE SAYS PETG"}
	if !slices.Equal(lines, want) {
		t.Fatalf("the panel says %q, want %q", lines, want)
	}
}

// TestAMatchingMaterialSaysWhatItIsHeatingTo is the case a person sees far more often than a
// mismatch: the right spool, and a machine that has not got there yet. No mismatch line — the two
// materials agree — and the heating line in its place.
func TestAMatchingMaterialSaysWhatItIsHeatingTo(t *testing.T) {
	lines, ok := waitingFrame("PETG", 177.3, 240, waitingFile).Waiting()
	if !ok {
		t.Fatal("a printer heating to 240 for a PETG file said nothing")
	}

	want := []string{"HEATING TO 240", "FOR PETG"}
	if !slices.Equal(lines, want) {
		t.Fatalf("the panel says %q, want %q", lines, want)
	}

	// At temperature, and still not printing: today's picture, unchanged. The panel has one amber
	// and the print's name, and this release adds nothing to it.
	if lines, ok := waitingFrame("PETG", 240, 240, waitingFile).Waiting(); ok {
		t.Fatalf("a printer at its target said %q", lines)
	}

	// And a print that is printing keeps its own picture whatever the material says: this is the
	// waiting phase and nothing else.
	printing := waitingFrame("FLEX", 177.3, 240, waitingFile)
	printing.Reason, printing.Percent = ReasonProgress, 41
	if lines, ok := printing.Waiting(); ok {
		t.Fatalf("a printing job with a mismatched spool said %q", lines)
	}
}

// TestTheFilesMaterialIsReadOutOfTheSlicersOwnParts pins the parse on its edges: a lower-case name,
// a `-CF` suffix that is part of the material and not a different one, and a name that carries no
// material this build recognises.
func TestTheFilesMaterialIsReadOutOfTheSlicersOwnParts(t *testing.T) {
	cases := []struct {
		name string
		want string
		ok   bool
	}{
		{"L50_sealFlashlight_1_0.4n_0.2mm_PETG_MK4IS_8m.gcode", "PETG", true},
		{"l50_part_1_0.4n_0.2mm_petg_mk4is_8m.gcode", "PETG", true},
		{"part_1_0.4n_0.2mm_PETG-CF_MK4IS_8m.gcode", "PETG-CF", true},
		{"part_1_0.4n_0.2mm_PACF_MK4IS_8m.gcode", "PACF", true},
		{"part_1_0.4n_0.2mm_ASA-CF_MK4IS_8m.gcode", "ASA-CF", true},
		{"part_1_0.25mm_PA_MK4IS_2h.gcode", "PA", true},
		// No layer height at all: a name, not a slicer's record.
		{"PETG_box.gcode", "", false},
		{"my_ABS_part.3mf", "", false},
		// A layer height with something that is not a material after it: refused rather than
		// reading a later part and inventing the format.
		{"part_1_0.4n_0.2mm_whatever_PETG_MK4IS.gcode", "", false},
		{"", "", false},
		{"sealFlashlight.gcode", "", false},
	}

	for _, one := range cases {
		got, ok := fileMaterial(one.name)
		if got != one.want || ok != one.ok {
			t.Errorf("fileMaterial(%q) is %q, %v; want %q, %v", one.name, got, ok, one.want, one.ok)
		}
	}

	// A `-CF` spool against a file that names the plain material is **not** a mismatch: the
	// suffix is part of the name of the material, not a different material.
	if lines, ok := waitingFrame("PETG-CF", 250, 250, waitingFile).Waiting(); ok {
		t.Fatalf("a PETG-CF spool on a PETG file was called a mismatch: %q", lines)
	}

	// And a file whose material cannot be read claims nothing — not a mismatch, and nothing about
	// the material at all. The heating line stands alone, because the machine's own number is still
	// true.
	lines, ok := waitingFrame("FLEX", 177.3, 240, "sealFlashlight.gcode").Waiting()
	if want := []string{"HEATING TO 240", "FOR FLEX"}; !ok || !slices.Equal(lines, want) {
		t.Fatalf("an unreadable file name said %q, %v; want %q", lines, ok, want)
	}

	// A printer that has said nothing about what is loaded cannot be compared with anything, and
	// the panel must not invent a side of the comparison. 0.11.0 said nothing at all here; 0.12.0
	// says the one thing that is true — there is no spool in the head — because that is the case
	// the operator hit and asked for (render/nofilament_test.go carries it).
	silent := waitingFrame("", 177.3, 240, waitingFile)
	silent.Panel.Nozzle = Degrees{}
	if lines, ok := silent.Waiting(); !ok || !slices.Equal(lines, []string{"NO FILAMENT", "LOAD IT TO START"}) {
		t.Fatalf("a printer that reported no material said %q, %v; want the no-filament pair", lines, ok)
	}
}

// TestTheWaitingStatementFitsThePanel is the budget, and it is written so that a longer sentence
// fails here rather than on the wall: every line either statement can produce is at most 42
// characters — the panel's own width at the scale these lines are set in (a glyph is five columns
// and one of gap, so 42 characters are 251 of 256) — and there are never more than two of them.
//
// It walks the statements this build can write, including a long material name, rather than pinning
// the one pair of strings above, because the sentence somebody edits next is the one this has to
// catch.
func TestTheWaitingStatementFitsThePanel(t *testing.T) {
	frames := []Frame{
		waitingFrame("FLEX", 177.3, 240, waitingFile),
		waitingFrame("PETG", 177.3, 240, waitingFile),
		waitingFrame("PETG-CF", 20, 250, "part_1_0.4n_0.2mm_ASA-CF_MK4IS_8m.gcode"),
		waitingFrame("PCTG", 20, 240, waitingFile),
		waitingFrame("FLEX", 60, 60, waitingFile),
	}

	for _, frame := range frames {
		lines, ok := frame.Waiting()
		if !ok {
			continue
		}

		if len(lines) > waitingLines {
			t.Fatalf("%d lines is more than a panel holds", len(lines))
		}

		for _, line := range lines {
			if count := len([]rune(line)); count > waitingColumns {
				t.Errorf("%q is %d characters and the panel holds %d", line, count, waitingColumns)
			}
		}
	}

	// And the two phrases themselves are inside the budget with room for the longest material this
	// build knows, which is what makes the refusal above nearly unreachable rather than a wall.
	for _, material := range waitingMaterials {
		for _, word := range []string{material + waitingLoadedSuffix, waitingFilePrefix + material,
			waitingHeatingTo + wholeDegrees(240), waitingForPrefix + material} {
			if len([]rune(word)) > waitingColumns {
				t.Errorf("the phrase %q is longer than the panel holds", word)
			}
		}
	}
}
