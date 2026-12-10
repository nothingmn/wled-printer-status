// The pre-print statement as the panel draws it: the pixels, on the operator's own geometry, and the
// dialog that still outranks it.
//
// The renderer's tests pin the words; these pin that the words reach the light. Three questions:
//
//  1. **A mismatched spool is drawn, where the digits and the name would have been**, as two lines of
//     the panel's own size — and the pixels are the pixels of those two lines, not a clipped or
//     re-wrapped version of them.
//  2. **The words are inside the panel's budget**, measured by the same `fitsWidth` the dialog's wrap
//     is measured by, so a sentence that grows past 42 characters fails here.
//  3. **A dialog still wins.** A machine asking for a person is the one thing on the wall, and this
//     release does not get to put a temperature beside it.
package main

import (
	"slices"
	"testing"

	"github.com/nothingmn/wled-printer-status/internal/render"
	"github.com/nothingmn/wled-printer-status/internal/wled"
)

// waitingFile is the operator's own job, as the machine reported it during his filament change.
const waitingFile = "L50_sealFlashlight_1_0.4n_0.2mm_PETG_MK4IS_8m.gcode"

// waitingLive is the frame the printer decided while he changed filament: a job taken at 0 %, the
// waiting amber, FLEX in the head and the nozzle climbing to 240.
func waitingLive(loaded string, nozzleNow float64) render.Frame {
	return render.Frame{
		Colour:  render.ColourIdle,
		Total:   16384,
		Percent: 0,
		Name:    waitingFile,
		Reason:  render.ReasonStarting,
		Panel: render.PanelFacts{
			RemainingSeconds: -1,
			PrintingSeconds:  -1,
			Nozzle:           render.Degrees{Now: nozzleNow, Target: 240, Reported: true},
			Bed:              render.Degrees{Now: 60.2, Target: 60, Reported: true},
			Material:         loaded,
		},
	}
}

// waitingPixels is the picture two lines of the waiting statement draw: each centred on its own row
// across the panel's width, the pair centred as a block in the rows the picture's own row would have
// had, in the frame's colour.
//
// It is written out here rather than read back out of the composed picture on purpose: a test that
// asked the painter what it drew and then agreed with it would pass on a blank panel. The budget
// checks are here too, because this is where the text meets the panel: `fitsWidth` is the dialog's
// own measurement, and 42 characters is the width that measurement allows at this scale.
func waitingPixels(t *testing.T, lines []string) []int {
	t.Helper()

	bands := bandsOf(t, defaultLayout())
	top := bands.textTop + (bands.primaryRows-stackHeight(len(lines)))/2

	lit := make([]int, 0, len(lines)*livePanel.width*panelLineRows)

	for offset, line := range lines {
		if !fitsWidth(line, livePanel.width) {
			t.Fatalf("%q does not fit a %d-column panel at the scale these lines are set in", line, livePanel.width)
		}

		if count := len([]rune(line)); count > 42 {
			t.Fatalf("%q is %d characters, and the panel's budget is 42", line, count)
		}

		stamped, err := stampCentred(livePanel.width, line, panelLineScale, top+offset*(panelLineRows+panelLineGap))
		if err != nil {
			t.Fatalf("%q was not stamped: %v", line, err)
		}

		lit = append(lit, stamped...)
	}

	slices.Sort(lit)

	return slices.Compact(lit)
}

// litIndices is every lit pixel of one composed picture, as indices into the panel, ascending. A pixel
// is lit when it is not the panel's own background — which is also what an unfilled bar is painted,
// so a print at 0 % contributes nothing here.
func litIndices(picture []wled.RGB) []int {
	lit := make([]int, 0, len(picture))

	for index, pixel := range picture {
		if pixel != finishedWordBackground {
			lit = append(lit, index)
		}
	}

	return lit
}

// waitingRows is every row one set of pixel indices touches, in order and without repeats.
func waitingRows(indices []int) []int {
	seen := make(map[int]bool, len(indices))
	rows := make([]int, 0, len(indices))

	for _, index := range indices {
		row := index / livePanel.width
		if seen[row] {
			continue
		}

		seen[row] = true
		rows = append(rows, row)
	}

	return rows
}

// TestAMismatchedSpoolIsDrawnOnThePanel is the operator's change, at the light: the two lines, the
// panel's own size, in place of the percentage and the print's name.
func TestAMismatchedSpoolIsDrawnOnThePanel(t *testing.T) {
	frame := waitingLive("FLEX", 177.3)

	lines, ok := frame.Waiting()
	if !ok {
		t.Fatal("the frame the printer decided during a filament change says nothing is being waited on")
	}

	if want := []string{"FLEX LOADED", "FILE SAYS PETG"}; !slices.Equal(lines, want) {
		t.Fatalf("the panel says %q, want %q", lines, want)
	}

	want := waitingPixels(t, lines)
	got := litIndices(drawWith(t, defaultLayout(), frame))

	if !slices.Equal(got, want) {
		t.Fatalf("the panel lit %d pixels and those two lines are %d; the difference starts at %v",
			len(got), len(want), waitingDifference(got, want))
	}

	// Two lines of seven rows with a blank row between them, and nothing else on the panel.
	rows := waitingRows(got)
	if len(rows) != 2*panelLineRows+panelLineGap-1 {
		t.Fatalf("the statement touches %d rows, want %d", len(rows), 2*panelLineRows+panelLineGap-1)
	}
}

// TestAMatchingSpoolKeepsThePictureItHad is the other side of the same rule: when the two materials
// agree and the nozzle is at its target, the panel draws exactly the picture it drew before this
// release existed — the percentage and the name — and the statement changes nothing.
func TestAMatchingSpoolKeepsThePictureItHad(t *testing.T) {
	frame := waitingLive("PETG", 240)

	if lines, ok := frame.Waiting(); ok {
		t.Fatalf("a PETG spool on a PETG file, at temperature, still said %q", lines)
	}

	// The spool stays on the quiet frame, and that is 0.12.0's doing: a frame whose facts are all
	// empty reports no material at all, and a busy machine reporting no material now says
	// NO FILAMENT (render/nofilament_test.go). The rule this line guards is still the same one —
	// with the spool in the head and the heater at its target, the panel draws the picture it always
	// drew — so the material is kept and only the readings around it are dropped.
	quiet := frame
	quiet.Panel = render.NoPanelFacts()
	quiet.Panel.Material = "PETG"

	if !slices.Equal(drawWith(t, defaultLayout(), frame), drawWith(t, defaultLayout(), quiet)) {
		t.Fatal("a matching spool drew a different picture from the one the layout draws without its facts")
	}

	// One degree short of the target it says what it is heating to, on the panel.
	heating := waitingLive("PETG", 239)
	lines, ok := heating.Waiting()
	if !ok || !slices.Equal(lines, []string{"HEATING TO 240", "FOR PETG"}) {
		t.Fatalf("a nozzle below its target said %q, %v", lines, ok)
	}

	if !slices.Equal(litIndices(drawWith(t, defaultLayout(), heating)), waitingPixels(t, lines)) {
		t.Fatal("the heating lines were not the picture the panel drew")
	}
}

// TestADialogOutranksWhatThePrinterIsWaitingOn is entry 37's rule kept where the new lines could have
// broken it: while the machine is asking for a person the panel is the dialog's, and no material or
// temperature line appears beside it.
func TestADialogOutranksWhatThePrinterIsWaitingOn(t *testing.T) {
	waiting := waitingLive("FLEX", 177.3)

	opened := waiting
	opened.Reason = render.ReasonDialog
	opened.Colour = render.ColourError
	opened.Dialog = render.Dialog{Open: true, Code: "13805"}

	drawn := drawWith(t, defaultLayout(), opened)

	// The same dialog on a frame with nothing being waited on draws the same picture: the waiting
	// facts neither add to it nor change it.
	plain := opened
	plain.Panel = render.NoPanelFacts()
	plain.Name = ""

	if !slices.Equal(drawn, drawWith(t, defaultLayout(), plain)) {
		t.Fatal("a dialog drawn over a waiting printer is a different picture from the same dialog alone")
	}

	// And it is not the waiting picture, which is what this test exists to catch.
	if slices.Equal(drawn, drawWith(t, defaultLayout(), waiting)) {
		t.Fatal("a dialog open during the waiting phase was drawn as the waiting statement")
	}

	// Something of the dialog's is on the wall: the heading, the number, or this module's sentence for
	// an 8xx filament fault.
	if len(litIndices(drawn)) == 0 {
		t.Fatal("the dialog drew nothing at all")
	}
}

// waitingDifference is where two ascending index lists part company, as the tail of the first from that
// point, so that a mismatch of two lines reports something a person can read rather than a count.
func waitingDifference(a, b []int) []int {
	for index := range a {
		if index >= len(b) || a[index] != b[index] {
			return a[index:]
		}
	}

	if len(b) > len(a) {
		return b[len(a):]
	}

	return nil
}
