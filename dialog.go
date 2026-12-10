// The dialog's words: what a printer's error number means, said in this module's own
// sentences, and where the picture of a dialog comes from.
//
// # Why the words are written here and not taken from the published table
//
// The table those numbers come from — prusa3d/Prusa-Error-Codes, the list the firmware's
// own dialogs are built from — is published under the **GPL-3.0**. This module is MIT. A
// sentence lifted from that table, or paraphrased only as far as a copy stays recognisable,
// would put GPL-3.0 text inside an MIT work and make the licence on this repository a false
// statement about it: the file would have to be distributed under the GPL, and everything
// that links it with it.
//
// So the **numbers are used as facts** — a number is not anybody's expression, and the same
// number means the same fault on every machine — and every word on the panel was written for
// this module by somebody looking at what the fault is, in the flat voice the font and a
// six-inch panel ask for. `dialogWordingIsNotThePublishedTable` in the test suite is the
// guard: point it at a copy of the published table with PRUSA_ERROR_CODES_TABLE and it fails
// on any sentence that appears in both.
//
// Nothing on a panel says a sentence of ours when the machine has said its own: the machine's
// heading and body are its words about its own fault, and they win (see dialogParagraphs).
//
// # What a code is made of
//
// A Buddy firmware code is five digits, **XXYZZ**: XX names the machine (12 a MINI, 13 an
// MK4, 25 an XL), Y the family of fault — 1 mechanical, 2 temperature, 3 electrical, 4
// connectivity, 5 system, 8 the dialog warnings — and ZZ the fault itself. The same YZZ means
// the same thing on every machine, which is why the table below is keyed by the last three
// digits: one row then answers for every printer that can raise that fault, and a machine this
// module has never seen still gets its own wording rather than "an unknown code".
//
// # The table, then the family, then the number
//
// A code is answered in three steps, and each step is a different amount of knowing:
//
//  1. **A row in the table below** is the fault itself, and it is the only thing that says what went
//     wrong. Every row here is a fault whose three digits fix its meaning exactly.
//  2. **A family** — the Y of the code — is what is left when the fault is not one this file holds:
//     a filament fault, a heater, wiring, the network, the firmware. That is a real thing to say and
//     a person can act on it, and it is honest about being a family: `FILAMENT PROBLEM. CHECK WHAT IS
//     LOADED` does not claim to know which filament fault it is. A family that this module does not
//     know — 6, 7, 9, 0 — is not guessed at.
//  3. **The heading and the number** are what is left when neither applies: it asks for the person the
//     machine is waiting on, shows the number to look up, and says nothing about the fault. A guess on
//     a light is worse than a number, because the number is what the person will read off the machine's
//     own screen and it is true.
//
// Exact rows win over families, and that ordering is the whole safety of the second step: 816 is a fan
// the table holds, and it says so rather than being filed under the family its digits happen to share.
// A code only stays out of the table when there is a sentence that can be said about it and it is not
// one this module can say — and a code family that is plausible for a printer dialog is mapped rather
// than dismissed. 805 was left out on a remembered label about a different machine; it is the
// wrong-filament dialog an MK4 raises most often, and it is a row here now.
package main

import (
	"strings"
	"time"

	"github.com/nothingmn/wled-printer-status/internal/render"
	"github.com/nothingmn/wled-printer-status/internal/text"
)

const (
	// dialogHeading is what a panel says over a number it has no words for: it asks for the
	// person the machine is waiting on, and says nothing about what is wrong.
	//
	// It is deliberately not a sentence about the fault. "PRINTER ERROR" would be a claim that
	// this build knows more than the number, and the number is all it has.
	dialogHeading = "PRINTER NEEDS YOU"

	// dialogCodeLabel is the word before the number on that same picture, so that a person who
	// sees "13805" on a wall knows it is a code to look up rather than a count of something.
	dialogCodeLabel = "CODE"

	// dialogLines is how many lines a dialog's text may take before it is scrolled instead:
	// two. A 64-row panel holds two seven-row lines with a blank row between and room above and
	// below; a third would be a wall of text rather than a sign.
	dialogLines = 2

	// dialogScrollStep is how many seconds one step of the marquee lasts, and one step moves the
	// text by one glyph cell.
	//
	// A second a step, and not a smooth animation, because the panel's picture is pushed once a
	// second by the writer's own repeat: a faster marquee would need a frame rate, and this
	// module's write budget exists to say it does not stream (AGENTS.md §5.7). One glyph cell a
	// second is about five characters a second, which is a shade slower than reading speed and
	// is what the repeat can honestly do.
	dialogScrollStep = time.Second
)

// dialogWording is one fault's sentence, in the words this module wrote for it: the three
// digits that name the fault, and what a panel says about it.
type dialogWording struct {
	// fault is the YZZ of the firmware's XXYZZ code: the family digit and the fault itself,
	// which mean the same thing on every machine.
	fault    string
	sentence string
}

// dialogWordings is the table, and it is the only place in this repository where a code is
// given words. One row per code, so that a test can walk the whole of it: see
// TestNoDialogSentenceNeedsMoreThanTwoLines.
//
// The comments say which fault a row is about and, where two codes share a sentence, why they
// can be said the same way. Every sentence is this module's own — read the file comment above
// before adding one.
//
//nolint:gochecknoglobals // one table, built at start-up, read and never written.
var dialogWordings = []dialogWording{
	// Steel sheet not on the bed: the printer refuses to print without it, and there is
	// nothing to diagnose — it is a sheet somebody took off.
	{fault: "109", sentence: "STEEL SHEET IS NOT ON THE BED. FIT IT BEFORE THE NEXT PRINT"},

	// Filament stuck in the extruder. 101 and 108 are the same fault on different machines
	// (108 is the XL's), and the answer is the same on both: take it out and feed it again.
	{fault: "101", sentence: "FILAMENT IS STUCK IN THE EXTRUDER. UNLOAD IT AND FEED IT AGAIN"},
	{fault: "108", sentence: "FILAMENT IS STUCK IN THE EXTRUDER. UNLOAD IT AND FEED IT AGAIN"},

	// 119 is the extruder refusing to turn because something is in the way. That is a different
	// fault from filament jammed in the gears — the obstruction is not necessarily filament — so it
	// has a sentence of its own rather than being filed with 101, and it is not left out: a person
	// who is told something is blocking the extruder knows what to do about it.
	{fault: "119", sentence: "SOMETHING IS BLOCKING THE EXTRUDER. CLEAR IT AND TRY AGAIN"},

	// A heater that has not come up to its target in the time the firmware allows: 201 is the
	// bed's and 202 the print head's. There is no code whose subject is a "timeout" — the
	// firmware's own answer to a heater that never arrives is this pair — which is why the
	// wording says what a person can see rather than naming a mechanism.
	{fault: "201", sentence: "THE BED IS NOT HEATING. CHECK ITS HEATER AND WIRING"},
	{fault: "202", sentence: "THE HOTEND IS NOT HEATING. CHECK ITS HEATER AND WIRING"},

	// The MMU port drew more current than it may. Clear on its own: it is an electrical fault
	// on a cable and not an MMU operation that went wrong.
	{fault: "310", sentence: "MMU ELECTRICAL FAULT. SWITCH OFF AND CHECK ITS CABLE"},

	// The gcode wanted filament and the sensor sees none — the commonest dialog of all.
	{fault: "804", sentence: "NO FILAMENT AT THE SENSOR. LOAD A SPOOL AND FEED IT IN"},

	// **805 is the dialog an MK4 raises most often**: what the G-code was sliced for and what is
	// loaded in the tool disagree, and the machine stops to ask somebody to change the spool or to
	// say it is fine to carry on. It was left out of this table on a label read as "a MINI-only
	// warning about what a gcode was sliced for", which is a different machine's dialog and the wrong
	// reading: on this printer it is the wrong-filament prompt, and the operator met it as 13805.
	{fault: "805", sentence: "THE WRONG FILAMENT IS LOADED. CHANGE OR CONFIRM THE SPOOL"},

	// The spool in the machine is not the filament this print can use: 854 is the machine
	// refusing a spool whose type its own hardware cannot print.
	{fault: "854", sentence: "THIS PRINT NEEDS ANOTHER FILAMENT TYPE. CHECK THE SPOOL"},

	// Crash recovery: the head stopped against something and the firmware is asking what to do
	// next. 809 to 812 are the four ways the firmware detects it (an axis too long, an axis too
	// short, repeated collisions, homing impossible).
	{fault: "809", sentence: "THE HEAD HIT SOMETHING. CLEAR THE BED AND TRY AGAIN"},
	{fault: "810", sentence: "THE HEAD HIT SOMETHING. CLEAR THE BED AND TRY AGAIN"},
	{fault: "811", sentence: "THE HEAD HIT SOMETHING. CLEAR THE BED AND TRY AGAIN"},
	{fault: "812", sentence: "THE HEAD HIT SOMETHING. CLEAR THE BED AND TRY AGAIN"},

	// 813 is a crash as well, and its own subject is the toolchanger: the machine could not pick a
	// tool up or put it back. It was left out of this table before, on the reasoning that it was not
	// the same thing as the head hitting the bed — which is true and was the wrong conclusion: a
	// failed tool change is a fault this table can describe, and saying so beats a number.
	{fault: "813", sentence: "A TOOL CHANGE FAILED. CHECK THE TOOLCHANGER AND TRY AGAIN"},

	// The MMU's own generic dialog: it is waiting on a person and only its screen says what
	// for. Saying that much is honest; saying which MMU fault it is would be a guess.
	{fault: "815", sentence: "THE MMU NEEDS YOU. ANSWER IT AT THE MACHINE"},

	// A fan that has stopped turning: 816 is the print fan and 828 the hotend's. Both are a
	// fan fault and the first thing to do about either is the same.
	{fault: "816", sentence: "THE PRINT FAN HAS STOPPED. FREE IT OF DEBRIS"},
	{fault: "828", sentence: "THE HOTEND FAN HAS STOPPED. FREE IT OF DEBRIS"},

	// The spool ran out and the print is waiting for a new one.
	{fault: "829", sentence: "THE SPOOL HAS RUN OUT. LOAD A NEW ONE TO CARRY ON"},
}

// dialogSentence is this module's sentence for one code, and false for a code it has nothing to
// say about: a row in the table when the fault itself is known, the family's sentence when the
// family is, and nothing at all otherwise.
//
// The order is the point and it is why this is one function: a code with a row is never filed under
// its family, so 816 stays "the print fan has stopped" and does not become "a filament problem"
// because both start with an 8.
func dialogSentence(code string) (string, bool) {
	fault, ok := dialogFault(code)
	if !ok {
		return "", false
	}

	for _, row := range dialogWordings {
		if row.fault == fault {
			return row.sentence, true
		}
	}

	return dialogFamily(fault)
}

// dialogFamily is what can be said about a code this table holds no row for, from the family digit
// of its fault — the Y of XXYZZ — and false for a family this module does not know.
//
// It is a family and it says so: "A TEMPERATURE FAULT" is a true statement about every 2xx code and
// a person can act on it, and it does not pretend to be the fault itself. The alternative it replaces
// was "PRINTER NEEDS YOU / CODE 13820", which told a person standing at the machine nothing they could
// not already see, and the alternative it must not become is a guess at which member of the family it
// is.
//
// 8xx is the family the firmware uses for the dialogs it raises about filament and material — what is
// loaded, whether it matches the G-code, whether it reached the sensor — and that is how it is worded
// here. Every 8xx fault this module does know is a row above and never reaches this function.
func dialogFamily(fault string) (string, bool) {
	if len(fault) != 3 || !isDigit(fault[0]) {
		return "", false
	}

	switch fault[0] {
	case '1':
		return "A MECHANICAL FAULT. CHECK THE MACHINE AND TRY AGAIN", true
	case '2':
		return "A TEMPERATURE FAULT. CHECK THE HEATER AND ITS SENSOR", true
	case '3':
		return "AN ELECTRICAL FAULT. SWITCH OFF AND CHECK THE WIRING", true
	case '4':
		return "A CONNECTION FAULT. CHECK THE CABLES AND THE NETWORK", true
	case '5':
		return "A SYSTEM FAULT. RESTART THE PRINTER AND TRY AGAIN", true
	case '8':
		return "FILAMENT PROBLEM. CHECK WHAT IS LOADED AND THE SENSOR", true
	}

	return "", false
}

// isDigit reports whether one byte of a code is a digit this module can read a family from.
func isDigit(character byte) bool {
	return character >= '0' && character <= '9'
}

// dialogFault is the three digits of a firmware code that name the fault, and false for
// anything that is not a code this build can read.
//
// Three digits are taken as the fault itself — that is the whole of what a machine that sends
// no printer prefix is saying — and five as the full code, of which the first two name the
// machine and are dropped. Anything else is refused rather than trimmed: a four-digit code is
// not a shape the firmware's format allows, and reading its last three digits would be this
// build inventing a meaning for a number it did not understand.
func dialogFault(code string) (string, bool) {
	trimmed := strings.TrimSpace(code)

	switch len(trimmed) {
	case 3:
		return digitsOnly(trimmed)
	case 5:
		return digitsOnly(trimmed[2:])
	}

	return "", false
}

// digitsOnly is the string if every character in it is a digit, and false otherwise. A code
// with a letter in it is not a number this build has a row for.
func digitsOnly(code string) (string, bool) {
	if code == "" {
		return "", false
	}

	for _, character := range code {
		if character < '0' || character > '9' {
			return "", false
		}
	}

	return code, true
}

// dialogParagraphs is what a panel says about one dialog, as paragraphs in the font's own
// characters: the machine's heading first when it sent one, then its body or — for a machine
// that sent only a number — this module's sentence, or the number alone.
//
// The machine's words win over ours, and that is not politeness: they are the printer's own
// account of its own fault, they may name a part this build has never heard of, and a module
// that replaced them with a sentence of its own would be answering for a machine it is only
// watching.
func dialogParagraphs(dialog render.Dialog) []string {
	heading := drawableName(dialog.Title)
	body := drawableName(dialog.Text)

	said := make([]string, 0, 2)

	if heading != "" {
		said = append(said, heading)
	}

	switch {
	case body != "":
		said = append(said, body)
	case len(said) > 0:
		// The machine said a heading and no body: that heading is the whole message.
	default:
		if sentence, known := dialogSentence(dialog.Code); known {
			said = append(said, sentence)
		}
	}

	if len(said) > 0 {
		return said
	}

	// Nothing but a number, and no words of ours for it: the heading that asks for a person,
	// and the number to look up. A machine that sent no code at all still gets the heading —
	// it is asking for somebody, which is the one thing this build knows about it.
	said = append(said, dialogHeading)

	if code := drawableName(dialog.Code); code != "" {
		said = append(said, dialogCodeLabel+" "+code)
	}

	return said
}

// dialogWords is the text of one dialog as the panel will hold it: at most dialogLines lines,
// each measured to fit the panel's width, or — when the text cannot be said in that many
// lines — one line to scroll and no lines to draw.
//
// The two are exclusive and that is the point: a picture that drew two lines and scrolled the
// third would be a panel showing the middle of a sentence with no sign that there was more.
//
// It answers with the lines and the scrolling line, and the caller draws whichever it was
// given. Both are empty only for a dialog with nothing in it at all, which the frame's own
// rule cannot produce.
func dialogWords(dialog render.Dialog, width int) ([]string, string) {
	paragraphs := dialogParagraphs(dialog)
	if len(paragraphs) == 0 {
		return nil, ""
	}

	lines := make([]string, 0, dialogLines)

	for _, paragraph := range paragraphs {
		wrapped, fits := wrapToWidth(paragraph, width)
		if !fits {
			return nil, strings.Join(paragraphs, " ")
		}

		lines = append(lines, wrapped...)
	}

	if len(lines) > dialogLines {
		return nil, strings.Join(paragraphs, " ")
	}

	return lines, ""
}

// wrapToWidth breaks one paragraph into lines no wider than the panel, by the font's own
// measurement, and reports false when the paragraph cannot be broken that way at all.
//
// Greedy, on spaces, and measured rather than counted: `text.Size` is what refuses a word that
// does not fit anywhere else in this module, so a line here fits exactly when the rasteriser
// will accept it. A single word wider than the panel is the one case that cannot be broken —
// there is no hyphen and no ellipsis in this font — and it is reported rather than cut, because
// a word with its tail missing reads as a different word.
//
// A full stop ends a line, when there is more to come. A sign read from across a room wants its
// first sentence whole and its answer on the next line, and greedy filling alone would break
// "FILAMENT IS STUCK IN THE EXTRUDER." after "UNLOAD" — the one place a reader's eye expects
// the line to end is the place it does not.
func wrapToWidth(paragraph string, width int) ([]string, bool) {
	words := strings.Fields(paragraph)
	if len(words) == 0 {
		return nil, true
	}

	lines := make([]string, 0, 2)
	line := ""

	for index, word := range words {
		if !fitsWidth(word, width) {
			return nil, false
		}

		candidate := word
		if line != "" {
			candidate = line + " " + word
		}

		if fitsWidth(candidate, width) {
			line = candidate
		} else {
			lines = append(lines, line)
			line = word
		}

		if strings.HasSuffix(word, ".") && index+1 < len(words) {
			lines = append(lines, line)
			line = ""
		}
	}

	if line != "" {
		lines = append(lines, line)
	}

	return lines, true
}

// fitsWidth reports whether one line of text fits a panel of that width, asked of the
// rasteriser's own measurement so that the wrap and the drawing cannot disagree about it.
func fitsWidth(line string, width int) bool {
	size, err := text.Size(line, panelLineScale)

	return err == nil && size.Width <= width
}

// dialogColumns is one step of the marquee in columns: a glyph and the gap after it, at the
// scale the dialog's text is drawn at.
const dialogColumns = (text.GlyphColumns + text.GlyphGap) * panelLineScale

// dialogScrollLeft is where a line too long for the panel starts at one moment, in columns from the
// panel's left edge: zero or a negative number, because a marquee moves leftwards.
//
// It is a function of the moment alone — no state, no counter — for the reason nothing in
// internal/render reads the clock: the same instant draws the same picture, a test can name the
// instant, and the writer's own once-a-second repeat advances it by itself because it redraws the
// picture at the time it goes out.
//
// The first step is the beginning of the text at the panel's left edge, and the last is its final
// glyph at that same edge, after which the line starts again. Both ends matter: a marquee that began
// with the text off the right edge would spend its first second showing a blank panel, and one that
// ran past its own tail would spend its last second showing nothing at all. A picture that goes
// black for a second is a picture a person reads as a fault.
func dialogScrollLeft(word string, at time.Time) int {
	span, err := text.Size(word, panelLineScale)
	if err != nil || span.Width <= 0 {
		return 0
	}

	steps := max(span.Width/dialogColumns, 1)
	step := int(at.Unix()/int64(dialogScrollStep/time.Second)) % steps

	return -step * dialogColumns
}

// dialogHoldsTheLight reports whether a dialog the printer is waiting on owns the light, so
// that nothing else this module draws may take it. It is the precedence, written once:
//
//	**a dialog the machine is waiting on outranks the state table's word, a moment fired by a
//	transition, and the ordinary job picture.**
//
// The ordinary picture is outranked in internal/render, which decides the dialog's frame before
// it decides anything else and hands the panel the dialog's words instead of the job's. The
// other two are asked here: the writer's word (hold.go) and the driver's moments (drive.go)
// each call this before they paint, so a light that is saying "the printer needs you" cannot be
// painted over by an event that says "paused" in a colour.
//
// A panel cannot answer a dialog, so nothing here draws its buttons: see render.Dialog.
func dialogHoldsTheLight(frame render.Frame) bool {
	return frame.Dialog.Open
}
