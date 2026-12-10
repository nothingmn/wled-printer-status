// The panel's statement: what it says while the printer has taken a job and has not begun printing
// it yet, and what it says when the machine has paused or stopped.
//
// # The symptom this answers
//
// The operator changed filament on a machine that had taken a job. The panel was amber — which is
// the same amber an idle printer shows — and it carried the print's file name, which told him
// nothing. The machine, meanwhile, knew three things the panel did not say: the material actually
// loaded in head 0 (`FLEX`), the temperature it was driving the nozzle to (`177.3 -> 240`), and the
// material the file asked for (`…_0.2mm_PETG_…`). The last of those is the one worth catching: a
// print started on the wrong filament fails an hour in, and the panel is the only screen in the room.
//
// # What it says, and in what order
//
//  1. **`PAUSED`**, when the machine is paused, with the percentage beside it when this build has
//     one: `PAUSED 34%`, or `PAUSED` alone when there is no reading it may present. `STOPPED` gets
//     the same treatment, because it is the other state whose wall says nothing. These two words are
//     the whole statement: no file name, no guess at why.
//  2. **A material mismatch** when the loaded material and the file's disagree: two lines, `<X>
//     LOADED` and `FILE SAYS <Y>`. It is written as two facts and not as a verdict — no "wrong
//     filament", no "check the spool" — because the file's material is read out of a file name by a
//     heuristic (below) and a false positive must not read as an accusation.
//  3. **Heating**, otherwise, when the nozzle has not reached its target: `HEATING TO 240` and `FOR
//     FLEX`. That is what the machine is doing, in the machine's own numbers.
//  4. **Nothing**, otherwise: the panel keeps the picture it has always drawn.
//
// `PRINTING`, `IDLE`, `BUSY`, `READY` and `FINISHED` are given no word at all, and that is a rule
// rather than an omission: on each of those the picture is the better answer — a green bar filling,
// or a wall of the colour the operator chose — and a word would replace that with less of it.
//
// # Why paused and stopped, and nothing else
//
// The four states that share the amber are `IDLE`, `BUSY`, `PAUSED` and `ATTENTION`, and a panel
// cannot tell them apart: the colour is the same, and the state table's word for each is empty by
// default. Two of the four are already answered by this package's picture — `BUSY` at 0 % is the
// waiting amber and `ATTENTION` is a dialog — and `IDLE` is the one situation where a wall of amber
// and nothing else is the truth. `PAUSED` and `STOPPED` are the two left over: a machine that stopped
// on his instruction or of its own accord, showing a colour that means four things. That is the
// report this branch answers — he loaded filament, paused the print, and every light said amber and
// nothing said paused.
//
// # The parse, and its limits
//
// PrusaSlicer writes a file name in underscore-delimited parts and puts the material in one of them,
// after the layer height: `L50_sealFlashlight_1_0.4n_0.2mm_PETG_MK4IS_8m.gcode`. The rule here is
// deliberately narrower than "a part that looks like a material":
//
//   - the parts are split on `_` (and on the spaces, slashes and backslashes a name may carry);
//   - a part is the layer height when it is digits and an optional fraction followed by `mm`;
//   - **the material is the part immediately after the layer height**, and only when it is a word
//     this build knows — a finite list, because the font has to draw it and a claim about the wrong
//     filament has to be one this build can stand behind;
//   - a `-CF` or `CF` suffix is part of the material (`PETG-CF`) and not a different one: it is
//     reported as it was written, and taken off before the two sides are compared, so a PETG file on
//     a PETG-CF spool is not called a mismatch.
//
// When no part can be recognised the file's material is **unknown** and this file says nothing about
// it. It does not guess from a word anywhere in the name: a file called `PETG_box.gcode` or
// `my_ABS_part.3mf` is a name, not a slicer's record, and a panel that cried mismatch on it would be
// wrong in the one message that has to be trusted. A mismatch is claimed only when both sides are
// known and their base materials differ.
package render

import (
	"strconv"
	"strings"

	"github.com/nothingmn/wled-printer-status/internal/printer"
)

const (
	// waitingColumns is the widest line this statement may be: 42 characters.
	//
	// It is the panel's own budget, not a style choice. The panel's optional lines are set at scale
	// one, where a glyph is five columns and one column of gap, so 42 characters are 251 of a
	// 256-column panel (layout.go's panelLineScale says the same thing from the other side). A line
	// longer than this is refused rather than clipped: half a word on a sign reads as a different
	// word, and "FILE SAYS PET" is not a material.
	waitingColumns = 42

	// waitingLines is how many lines the statement may take: two, which is what a 64-row panel
	// holds under its bar with room to breathe, and what the dialog's own budget is.
	waitingLines = 2

	// waitingSlack is how far below its target a nozzle may be before this build calls it heating,
	// in degrees.
	//
	// A heater holds itself a degree or two under its target as it regulates, and a panel that
	// flickered between "HEATING TO 240" and the print's name on half a degree would be a panel
	// that twitched. Half a degree is below anything a person would call hot enough, and above the
	// regulator's own noise.
	waitingSlack = 0.5

	// The two phrases. They are constants so that the budget above can be checked against them
	// rather than against a sentence typed in two places.
	waitingLoadedSuffix = " LOADED"
	waitingFilePrefix   = "FILE SAYS "
	waitingHeatingTo    = "HEATING TO "
	waitingForPrefix    = "FOR "

	// The two lines of the case the operator hit: a machine that has taken a job and reports no
	// spool at all. The first is the fact; the second says what the person standing there does
	// about it, and it is drawn only when the frame names a job — a busy machine with nothing on
	// the bed is not waiting for filament to start anything.
	waitingNoFilament = "NO FILAMENT"
	waitingLoadIt     = "LOAD IT TO START"

	// The two words for a machine that is not printing: the print is either still on the bed and
	// waiting on a person to resume it, or over because somebody stopped it. With a percentage beside
	// them when there is one, they are the whole statement — no file name, and no guess at why.
	waitingPaused  = "PAUSED"
	waitingStopped = "STOPPED"
)

// waitingMaterials is the finite list of materials this build will name from a file name: the
// abbreviations PrusaSlicer writes into its own file names, which are the abbreviations the printer
// reports for the same spool.
//
//nolint:gochecknoglobals // one closed list, read and never written.
var waitingMaterials = []string{
	"PLA", "PETG", "ABS", "ASA", "TPU", "FLEX", "PA", "PC", "PVA", "PVB", "HIPS", "CPE", "PP",
	"PEEK", "PEI", "POM", "TPE", "BVOH", "PVP", "PCTG", "PET",
}

// waitingCompositeSuffixes are the markers a material's name carries when it is filled, in the order
// they are tried: with its hyphen, and bare, because both spellings reach a file name.
//
//nolint:gochecknoglobals // one closed list, read and never written.
var waitingCompositeSuffixes = []string{"-CF", "CF"}

// Waiting is what a panel says instead of the print's own picture, and false when the panel should
// keep the picture it has.
//
// It answers from the frame alone — the machine's state word, the reason that decided the frame, the
// percentage, the material the printer reported, the job's name and the nozzle's two numbers — and
// reads no clock and no state, so the same frame always says the same thing.
//
// The order is the ladder: a paused or stopped machine first, because that is a fact about the whole
// job rather than about one of its stages; then a material mismatch; then no filament; then heating;
// then nothing. A dialog never reaches here at all — Decide answers `ReasonDialog` before it sets a
// progress reason, and the panel draws the dialog's own words before it asks this.
func (f Frame) Waiting() ([]string, bool) {
	if lines, ok := f.halted(); ok {
		return lines, true
	}

	// Two reasons answer here, and they are the same fact twice: a live job the light may not fill.
	// `starting` is a job whose progress this build can present and whose fill has not reached an
	// LED; `progress-unknown` is a job whose progress it cannot present at all — the frame where the
	// machine reports BUSY and no `/job/progress` path exists. The operator's own filament change
	// was the second of those, and 0.11.0 deliberately left it alone, so the panel said a file name
	// and nothing about the empty head in front of him.
	if f.Reason != ReasonStarting && f.Reason != ReasonProgressUnknown {
		return nil, false
	}

	loaded, loadedOK := materialWord(f.Panel.Material)
	declared, declaredOK := fileMaterial(f.Name)

	if loadedOK && declaredOK && materialBase(loaded) != materialBase(declared) {
		return waitingWithinBudget([]string{loaded + waitingLoadedSuffix, waitingFilePrefix + declared})
	}

	// No filament, before heating: a machine with an empty head is not heating towards a print it
	// cannot start, and the temperature it is holding is not the thing to tell a person about.
	// "Reports no material" is the machine's own silence — not a material this build does not know —
	// because a spool of something unlisted in the head is still a spool.
	if strings.TrimSpace(f.Panel.Material) == "" {
		said := []string{waitingNoFilament}

		if strings.TrimSpace(f.Name) != "" {
			said = append(said, waitingLoadIt)
		}

		if lines, ok := waitingWithinBudget(said); ok {
			return lines, true
		}
	}

	// Heating, when the machine has said both numbers and the nozzle is still climbing.
	nozzle := f.Panel.Nozzle
	if nozzle.Reported && nozzle.Target > 0 && nozzle.Now < nozzle.Target-waitingSlack {
		said := []string{waitingHeatingTo + wholeDegrees(nozzle.Target)}

		if loaded != "" {
			said = append(said, waitingForPrefix+loaded)
		}

		if lines, ok := waitingWithinBudget(said); ok {
			return lines, true
		}
	}

	return nil, false
}

// halted is the statement for a machine that is not printing: a print paused where it stands, or one
// that was stopped.
//
// It reads the frame's own state word rather than its reason, and that is the point of the field: a
// paused print arrives as `ReasonPausedFrozen` when this build has a percentage it may present and as
// `ReasonProgressUnknown` when it has not, and both are the same sentence to the person standing in
// front of the machine. The word is carried only on a frame whose readings may be presented as
// current — Decide fills it where it fills the panel's own facts — so a printer that has gone quiet
// says nothing rather than repeating the last word it said.
//
// Everything else answers nothing, deliberately. `PRINTING` has a green bar filling, `BUSY` has the
// waiting amber this package's other statements speak in, `ATTENTION` has a dialog, and `IDLE`,
// `READY`, `FINISHED` and `ERROR` are a wall of their own colour that means exactly one thing. A word
// on any of those would take information off the panel and put less back.
func (f Frame) halted() ([]string, bool) {
	switch f.State {
	case printer.StatePaused:
		return haltedLines(waitingPaused, f.Percent)
	case printer.StateStopped:
		return haltedLines(waitingStopped, f.Percent)
	case printer.StateIdle, printer.StateReady, printer.StatePrinting, printer.StateBusy,
		printer.StateFinished, printer.StateAttention, printer.StateError, printer.StateUnknown:
		return nil, false
	}

	return nil, false
}

// haltedLines is one word and its percentage as the panel draws them: on one line when the two fit
// together — `PAUSED 34%` — and as two lines when they do not, the word first.
//
// The two words this build says make at most twelve characters, so the joined line always fits and
// the split is a guard rather than a picture anybody sees today. It is written out anyway: the
// alternative is a word and a number that silently stopped fitting together, which would be a panel
// that dropped the percentage or refused the statement, and neither is what a person needs from it.
func haltedLines(word string, percent int) ([]string, bool) {
	if percent < 0 {
		return waitingWithinBudget([]string{word})
	}

	digits := strconv.Itoa(percent) + "%"

	if lines, ok := waitingWithinBudget([]string{word + " " + digits}); ok {
		return lines, true
	}

	return waitingWithinBudget([]string{word, digits})
}

// waitingWithinBudget is the lines when each of them fits the panel's width and there are no more
// than two, and false when one does not.
//
// It refuses the whole statement rather than shortening it: a line that does not fit is a sentence
// somebody wrote too long, and the honest pictures are the ones below this one — the heating line, or
// the job's own name. The test `TestTheWaitingStatementFitsThePanel` is what catches one before it
// ships.
func waitingWithinBudget(lines []string) ([]string, bool) {
	if len(lines) == 0 || len(lines) > waitingLines {
		return nil, false
	}

	for _, line := range lines {
		if line == "" || len([]rune(line)) > waitingColumns {
			return nil, false
		}
	}

	return lines, true
}

// fileMaterial is the material a job's file name declares, in the spelling the name used, and false
// when no part of the name is one this build recognises.
//
// The rule is the one the package comment states: the part immediately after the layer height, and
// only when it is a known material. The scan stops at the first layer height in the name, whether or
// not what follows it is a material — a name that puts something else in that place is not a name
// this build reads, and reading a later part instead would be inventing the slicer's format.
func fileMaterial(name string) (string, bool) {
	parts := strings.FieldsFunc(name, func(character rune) bool {
		switch character {
		case '_', ' ', '/', '\\':
			return true
		}

		return false
	})

	for index := 0; index+1 < len(parts); index++ {
		if !layerHeight(parts[index]) {
			continue
		}

		return materialWord(parts[index+1])
	}

	return "", false
}

// layerHeight reports whether one part of a file name is the layer height, as `0.2mm`, `0.25MM` or
// `04mm`: digits, an optional fraction, and the unit. Nothing else is accepted, because the layer
// height is the landmark this build finds the material by.
func layerHeight(part string) bool {
	body, found := strings.CutSuffix(strings.ToLower(part), "mm")
	if !found || body == "" {
		return false
	}

	dot := false

	for _, character := range body {
		switch {
		case character >= '0' && character <= '9':
		case character == '.' && !dot:
			dot = true
		default:
			return false
		}
	}

	return true
}

// materialWord is one material as this build names it: upper case, trimmed, and with a composite
// suffix kept, and false when it is not a material this build knows.
//
// The list is consulted on the base rather than on the whole word so that `PETG-CF` is a material and
// `PLA+` — which is not on the list — is not. Unknown is answered as unknown and never as "something
// close": the spelling of a material is the whole of what a panel is being asked to compare.
func materialWord(raw string) (string, bool) {
	word := strings.ToUpper(strings.TrimSpace(raw))
	if word == "" {
		return "", false
	}

	if knownMaterial(materialBase(word)) {
		return word, true
	}

	return "", false
}

// materialBase is a material's name with any composite suffix taken off, which is the form two
// materials are compared in: `PETG-CF` and `PETG` are the same base, and a spool of PETG-CF on a file
// that says PETG is not the mismatch this panel is for.
func materialBase(word string) string {
	upper := strings.ToUpper(strings.TrimSpace(word))

	for _, suffix := range waitingCompositeSuffixes {
		if base, found := strings.CutSuffix(upper, suffix); found && base != "" {
			if knownMaterial(base) {
				return base
			}
		}
	}

	return upper
}

// knownMaterial reports whether a base material name is one of the words this build knows.
func knownMaterial(base string) bool {
	for _, known := range waitingMaterials {
		if known == base {
			return true
		}
	}

	return false
}

// wholeDegrees is a temperature as a sign says it: `240` for 240, and `239.5` for a target that is
// not a whole number, because a panel that rounded the machine's own target would be showing a
// number nobody set.
func wholeDegrees(celsius float64) string {
	return strconv.FormatFloat(celsius, 'f', -1, 64)
}
