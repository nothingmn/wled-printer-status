// The dialog: one printer's error code, on the light and — on a panel — in words.
//
// Five questions, and each of them is a thing a person would see on the wall if it were wrong:
//
//  1. **A code we know colours the light red and says what is wrong.** A strip is the error red and
//     nothing filled; a panel is the error red with the sentence on it, and nothing else lit.
//  2. **A code we do not know colours the light red, says its family if it has one, and says only the
//     number if it has not.** No heading invented, no guess at the fault, and never a blank panel.
//  3. **The words fit.** Two lines at the font's own size, on a 256-wide panel, and the budget is the
//     font's arithmetic rather than the number 42 written out again.
//  4. **A dialog outranks the rest.** Not the state table's word, not a moment fired by a transition,
//     not the job's own picture — and when it clears, the ordinary picture comes back.
//  5. **The words are ours.** No sentence of this module's appears in the published table of Prusa
//     error codes, which is GPL-3.0 while this module is MIT.
package main

import (
	"encoding/json"
	"os"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/nothingmn/wled-printer-status/internal/printer"
	"github.com/nothingmn/wled-printer-status/internal/render"
	"github.com/nothingmn/wled-printer-status/internal/text"
	"github.com/nothingmn/wled-printer-status/internal/wled"
)

// dialogSnapshot is one reading of a printer printing a job and, when dialog is not nil, waiting on
// a person for it.
//
// It is folded through the reducer rather than assembled by hand, so what a test judges is what the
// driver is handed: the record the host would answer with, and the snapshot printer.Apply makes of
// it.
func dialogSnapshot(t *testing.T, dialog *printer.Dialog) printer.Snapshot {
	t.Helper()

	record := printer.Record{
		ID:        "printer-1",
		Name:      "Hermes MK4",
		Connected: true,
		State: map[string]json.RawMessage{
			"/state":        json.RawMessage(`"PRINTING"`),
			"/job/progress": json.RawMessage("41"),
		},
		Dialog: dialog,
	}

	state, err := printer.Apply(printer.State{}, record, nil, composedAt)
	if err != nil {
		t.Fatalf("folding the printer record: %v", err)
	}

	return state.Snapshot(composedAt)
}

// dialogFrame is the frame the renderer decides for one dialog, on a 48-LED strip.
func dialogFrame(t *testing.T, dialog *printer.Dialog) render.Frame {
	t.Helper()

	return render.Decide(dialogSnapshot(t, dialog), composedAt, render.Config{LEDs: 48})
}

// aDialog is one dialog as the frame carries it, for the tests that draw rather than decide.
func aDialog(code string) render.Dialog {
	return render.Dialog{Open: true, Code: code}
}

// drawDialog is one dialog's panel picture, drawn at one moment through the operator's own layout.
func drawDialog(t *testing.T, dialog render.Dialog, at time.Time) []wled.RGB {
	t.Helper()

	frame := render.Frame{Colour: render.ColourError, Total: 16384, Percent: -1, Reason: render.ReasonDialog, Dialog: dialog}
	pixels, err := panelPicture{frame: frame, layout: defaultLayout(), at: at}.draw(livePanel)
	if err != nil {
		t.Fatalf("the dialog's picture was not drawn: %v", err)
	}

	return pixels
}

// dialogLinePixels is every pixel a stack of dialog lines must light, by the same arithmetic the
// painter uses: each line centred across the panel, the stack centred in the panel's height, seven
// rows a line with one blank row between. It also asserts that every line fits the panel, which is
// the measurement the wrap is built on.
func dialogLinePixels(t *testing.T, lines []string) map[int]bool {
	t.Helper()

	wanted := make(map[int]bool, len(lines)*16)

	top := (livePanel.height - stackHeight(len(lines))) / 2

	for offset, line := range lines {
		size, err := text.Size(line, panelLineScale)
		if err != nil {
			t.Fatalf("the dialog's %q cannot be drawn: %v", line, err)
		}

		if size.Width > livePanel.width {
			t.Fatalf("the dialog's %q is %d columns wide and the panel is %d", line, size.Width, livePanel.width)
		}

		lit, err := text.Raster(line, panelLineScale, text.Geometry{Width: size.Width, Height: size.Height})
		if err != nil {
			t.Fatalf("rasterising the dialog's %q: %v", line, err)
		}

		left := (livePanel.width - size.Width) / 2
		row0 := top + offset*(panelLineRows+panelLineGap)

		for _, index := range lit {
			wanted[(row0+index/size.Width)*livePanel.width+left+index%size.Width] = true
		}
	}

	return wanted
}

// checkDialogPicture asserts that a panel shows exactly the lines given, in the colour given, and
// nothing else at all: no bar, no digits, no job's name, no optional line.
func checkDialogPicture(t *testing.T, pixels []wled.RGB, lines []string, colour wled.RGB) {
	t.Helper()

	wanted := dialogLinePixels(t, lines)
	if len(wanted) == 0 {
		t.Fatal("the dialog lights no pixel at all: an empty panel is not a picture of a problem")
	}

	for index, pixel := range pixels {
		if wanted[index] {
			if pixel != colour {
				t.Fatalf("pixel %d of the dialog's own text is %+v, want %+v", index, pixel, colour)
			}

			continue
		}

		if pixel != finishedWordBackground {
			t.Fatalf("pixel %d is %+v, and a dialog lights nothing on that panel but its own words", index, pixel)
		}
	}
}

// TestAMappedCodeIsTheErrorColourAndItsSentence walks the whole table: every code this module holds
// words for colours a strip the error red with nothing filled, and puts its sentence on a panel with
// nothing else lit beside it.
func TestAMappedCodeIsTheErrorColourAndItsSentence(t *testing.T) {
	for _, row := range dialogWordings {
		t.Run(row.fault, func(t *testing.T) {
			// An MK4's five-digit form of the same fault, so the code reaching the frame is the
			// shape a printer actually sends and not the table's own key.
			frame := dialogFrame(t, &printer.Dialog{Code: "13" + row.fault})

			if frame.Colour != render.ColourError {
				t.Fatalf("a dialog is drawn %+v, want the error red %+v", frame.Colour, render.ColourError)
			}

			if frame.Reason != render.ReasonDialog {
				t.Fatalf("the frame's reason is %q, want %q", frame.Reason, render.ReasonDialog)
			}

			if frame.Lit != 0 || frame.Percent != -1 {
				t.Fatalf("a dialog is filled to %d of %d and says %d%%, want nothing filled and no percentage",
					frame.Lit, frame.Total, frame.Percent)
			}

			if !frame.Dialog.Open || frame.Dialog.Code != "13"+row.fault {
				t.Fatalf("the frame carries %+v, want the dialog code %q open", frame.Dialog, "13"+row.fault)
			}

			lines, scrolling := dialogWords(frame.Dialog, livePanel.width)
			if scrolling != "" {
				t.Fatalf("the sentence for %s was scrolled (%q), want it wrapped", row.fault, scrolling)
			}

			if len(lines) == 0 || len(lines) > dialogLines {
				t.Fatalf("the sentence for %s takes %d lines, want one or two: %q", row.fault, len(lines), lines)
			}

			if strings.Join(lines, " ") != row.sentence {
				t.Fatalf("the panel says %q, want %q", strings.Join(lines, " "), row.sentence)
			}

			checkDialogPicture(t, drawDialog(t, frame.Dialog, composedAt), lines, render.ColourError)
		})
	}
}

// TestAnUnknownCodeIsTheNumberAndNoGuess is the other half of the mapping, and the half that keeps
// this module honest: a number nobody here has words for shows the number, asks for a person, and
// says nothing about the fault — never a blank panel and never a sentence from the table.
//
// The code is in a family this module does not answer for at all. 13805 used to be the fixture here,
// and it is now a row: the wrong-filament dialog an MK4 raises, which this table had wrongly dismissed.
// A code whose family *is* answered for gets the family's sentence instead, which is a different test
// and a different amount of knowing.
func TestAnUnknownCodeIsTheNumberAndNoGuess(t *testing.T) {
	const code = "13777"

	frame := dialogFrame(t, &printer.Dialog{Code: code})

	if frame.Colour != render.ColourError || frame.Reason != render.ReasonDialog {
		t.Fatalf("an unknown code is %+v for %q, want the error red with reason %q",
			frame.Colour, frame.Reason, render.ReasonDialog)
	}

	lines, scrolling := dialogWords(frame.Dialog, livePanel.width)
	if scrolling != "" {
		t.Fatalf("an unknown code was scrolled (%q), want two lines", scrolling)
	}

	want := []string{dialogHeading, dialogCodeLabel + " " + code}
	if !slices.Equal(lines, want) {
		t.Fatalf("an unknown code says %q, want %q", lines, want)
	}

	said := strings.Join(lines, " ")

	for _, row := range dialogWordings {
		if strings.Contains(said, row.sentence) {
			t.Fatalf("an unknown code borrows the words for %s: %q", row.fault, said)
		}
	}

	checkDialogPicture(t, drawDialog(t, frame.Dialog, composedAt), lines, render.ColourError)
}

// TestADialogPutsACodeWithNoDigitsOnThePanelToo covers the machine that sends a dialog and no code
// at all: it is still waiting for a person, so the panel still says so.
func TestADialogPutsACodeWithNoDigitsOnThePanelToo(t *testing.T) {
	lines, scrolling := dialogWords(aDialog(""), livePanel.width)
	if scrolling != "" || !slices.Equal(lines, []string{dialogHeading}) {
		t.Fatalf("a dialog with no code says %q (scrolling %q), want just %q", lines, scrolling, dialogHeading)
	}
}

// TestTheDialogLineBudgetIsTheFontsOwn is the arithmetic the wrap is built on, asserted from the
// font's constants rather than from the number 42: a line of glyphs and gaps spans
// (GlyphColumns+GlyphGap)*n-GlyphGap columns, so the widest line is the most characters that fit in
// the panel's width — and one more character would not.
func TestTheDialogLineBudgetIsTheFontsOwn(t *testing.T) {
	perLine := glyphsThatFit(livePanel.width, panelLineScale)

	spanned := (text.GlyphColumns+text.GlyphGap)*perLine - text.GlyphGap
	if spanned > livePanel.width {
		t.Fatalf("%d characters span %d columns and the panel is %d: the budget is too generous",
			perLine, spanned, livePanel.width)
	}

	if next := (text.GlyphColumns + text.GlyphGap) * (perLine + 1); next-text.GlyphGap <= livePanel.width {
		t.Fatalf("%d characters would also fit %d columns, so %d is not the budget", perLine+1, livePanel.width, perLine)
	}

	// And the measurement the wrap actually uses agrees with it: the budget's worth of characters
	// is drawn, one more is refused.
	if !fitsWidth(strings.Repeat("A", perLine), livePanel.width) {
		t.Fatalf("%d characters do not fit a %d-wide panel", perLine, livePanel.width)
	}

	if fitsWidth(strings.Repeat("A", perLine+1), livePanel.width) {
		t.Fatalf("%d characters fit a %d-wide panel, so the wrap is clipping nothing and measuring nothing",
			perLine+1, livePanel.width)
	}
}

// TestNoDialogSentenceNeedsMoreThanTwoLines is the guard on the table itself: it fails the moment
// somebody adds a sentence too long for the panel, which is the mistake that turns a sign into a
// marquee nobody asked for.
func TestNoDialogSentenceNeedsMoreThanTwoLines(t *testing.T) {
	budget := glyphsThatFit(livePanel.width, panelLineScale) * dialogLines

	seen := make(map[string]bool, len(dialogWordings))

	for _, row := range dialogWordings {
		if len(row.fault) != 3 || !isDigits(row.fault) {
			t.Fatalf("the table's key %q is not three digits", row.fault)
		}

		if seen[row.fault] {
			t.Fatalf("the table holds %s twice", row.fault)
		}

		seen[row.fault] = true

		if len(row.sentence) > budget {
			t.Fatalf("the sentence for %s is %d characters and two lines hold %d: %q",
				row.fault, len(row.sentence), budget, row.sentence)
		}

		// Not just short enough: drawable. A character the font does not hold would be refused by
		// the rasteriser and the panel would show nothing at all.
		if drawable := drawableName(row.sentence); drawable != row.sentence {
			t.Fatalf("the sentence for %s is not in the font's own characters: %q became %q",
				row.fault, row.sentence, drawable)
		}

		lines, scrolling := dialogWords(aDialog("13"+row.fault), livePanel.width)
		if scrolling != "" || len(lines) > dialogLines {
			t.Fatalf("the sentence for %s does not fit two lines: %q (scrolling %q)", row.fault, lines, scrolling)
		}
	}
}

// isDigits is the table's own key check, kept here rather than reached for through the code under
// test: a key with a letter in it would never be found, which is a row that says nothing for ever.
func isDigits(code string) bool {
	for _, character := range code {
		if character < '0' || character > '9' {
			return false
		}
	}

	return true
}

// TestADialogOutranksAMomentWordAndTheOrdinaryPicture pins the precedence in both places it acts: the
// frame the renderer decides, and the events the driver fires.
func TestADialogOutranksAMomentWordAndTheOrdinaryPicture(t *testing.T) {
	printing := dialogFrame(t, nil)
	if printing.Colour != render.ColourPrinting || printing.Lit == 0 || printing.Percent < 0 {
		t.Fatalf("the fixture is not a print in progress: %+v", printing)
	}

	waiting := dialogFrame(t, &printer.Dialog{Code: "13109"})
	if waiting.Colour != render.ColourError || waiting.Lit != 0 || waiting.Percent != -1 {
		t.Fatalf("a dialog did not take the picture from the job: %+v", waiting)
	}

	// The moment: a pause fires nothing while a dialog is open, and the same call without a dialog
	// does fire, so the test cannot pass by firing nothing at all.
	light := newFakeStrip()
	pen := newWriter(light, 128, quiet)

	table := &handTable{moments: map[string]momentEntry{
		momentPaused: {Enabled: true, Shows: showsWord, Which: "PAUSED", For: "5s"},
	}}

	pen.store = table

	reader := newDriver(nil, pen, light, quiet)
	reader.store = table

	reader.fire([]string{momentPaused}, waiting, "ATTENTION")

	if pen.fired.Load() != nil {
		t.Fatalf("a moment painted over a dialog: %q was offered to the light", pen.fired.Load().label())
	}

	reader.fire([]string{momentPaused}, printing, "PRINTING")

	if pen.fired.Load() == nil {
		t.Fatal("the same moment fired nothing without a dialog, so this test proves nothing about the one that did")
	}
}

// TestClearingTheDialogBringsTheOrdinaryPictureBack is the other end of the standing condition: the
// dialog is not a state the module remembers, it is the frame of the reading, and the frame after it
// is the job's own picture again.
func TestClearingTheDialogBringsTheOrdinaryPictureBack(t *testing.T) {
	waiting := dialogFrame(t, &printer.Dialog{Code: "13109"})
	cleared := dialogFrame(t, nil)

	if cleared.Dialog.Open || cleared.Dialog.Code != "" {
		t.Fatalf("a frame with no dialog carries %+v", cleared.Dialog)
	}

	if cleared.Colour != render.ColourPrinting || cleared.Reason == render.ReasonDialog {
		t.Fatalf("the picture after a dialog is %+v for reason %q, want the printing picture back",
			cleared.Colour, cleared.Reason)
	}

	if cleared.Lit == 0 || cleared.Percent != 41 {
		t.Fatalf("the picture after a dialog is filled to %d and says %d%%, want the job's own 41%%",
			cleared.Lit, cleared.Percent)
	}

	// And the panel: the dialog's words are gone and the job's own digits are drawn again.
	dialogPixels := drawDialog(t, waiting.Dialog, composedAt)
	pixels, err := panelPicture{frame: cleared, layout: defaultLayout(), at: composedAt}.draw(livePanel)
	if err != nil {
		t.Fatalf("the cleared picture was not drawn: %v", err)
	}

	bands, err := defaultLayout().bandsOn(livePanel)
	if err != nil {
		t.Fatalf("the default layout does not fit the panel: %v", err)
	}

	// The digits are centred in the text band exactly as `centred` draws them — the same geometry,
	// the same rasteriser — which is the picture this module has always put on a printing panel.
	digits, err := text.Raster("41%", defaultLayout().digitsScale(bands.primaryRows),
		text.Geometry{Width: livePanel.width, Height: bands.primaryRows})
	if err != nil {
		t.Fatalf("rasterise the digits: %v", err)
	}

	lifted := 0

	for _, index := range digits {
		row, column := index/livePanel.width, index%livePanel.width
		at := (bands.textTop+row)*livePanel.width + column

		if pixels[at] != render.ColourPrinting {
			t.Fatalf("the digits are missing at row %d column %d after the dialog cleared", bands.textTop+row, column)
		}

		if dialogPixels[at] == render.ColourError {
			lifted++
		}
	}

	if lifted == 0 {
		t.Fatal("the panel after a dialog is the dialog's own picture again, not the job's")
	}
}

// TestATextTooLongForTwoLinesScrollsRatherThanClipping is the marquee, and the rule that it is only
// for text that cannot be wrapped: our own sentences never scroll, and a machine's long body does,
// one glyph cell a second, with a picture on the panel at every step.
func TestATextTooLongForTwoLinesScrollsRatherThanClipping(t *testing.T) {
	long := render.Dialog{
		Open:  true,
		Code:  "13109",
		Title: "Steel sheet not on the bed",
		Text:  strings.Repeat("This machine sent a body too long for two panel lines. ", 3),
	}

	lines, scrolling := dialogWords(long, livePanel.width)
	if len(lines) != 0 {
		t.Fatalf("a text too long for two lines was wrapped into %q", lines)
	}

	if scrolling == "" {
		t.Fatal("a text too long for two lines was not scrolled and not drawn")
	}

	// Every sentence of ours is said by wrapping, never by scrolling: a table row that needed the
	// marquee would be a sentence nobody can read at a glance.
	for _, row := range dialogWordings {
		if _, scrolled := dialogWords(aDialog("13"+row.fault), livePanel.width); scrolled != "" {
			t.Fatalf("the sentence for %s scrolls", row.fault)
		}
	}

	first := drawDialog(t, long, composedAt)
	second := drawDialog(t, long, composedAt.Add(time.Second))

	if slices.Equal(first, second) {
		t.Fatal("the marquee drew the same picture a second later, so it does not move")
	}

	for _, picture := range [][]wled.RGB{first, second} {
		lit := 0

		for _, pixel := range picture {
			if pixel == render.ColourError {
				lit++
			}
		}

		if lit == 0 {
			t.Fatal("a step of the marquee lights nothing: the panel goes blank for a second at a time")
		}
	}
}

// TestTheMachineWordsWinOverOurs is the rule about whose words a panel shows: the machine's own
// heading and body when it sent them, and this module's sentence only for a machine that sent a
// number and nothing else.
func TestTheMachineWordsWinOverOurs(t *testing.T) {
	machine := render.Dialog{
		Open:  true,
		Code:  "13109",
		Title: "Steel sheet not on the bed",
		Text:  "Fit the sheet and continue.",
	}

	lines, scrolling := dialogWords(machine, livePanel.width)
	if scrolling != "" {
		t.Fatalf("the machine's own words were scrolled: %q", scrolling)
	}

	want := []string{"STEEL SHEET NOT ON THE BED", "FIT THE SHEET AND CONTINUE."}
	if !slices.Equal(lines, want) {
		t.Fatalf("the panel says %q, want the machine's own %q", lines, want)
	}

	ours, known := dialogSentence(machine.Code)
	if !known {
		t.Fatalf("%q has no sentence of ours, so this test cannot prove the machine's words win", machine.Code)
	}

	if strings.Contains(strings.Join(lines, " "), ours) {
		t.Fatalf("the panel shows our sentence for a code the machine has words for: %q", lines)
	}
}

// TestTheCodeIsReadAsTheFaultItself is the code arithmetic, in the shapes a machine sends and the
// shapes it does not.
func TestTheCodeIsReadAsTheFaultItself(t *testing.T) {
	for _, code := range []struct {
		code  string
		fault string
		known bool
	}{
		{code: "13109", fault: "109", known: true}, // an MK4's steel-sheet dialog
		{code: "109", fault: "109", known: true},   // the fault with no machine prefix
		{code: " 13109 ", fault: "109", known: true},
		{code: "25109", fault: "109", known: true}, // the same fault on an XL
		{code: "13805", fault: "805", known: true}, // a fault with no row: read, and unmapped
		{code: "1099", fault: "", known: false},    // not a shape the format allows
		{code: "1310A", fault: "", known: false},
		{code: "", fault: "", known: false},
	} {
		fault, known := dialogFault(code.code)
		if known != code.known || fault != code.fault {
			t.Fatalf("%q reads as fault %q (known %t), want %q (known %t)",
				code.code, fault, known, code.fault, code.known)
		}
	}
}

// TestDialogWordingIsNotThePublishedTable is the licence guard.
//
// The published table of Prusa error codes is GPL-3.0 and this module is MIT, so a sentence copied
// from it — or one paraphrased only as far as it stays a copy — would put GPL-3.0 text in an MIT
// work. That table's text therefore cannot live in this repository either, which is why the check
// takes the path to a copy from the environment and skips without one: pointing
// PRUSA_ERROR_CODES_TABLE at the published file is what turns this from a statement of intent into
// a measurement.
//
// It compares five-word runs and whole sentences, because a copy that changed a word is still a copy —
// and five is the floor rather than two because the name of a part is not a sentence: "STEEL SHEET" is
// what a steel sheet is called, and every table about a printer's faults says it. A run of five words
// in the same order is not a name; it is somebody's sentence.
func TestDialogWordingIsNotThePublishedTable(t *testing.T) {
	path := strings.TrimSpace(os.Getenv("PRUSA_ERROR_CODES_TABLE"))
	if path == "" {
		t.Skip("PRUSA_ERROR_CODES_TABLE is not set: point it at a copy of the published Prusa " +
			"error-code table to check this module's sentences against it. The table is GPL-3.0 " +
			"and a copy of it may not be committed into this MIT repository, which is why the " +
			"check reads the path from the environment.")
	}

	published, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("reading the published table at %s: %v", path, err)
	}

	theirs := wordsOf(string(published))

	for _, row := range dialogWordings {
		ours := wordsOf(row.sentence)

		if shared := firstSharedWindow(ours, theirs, sharedWords); shared != "" {
			t.Fatalf("the sentence for %s repeats wording from the published table: %q", row.fault, shared)
		}
	}
}

// sharedWords is the shortest run of words that counts as a copy: five. Three or four words of common
// English come apart on their own — "THE BED IS" is not a sentence — while five in the same order is
// somebody's phrasing.
const sharedWords = 5

// wordsOf is text as the words a comparison uses: upper case, every character that is not a letter
// or a digit turned into a space, and the runs of spaces collapsed. Case and punctuation do not make
// a different sentence, so a copy that changed only them is still a copy.
func wordsOf(text string) []string {
	var cleaned strings.Builder

	for _, character := range strings.ToUpper(text) {
		if (character >= 'A' && character <= 'Z') || (character >= '0' && character <= '9') {
			cleaned.WriteRune(character)

			continue
		}

		cleaned.WriteRune(' ')
	}

	return strings.Fields(cleaned.String())
}

// firstSharedWindow is the longest run of words, up to limit and down to floor, that ours and theirs
// have in common, as a string for the failure message, and empty when they share no run that long.
func firstSharedWindow(ours, theirs []string, floor int) string {
	for size := len(ours); size >= floor; size-- {
		for start := 0; start+size <= len(ours); start++ {
			window := ours[start : start+size]

			for other := 0; other+size <= len(theirs); other++ {
				if slices.Equal(window, theirs[other:other+size]) {
					return strings.Join(window, " ")
				}
			}
		}
	}

	return ""
}

// TestNoDialogSentenceIsShorterThanAWord is the smallest guard on the table there is, and it is here
// because an empty sentence would pass every other test in this file: a blank panel is not a
// sentence, and "the sentence was drawn" would be true of nothing.
func TestNoDialogSentenceIsShorterThanAWord(t *testing.T) {
	for _, row := range dialogWordings {
		if len(strings.Fields(row.sentence)) < 3 {
			t.Fatalf("the sentence for %s is %q, which says nothing a person could act on", row.fault, row.sentence)
		}

		if _, known := dialogSentence("13" + row.fault); !known {
			t.Fatalf("%s has a row and no sentence: the table is not being read", row.fault)
		}
	}
}

// TestADialogIsDrawnInTheErrorStatesColour is the difference between a state's colour and a colour
// somebody typed: the dialog takes the row ERROR from the state table, through the same door every
// other state's colour takes, so an operator who recolours ERROR on the Colours screen recolours
// every dialog on the wall.
//
// It also pins what the dialog is *not*: not ATTENTION's amber, which is the state a dialog is
// usually open on, and not a literal red written into the painter.
func TestADialogIsDrawnInTheErrorStatesColour(t *testing.T) {
	snapshot := dialogSnapshot(t, &printer.Dialog{Code: "13109"})

	light := newFakeStrip()
	reader := newDriver(fakeReadings{snapshot: snapshot}, newWriter(light, 128, quiet), light, quiet)
	reader.leds = 48

	// The table's own default: the row ERROR, with nobody having touched it.
	plain, state, _ := reader.compose(snapshot, composedAt)

	if plain.Colour != render.ColourError {
		t.Fatalf("a dialog is drawn %+v with no override, want the error row's own %+v", plain.Colour, render.ColourError)
	}

	// And the row it is drawn in is ERROR, not the state the machine is in: the fixture is printing.
	if state != printer.StatePrinting {
		t.Fatalf("the frame is about state %q, want the machine's own %q", state, printer.StatePrinting)
	}

	// An override on ERROR reaches the light.
	overridden := wled.RGB{R: 12, G: 34, B: 56}
	reader.store = &handTable{states: map[string]show{
		printer.StateError: {colour: overridden, origin: fromStore},
	}}

	held, _, _ := reader.compose(snapshot, composedAt)
	if held.Colour != overridden {
		t.Fatalf("a recoloured ERROR row drew the dialog %+v, want the operator's %+v", held.Colour, overridden)
	}

	// And an override on ATTENTION does not: the dialog is not that state.
	reader.store = &handTable{states: map[string]show{
		printer.StateAttention: {colour: wled.RGB{R: 210, G: 165, B: 0}, origin: fromStore},
	}}

	notAmber, _, _ := reader.compose(snapshot, composedAt)
	if notAmber.Colour != render.ColourError {
		t.Fatalf("an ATTENTION override drew the dialog %+v, want the error row's own %+v",
			notAmber.Colour, render.ColourError)
	}
}

// TestTheOrdinaryPictureIsStillDrawnInItsOwnStatesColour is the other half of that rule, and the
// reason it is a function of the frame rather than of every compose: a frame that is not a dialog
// takes its own state's colour, override and all.
func TestTheOrdinaryPictureIsStillDrawnInItsOwnStatesColour(t *testing.T) {
	snapshot := dialogSnapshot(t, nil)

	light := newFakeStrip()
	reader := newDriver(fakeReadings{snapshot: snapshot}, newWriter(light, 128, quiet), light, quiet)
	reader.leds = 48

	overridden := wled.RGB{R: 1, G: 200, B: 2}
	reader.store = &handTable{states: map[string]show{
		printer.StatePrinting: {colour: overridden, origin: fromStore},
	}}

	frame, _, _ := reader.compose(snapshot, composedAt)
	if frame.Colour != overridden {
		t.Fatalf("a printing frame is drawn %+v, want the operator's %+v", frame.Colour, overridden)
	}
}

// TestADialogSentenceBreaksAtItsFullStop pins where a two-line sentence breaks, and it is a product
// fact rather than a detail of the wrapper: a sign read from across a room wants its first sentence
// whole and its answer under it. The example is pinned because the wording is ours and a change to
// either the sentence or the wrapper should be a change somebody sees here.
func TestADialogSentenceBreaksAtItsFullStop(t *testing.T) {
	lines, scrolling := dialogWords(aDialog("13101"), livePanel.width)
	if scrolling != "" {
		t.Fatalf("the sentence for 101 was scrolled: %q", scrolling)
	}

	want := []string{"FILAMENT IS STUCK IN THE EXTRUDER.", "UNLOAD IT AND FEED IT AGAIN"}
	if !slices.Equal(lines, want) {
		t.Fatalf("the sentence for 101 breaks as %q, want %q", lines, want)
	}

	// And every sentence in the table that carries a full stop breaks on it: a first line that ran
	// past the stop into the answer would be the same fault in another row.
	for _, row := range dialogWordings {
		if !strings.Contains(row.sentence, ".") {
			continue
		}

		broken, _ := dialogWords(aDialog("13"+row.fault), livePanel.width)
		if len(broken) < 2 {
			continue
		}

		if !strings.HasSuffix(broken[0], ".") {
			t.Fatalf("the sentence for %s breaks at %q and not at its full stop", row.fault, broken)
		}
	}
}

// TestTheWrongFilamentCodeSaysWhatIsWrong is the code the operator met on his own machine: 13805 is
// the wrong-filament dialog on an MK4 — the G-code asks for one material and the tool has another
// loaded — and a panel that answers it with "PRINTER NEEDS YOU / CODE 13805" is a panel that made him
// read a number off the wall and look it up.
//
// The sentence is this module's own, and it says both halves of what the machine is asking: what is
// wrong, and the two things a person may do about it.
func TestTheWrongFilamentCodeSaysWhatIsWrong(t *testing.T) {
	const code = "13805"

	sentence, known := dialogSentence(code)
	if !known {
		t.Fatalf("%s has no sentence: the wrong-filament dialog is the commonest one this printer raises", code)
	}

	const want = "THE WRONG FILAMENT IS LOADED. CHANGE OR CONFIRM THE SPOOL"
	if sentence != want {
		t.Fatalf("%s says %q, want %q", code, sentence, want)
	}

	lines, scrolling := dialogWords(aDialog(code), livePanel.width)
	if scrolling != "" {
		t.Fatalf("%s was scrolled: %q", code, scrolling)
	}

	if !slices.Equal(lines, []string{"THE WRONG FILAMENT IS LOADED.", "CHANGE OR CONFIRM THE SPOOL"}) {
		t.Fatalf("%s breaks as %q, want the fault on one line and the answer on the next", code, lines)
	}
}

// TestACodeWithNoRowSaysItsFamily covers the middle step: a code this table holds no row for, in a
// family it does hold, is answered with what the family is rather than with a number.
//
// It also pins the ordering the family must not break: 816 has a row, so it stays the print fan and is
// not filed under 8xx's filament wording — an exact fault always wins over its family.
func TestACodeWithNoRowSaysItsFamily(t *testing.T) {
	sentence, known := dialogSentence("13820")
	if !known {
		t.Fatal("13820 is in the 8xx family and the family says nothing: an unmapped code is back to a number")
	}

	if sentence != "FILAMENT PROBLEM. CHECK WHAT IS LOADED AND THE SENSOR" {
		t.Fatalf("13820 says %q, want the 8xx family's own words", sentence)
	}

	// A code nobody would raise, in the temperature family, to show the answer is the family's and not
	// a leftover from the filament one.
	heat, known := dialogSentence("13255")
	if !known || heat != "A TEMPERATURE FAULT. CHECK THE HEATER AND ITS SENSOR" {
		t.Fatalf("13255 says %q (known %v), want the 2xx family's words", heat, known)
	}

	// The exact row wins: the print fan is 816 and it does not become a filament problem.
	fan, known := dialogSentence("13816")
	if !known || fan != "THE PRINT FAN HAS STOPPED. FREE IT OF DEBRIS" {
		t.Fatalf("13816 says %q (known %v), want the table's own row for the print fan", fan, known)
	}
}

// TestACodeInAFamilyThisModuleDoesNotKnowAsksForTheNumber is the last step and the one that keeps the
// fallback honest: 6xx, 7xx, 9xx and 0xx are families this module has no sentence for, and a code in
// one of them shows the heading and the number, which is true, rather than a guess dressed as a
// family.
func TestACodeInAFamilyThisModuleDoesNotKnowAsksForTheNumber(t *testing.T) {
	for _, code := range []string{"13777", "12901", "25615"} {
		if sentence, known := dialogSentence(code); known {
			t.Fatalf("%s answered %q, and this module holds no family for it", code, sentence)
		}

		lines, scrolling := dialogWords(aDialog(code), livePanel.width)
		if scrolling != "" {
			t.Fatalf("%s was scrolled: %q", code, scrolling)
		}

		want := []string{dialogHeading, dialogCodeLabel + " " + code}
		if !slices.Equal(lines, want) {
			t.Fatalf("%s says %q, want %q", code, lines, want)
		}
	}
}

// TestNoFamilySentenceNeedsMoreThanTwoLines is the table's own guard, one level out: a family's
// sentence is drawn on the same panel as a row's, so it is held to the same budget and to the same
// font.
//
// It walks the families through the codes rather than through the map, so a family that is answered
// for a code but not reachable from one is caught here as well.
func TestNoFamilySentenceNeedsMoreThanTwoLines(t *testing.T) {
	budget := glyphsThatFit(livePanel.width, panelLineScale) * dialogLines

	families := map[string]string{
		"1": "A MECHANICAL FAULT. CHECK THE MACHINE AND TRY AGAIN",
		"2": "A TEMPERATURE FAULT. CHECK THE HEATER AND ITS SENSOR",
		"3": "AN ELECTRICAL FAULT. SWITCH OFF AND CHECK THE WIRING",
		"4": "A CONNECTION FAULT. CHECK THE CABLES AND THE NETWORK",
		"5": "A SYSTEM FAULT. RESTART THE PRINTER AND TRY AGAIN",
		"8": "FILAMENT PROBLEM. CHECK WHAT IS LOADED AND THE SENSOR",
	}

	for family, want := range families {
		// A fault number no row holds, so the answer has to come from the family.
		code := "13" + family + "99"

		sentence, known := dialogSentence(code)
		if !known {
			t.Fatalf("%s has no sentence and %sxx is a family this module answers for", code, family)
		}

		if sentence != want {
			t.Fatalf("%s says %q, want the %sxx family's %q", code, sentence, family, want)
		}

		if len(sentence) > budget {
			t.Fatalf("the family sentence %q is %d characters and two lines hold %d", sentence, len(sentence), budget)
		}

		if drawable := drawableName(sentence); drawable != sentence {
			t.Fatalf("the family sentence is not in the font's own characters: %q became %q", sentence, drawable)
		}

		lines, scrolling := dialogWords(aDialog(code), livePanel.width)
		if scrolling != "" || len(lines) > dialogLines {
			t.Fatalf("%s does not fit two lines: %q (scrolling %q)", code, lines, scrolling)
		}
	}
}

// TestTheCodesThatWereDismissedAreMapped is the correction written down: three codes were left out of
// the table on a reason that did not survive being looked at, and each of them is now a row with its
// own sentence.
//
// 813 and 119 are not filed under the fault that looks like them — a toolchanger crash is not the head
// hitting the bed, and an obstruction in the extruder is not filament jammed in it — because the whole
// point of a row is that it says the thing that is true of that code.
func TestTheCodesThatWereDismissedAreMapped(t *testing.T) {
	cases := map[string]string{
		"805": "THE WRONG FILAMENT IS LOADED. CHANGE OR CONFIRM THE SPOOL",
		"813": "A TOOL CHANGE FAILED. CHECK THE TOOLCHANGER AND TRY AGAIN",
		"119": "SOMETHING IS BLOCKING THE EXTRUDER. CLEAR IT AND TRY AGAIN",
	}

	for fault, want := range cases {
		sentence, known := dialogSentence("13" + fault)
		if !known {
			t.Fatalf("%s is not mapped: %s", fault, want)
		}

		if sentence != want {
			t.Fatalf("%s says %q, want %q", fault, sentence, want)
		}
	}

	// The two that were nearly the same thing as another row say their own thing instead.
	crash, _ := dialogSentence("809")
	change, _ := dialogSentence("813")
	if crash == change {
		t.Fatalf("813 says what 809 says (%q): a failed tool change is not the head hitting something", crash)
	}

	stuck, _ := dialogSentence("101")
	blocked, _ := dialogSentence("119")
	if stuck == blocked {
		t.Fatalf("119 says what 101 says (%q): an obstruction is not filament jammed in the gears", stuck)
	}
}
