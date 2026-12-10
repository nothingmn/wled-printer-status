// Package render decides what a one-dimensional WLED strip should show for one
// printer.
//
// It answers one question: given what the printer reported, the moment to judge
// it at, and how many LEDs the strip has, what colour is the strip and how much
// of it is filled. Decide is a pure function — no socket, no clock, no state kept
// between calls — so its whole behaviour sits in one table and can be tested
// without a printer or a controller.
//
// What it does not do is say how to paint. Effects, animations, brightness,
// geometry, text and the choice of WLED tier are separate units, and several of
// their requirements are still open.
package render

import (
	"math"
	"strings"
	"time"

	"github.com/nothingmn/wled-printer-status/internal/printer"
	"github.com/nothingmn/wled-printer-status/internal/wled"
)

// The colours, one per condition the operator settled. Every state the host
// reports has one, and the two conditions the host has no word for have their
// own.
//
// Four of them are the same yellow on purpose. The operator gave yellow to "one
// that is either idle, or waiting for a color change", and this build puts BUSY
// and PAUSED beside them because a machine heating for a print it has taken and a
// print waiting on a person are both waiting rather than working. The strip cannot
// tell those four apart by colour; telling them apart is an animation's job, and
// there is no animation here.
//
// The dim colours are a third of their bright counterpart, computed rather than
// typed, so "dim red" is provably the error red and not a different red somebody
// picked at another time.
var (
	// ColourPrinting is the green of a printer that is printing and healthy.
	ColourPrinting = wled.RGB{R: 0, G: 170, B: 0}
	// ColourIdle is the yellow of an idle printer: nothing in progress.
	ColourIdle = wled.RGB{R: 210, G: 165, B: 0}
	// ColourAttention is the yellow of a printer waiting on a person, which is
	// where a filament change is reported. It shares ColourIdle's value: the
	// operator's word for both was "yellow".
	ColourAttention = wled.RGB{R: 210, G: 165, B: 0}
	// ColourBusy is the yellow of a printer heating or calibrating for a print it
	// has already taken.
	ColourBusy = wled.RGB{R: 210, G: 165, B: 0}
	// ColourPaused is the yellow of a paused print, frozen where it stopped.
	ColourPaused = wled.RGB{R: 210, G: 165, B: 0}
	// ColourError is the red of a printer in error. The operator asked for error
	// codes to map to hues of red; nobody has written the table of codes and their
	// hues, so every error shows this one red until that table exists.
	ColourError = wled.RGB{R: 200, G: 0, B: 0}
	// ColourFinished is the green of a job that completed, held until the next one.
	ColourFinished = wled.RGB{R: 0, G: 170, B: 0}
	// ColourStopped is the grey of a job that was stopped: neither success nor
	// failure, so neither green nor red.
	ColourStopped = wled.RGB{R: 80, G: 80, B: 80}
	// ColourReady is a dim green: ready to print, with nothing running.
	ColourReady = dimmed(ColourPrinting)
	// ColourUnknown is a dim blue. A printer that has said nothing must not look
	// like a verdict, so it gets neither green nor red nor yellow.
	ColourUnknown = dimmed(wled.RGB{R: 0, G: 60, B: 200})
	// ColourDisconnected is a dim red for a printer the host has no session for.
	ColourDisconnected = dimmed(ColourError)
	// ColourStale is a dim red for a printer that is connected but has said
	// nothing new for printer.StaleAfter. It is the same dim red as disconnected:
	// either way the reading is a memory, and a person needs to know that.
	ColourStale = dimmed(ColourError)
)

// dim is the fraction of each channel a dim colour keeps. A third on a strip is
// clearly the same hue and clearly weaker than the bright one.
const dim = 0.35

// dimmed returns colour at a third of its brightness.
func dimmed(colour wled.RGB) wled.RGB {
	return wled.RGB{
		R: uint8(float64(colour.R) * dim),
		G: uint8(float64(colour.G) * dim),
		B: uint8(float64(colour.B) * dim),
	}
}

// Reason names the rule that decided one Frame. It is short, machine-readable and
// meant for a log line or a test, never for a person looking at the light.
type Reason string

// The reasons a Frame can carry. Each names one rule of Decide, so a caller can
// tell "no job to show" from "a job whose progress this build cannot believe".
const (
	// ReasonDisconnected: the host holds no session for the printer.
	ReasonDisconnected Reason = "disconnected"
	// ReasonStale: the printer is connected but has reported nothing new for
	// printer.StaleAfter.
	ReasonStale Reason = "stale"
	// ReasonUnknownState: the printer said nothing, or a word this build has no
	// reading of.
	ReasonUnknownState Reason = "unknown-state"
	// ReasonNoLiveJob: the state is a real one with no job on the bed, so there is
	// no progress to show.
	ReasonNoLiveJob Reason = "not-a-live-job"
	// ReasonProgressUnknown: a job is running but the printer has not reported a
	// progress this build may present as current.
	ReasonProgressUnknown Reason = "progress-unknown"
	// ReasonProgress: the fill is the job's live progress.
	ReasonProgress Reason = "progress"
	// ReasonStarting: a live job whose fill has not reached a single LED — a print
	// the printer has taken and has not yet moved. Its range is the waiting yellow
	// and not the state colour, because a whole range in the printing green is what
	// a job that finished shows, and a print at 0 % must not be read as one.
	ReasonStarting Reason = "starting"
	// ReasonPausedFrozen: the fill is the progress a paused print stopped at.
	ReasonPausedFrozen Reason = "paused-frozen"
	// ReasonDialog: the machine is waiting on a person, and what the light shows
	// is that wait — the error colour, and on a panel the dialog's own words. A
	// dialog outranks every picture below it in Decide's order.
	ReasonDialog Reason = "dialog"
)

// Dialog is a dialog the printer is waiting on a person for, as a frame carries
// it: whether there is one, the firmware's own number for the problem, and the
// machine's heading and body when it sent them.
//
// It is a value with an Open flag rather than a pointer for the reason PanelFacts
// is a value: a Frame is compared with == in this package's tests and by the
// writer's "is this the same picture" check, and a pointer would make two frames
// that say the same thing unequal.
//
// A machine that sends only a number sends a Code and no words; that is the
// ordinary case, since the MK4's dialog carries a code and nothing else. Nothing
// here is filled in for it — the words for a number are package main's, written
// for this module, and a renderer that invented them would be a second table.
type Dialog struct {
	// Open reports that the machine is waiting on a person: the record carried a
	// dialog.
	Open bool
	// Code is the firmware's code for the dialog, as the machine sent it, and
	// empty when it sent none.
	Code string
	// Title and Text are the heading and the body of the machine's own screen, in
	// the machine's words, and empty when it sent neither.
	Title string
	Text  string
}

// Config is what the decision needs that the printer does not report.
type Config struct {
	// LEDs is how many LEDs the strip has, counted from the first. Zero or less
	// is a strip with nothing on it, and lights nothing.
	LEDs int
}

// Frame is what the strip should show at one moment: one colour, how much of the
// range carries the completed part of a job, and why.
type Frame struct {
	// Colour is the colour of the whole range. It is the state's colour even when
	// nothing is filled: an idle strip is yellow and a printer that has gone quiet
	// is dim red, because a strip that went dark would be saying something the
	// printer did not.
	Colour wled.RGB

	// Lit is how many LEDs, counted from the first, carry the completed part of
	// the job in Colour. Zero means there is no completed part to show, and then
	// the whole range is Colour: a bar of nothing would be indistinguishable from
	// a strip that is off, and a paused print at 0 % has the same answer.
	Lit int

	// Total is how many LEDs the range holds.
	Total int

	// Percent is the completed part of the job in whole percent, as this build may present it, and
	// **-1 when it has no percentage to present**: no job on the bed, no live reading, a printer
	// that has gone quiet, or a progress the guarded reading refused. It is not the same as zero —
	// a paused print at 0 % has a number and a printer that has said nothing does not — which is
	// why the absent value is negative rather than the field's zero.
	//
	// It is what a panel's layout draws in digits, and it is the same number Lit is computed from:
	// one reading, two ways of saying it.
	Percent int

	// Name is the name the printer gives the job, such as MK4IS_0.4n_0.2mm_PLA_MK4IS_1h52m.gcode,
	// and empty when there is none or when the reading is not live. It is the printer's own
	// string, unedited: what a panel can do with it — upper case, the characters the font holds,
	// the length that fits — is the layout's business and not this package's.
	Name string

	// Reason names the rule that fired.
	Reason Reason

	// State is the machine's own word for what it is doing — `IDLE`, `BUSY`, `PAUSED` and the rest —
	// and empty when the reading may not be presented as current or names a word this build does not
	// know.
	//
	// It is not the Reason and not the colour: the reason says which rule fired, and this says what
	// the printer said. A panel needs it because the colour cannot carry it — four states share the
	// same amber — and because the word a person has to read (`PAUSED`) cannot be derived from a
	// percentage. It is filled where the panel's own facts are filled, on the same condition: a state
	// word from a printer that has gone quiet is not a word about now.
	State string

	// Panel is the detail a panel's optional lines draw — how long is left, the two heaters,
	// the material and so on. A strip draws none of it and ignores the field entirely; it
	// travels on the frame so that everything which draws a panel draws it from one statement
	// of what the printer said, and the thumbnail beside the wall cannot disagree with it.
	//
	// It is empty unless the readings describe the printer now: see Decide.
	Panel PanelFacts

	// Dialog is the dialog the machine's screen is waiting on a person for, and Open is false
	// when it is waiting for nothing. While it is open the whole frame is that wait: the colour
	// is ColourError whatever the state says, nothing is filled, and a panel draws the dialog's
	// own words instead of the job.
	//
	// A panel cannot answer a dialog — its buttons are not drawn anywhere, and a picture is not a
	// button — so this is the picture saying what the problem is, for somebody who will walk over
	// and answer it at the machine.
	Dialog Dialog
}

// PanelFacts is what a panel's optional lines say that the frame's four own parts do not: how long
// is left, how long it has been printing, the two heaters, the material, the machine's name, and how
// far up the print the nozzle has got.
//
// Every field says whether it has a value, and none of them uses zero to mean "nothing": a duration
// of zero is a job with no time left, a target of zero is a heater that is off, and a Z of zero is a
// nozzle on the bed. So the two counts are -1 when the machine has said nothing — the same shape
// Percent uses — and the rest carry a flag.
//
// It is a value type with no pointers on purpose: a Frame is compared with == in this package's
// tests and by the writer's "is this the same picture" check, and two frames that say the same thing
// have to be equal.
type PanelFacts struct {
	// RemainingSeconds and PrintingSeconds are what the machine says is left and has been spent,
	// in whole seconds, and -1 when it has said nothing.
	RemainingSeconds int
	PrintingSeconds  int

	// Nozzle and Bed are the two heaters.
	Nozzle Degrees
	Bed    Degrees

	// Material is the short name of the filament in head "0", empty for a tool with nothing
	// loaded and for one that has said nothing.
	Material string

	// Printer is the machine's own name from the host's record. It is identity rather than a
	// reading, so it is here whenever the host knows it.
	Printer string

	// HeightMM is the nozzle's Z position in millimetres, and HeightReported says whether the
	// machine reported one — a sign cannot carry that meaning, because a head parked below the
	// bed reports a negative Z.
	HeightMM       float64
	HeightReported bool
}

// NoPanelFacts is a panel's facts with nothing in them: no count, no heater, no material and no
// position. It is what a frame carries when it was not built from a reading — the preview route's
// frame is one — and it exists so that the zero value of PanelFacts is never mistaken for a machine
// that said "zero seconds left".
func NoPanelFacts() PanelFacts {
	return PanelFacts{RemainingSeconds: noPercent, PrintingSeconds: noPercent}
}

// Degrees is one heater's temperature and the one it is heating to, in degrees Celsius.
//
// Reported says the machine gave both. A target of zero is a heater that is off, so a target that
// was never sent cannot be written as zero: the pair is reported or the line says nothing.
type Degrees struct {
	Now      float64
	Target   float64
	Reported bool
}

// withPrinter is facts with the machine's name on them: identity, which survives a silence, rather
// than a reading, which does not.
func withPrinter(facts PanelFacts, name string) PanelFacts {
	facts.Printer = name

	return facts
}

// panelFacts is the detail one snapshot carries, as a panel's lines read it.
//
// It reads the same guarded fields the percentage does, and it invents nothing: a path the machine
// has not published leaves its line with no value, and the line is then not drawn.
func panelFacts(snapshot printer.Snapshot) PanelFacts {
	facts := NoPanelFacts()
	facts.Material, facts.Printer = snapshot.Material.Value, snapshot.Name

	if snapshot.Job.Remaining.Known {
		facts.RemainingSeconds = int(snapshot.Job.Remaining.Value / time.Second)
	}

	if snapshot.Job.Printing.Known {
		facts.PrintingSeconds = int(snapshot.Job.Printing.Value / time.Second)
	}

	facts.Nozzle = degrees(snapshot.Nozzle)
	facts.Bed = degrees(snapshot.Bed)

	if snapshot.AxisZ.Known {
		facts.HeightMM, facts.HeightReported = snapshot.AxisZ.Value, true
	}

	return facts
}

// degrees is one heater's reading, and reported only when the machine gave both numbers.
func degrees(one printer.Temperature) Degrees {
	if !one.Now.Known || !one.Target.Known {
		return Degrees{}
	}

	return Degrees{Now: one.Now.Value, Target: one.Target.Value, Reported: true}
}

// Unfilled is the colour of the LEDs past Lit, when there is a bar to draw.
//
// It is not the colour of an empty range. With Lit at zero there is no completed
// part to mark a fill against, and the whole range is Colour (see Frame.Lit): a
// caller that painted Lit LEDs in Colour and nothing else would show a dark strip
// for an idle printer and for a printer that had gone quiet, which is the opposite
// of what those two are meant to say.
//
// PROVISIONAL. Q-15 is open: whether the remainder is off or a dim wash of the
// state colour was never decided by the operator, and this build takes off
// because it makes the boundary sharpest at any brightness. To take the other
// answer, replace the return below with "return dimmed(f.Colour)" — one line.
func (f Frame) Unfilled() wled.RGB {
	return wled.RGB{}
}

// Decide returns what the strip should show for one printer snapshot.
//
// The rules are applied in this order, and the order is the point: a printer that
// has gone quiet must not be mistaken for one that is printing, and the progress
// it last reported must not be shown as a bar still filling.
//
// The rule about silence, in one sentence: **staleness may only downgrade the picture
// while the printer's last word is one a later reading could overturn — a job on the
// bed, or a state that leaves its activity open — because a job that finished or was
// stopped is a fact silence cannot retract, and the picture keeps the colour it has.**
//
//  0. A dialog the machine is waiting on → ColourError, nothing filled, and the dialog
//     on the frame. It comes before everything, including silence: see the comment on
//     the rule itself. A panel draws the dialog's words from the frame rather than the
//     job's picture, and a light with no panel is the error colour alone.
//  1. Not connected → ColourDisconnected, nothing filled. Stale at at, and not
//     terminal → ColourStale, nothing filled. A terminal word — FINISHED or STOPPED —
//     is not downgraded by silence: the state's own colour stands and rule 5 gives it
//     no fill.
//  2. Otherwise the state's settled colour.
//  3. The fill is the snapshot's guarded live progress. If that reading refuses,
//     nothing is filled and the reason says so; no percentage is invented and none
//     remembered is reused.
//  4. A live job whose fill reaches no LED at all has not started moving: the range
//     is the waiting yellow and the reason says the print is starting. A whole range
//     in the state colour is what a job that finished shows, so a print at 0 % must
//     not be given it. From the first LED upwards the fill is the state colour and
//     the live progress, as before.
//  5. A state with no job on the bed fills nothing: idle, ready, finished,
//     stopped, unknown and an unrecognised word all show their colour alone.
//  6. A paused print keeps the fraction it stopped at, which is that same guarded
//     progress value, provided the reading is still live. A pause at 0 % is a paused
//     print rather than a starting one: it is stopped, not waiting to begin.
//
// at is the moment to judge the snapshot at, so a caller holding a snapshot can
// ask what the strip would have shown a moment later and a test needs no clock.
// It is never read from the process: there is no call to time.Now in this package.
func Decide(snapshot printer.Snapshot, at time.Time, cfg Config) Frame {
	total := cfg.LEDs
	if total < 0 {
		total = 0
	}

	// The absent forms of the panel's two counts are -1, not zero, from the first line: a frame
	// that says "0 seconds left" about a printer it cannot read is a lie, and the zero value of a
	// struct is exactly that. The printer's name is filled here too because it is the machine's
	// identity rather than a reading — a printer that has gone quiet is still that printer.
	frame := Frame{
		Total:   total,
		Percent: noPercent,
		Panel:   withPrinter(NoPanelFacts(), snapshot.Name),
	}

	// Rule 0 first, before the silence rules, and that order is a decision. A dialog is
	// not a reading that ages: the host re-reads the record every fifteen seconds, but a
	// dialog that simply stays up changes no value in the state tree, so a machine waiting
	// on a person for a minute looks stale by this package's own clock while it is doing
	// the one thing it can do — waiting. Silence from a printer with a dialog up is not
	// doubt about the dialog, so the bright error colour and the dialog's words stand, and
	// the dim red of a stale reading would be the light saying somebody has already
	// answered it.
	//
	// The fill and the job's own picture go: a bar of progress beside a machine that has
	// stopped to ask a question is a picture of something that is not happening.
	//
	// The colour is the **error state's**, taken from the same table every other state colour
	// comes from rather than typed in here: a dialog is drawn as ERROR is drawn, so a person who
	// has recoloured that row on the Colours screen gets that colour on the light. The driver
	// then resolves it through the store exactly as it resolves every other state's, which is
	// what makes this a reference to a state and not a red somebody picked in this package.
	if snapshot.Dialog != nil {
		colour, _ := ColourOf(printer.StateError)

		frame.Colour, frame.Reason = colour, ReasonDialog
		frame.Dialog = Dialog{
			Open:  true,
			Code:  snapshot.Dialog.Code,
			Title: snapshot.Dialog.Title,
			Text:  snapshot.Dialog.Text,
		}

		return frame
	}

	// Rule 1. Everything below is a claim about the printer now, and these
	// two conditions are the ones under which no such claim may be made.
	//
	// Silence only downgrades a word a later reading could overturn. A job that has
	// finished or been stopped is not such a word: nothing the printer could say next
	// would change that it finished, so a quiet printer means it has nothing new to say
	// and the finished green stays where it is. A live job going quiet is the opposite
	// case, and that is the whole point of ColourStale.
	if !snapshot.Connected {
		frame.Colour, frame.Reason = ColourDisconnected, ReasonDisconnected

		return frame
	}

	if staleAt(snapshot, at) && !snapshot.Terminal() {
		frame.Colour, frame.Reason = ColourStale, ReasonStale

		return frame
	}

	rule := ruleFor(snapshot.State.Value, snapshot.State.Known)
	frame.Colour = rule.colour

	// The panel's optional lines are filled here, in the one place that knows whether a reading
	// may be presented as current: a frame that says ColourStale or ColourDisconnected carries
	// none of them, and neither does a terminal word read out of a silence. That is the same rule
	// Percent keeps, one field over — a temperature from four minutes ago is not a temperature,
	// and a panel is the last place to say otherwise.
	current := !staleAt(snapshot, at)

	if current {
		frame.Panel = panelFacts(snapshot)
	}

	// The machine's own word travels beside those facts, and it keeps one rule more: a word a later
	// reading could overturn is carried only while the reading is current — a panel must not go on
	// saying `PAUSED` from a reading that went quiet — while a terminal word is a fact silence cannot
	// retract, exactly as the rule above treats its colour. So a stopped machine that has gone quiet
	// still says `STOPPED`, and a paused one that has gone quiet says nothing.
	if snapshot.State.Known && (current || snapshot.Terminal()) {
		frame.State = snapshot.State.Value
	}

	switch {
	case !rule.named:
		frame.Reason = ReasonUnknownState

		return frame
	case !rule.job:
		frame.Reason = ReasonNoLiveJob

		return frame
	}

	progress, ok := snapshot.LiveProgress()
	if !ok {
		// The guarded reading refused. Nothing is filled: 0 % would be a figure
		// nobody measured and 100 % a guess about a job that may not have started.
		//
		// The name still travels: it is a fact the printer reported about the job on
		// the bed, and a panel that can show which job it is knows something true even
		// while it knows no percentage. Percent stays -1, so no digits are drawn.
		frame.Reason = ReasonProgressUnknown
		frame.Name = jobName(snapshot)

		return frame
	}

	frame.Lit = lit(progress, total)
	frame.Percent = wholePercent(progress)
	frame.Name = jobName(snapshot)
	frame.Reason = ReasonProgress

	// A paused print is stopped where it stood, and a pause at 0 % is still a pause:
	// it keeps the frozen reading it had rather than becoming a print that is about
	// to move.
	if snapshot.State.Known && snapshot.State.Value == printer.StatePaused {
		frame.Reason = ReasonPausedFrozen

		return frame
	}

	// A live job whose fill reaches no LED has not started moving. Without this the
	// range would be the state colour in full — on a print at 0 % that is the whole
	// panel in the printing green, which is exactly what this build shows for a job
	// that has finished. It says "starting" in the waiting yellow instead: the colour
	// ColourIdle, ColourBusy, ColourPaused and ColourAttention already carry, so this
	// is the panel's state before the print began rather than a fifth hue.
	//
	// total > 0 because a range with no LEDs cannot show an indication of anything,
	// and a frame decided before the controller has said its length keeps saying what
	// the reading said.
	if frame.Lit <= 0 && total > 0 {
		frame.Colour = ColourIdle
		frame.Reason = ReasonStarting
	}

	return frame
}

// rule is what one state word means to the strip.
type rule struct {
	colour wled.RGB
	// job reports that a job is on the bed, so the fill may describe it.
	job bool
	// named reports that this build has a reading of the word at all.
	named bool
}

// ruleFor is the operator's table. It is a switch and not a package-level map so
// that no mutable table exists in this package: the only things Decide reads are
// its arguments and the colour values above.
//
// The four states with a job on the bed are the four internal/printer treats as
// live (BUSY, PRINTING, PAUSED, ATTENTION). Everything else — IDLE, READY,
// FINISHED, STOPPED, ERROR, UNKNOWN — has no progress to show, and a word this
// build has never seen is not assumed to have one.
func ruleFor(state string, known bool) rule {
	if !known {
		return rule{colour: ColourUnknown}
	}

	switch state {
	case printer.StatePrinting:
		return rule{colour: ColourPrinting, job: true, named: true}
	case printer.StateBusy:
		return rule{colour: ColourBusy, job: true, named: true}
	case printer.StatePaused:
		return rule{colour: ColourPaused, job: true, named: true}
	case printer.StateAttention:
		return rule{colour: ColourAttention, job: true, named: true}
	case printer.StateIdle:
		return rule{colour: ColourIdle, named: true}
	case printer.StateReady:
		return rule{colour: ColourReady, named: true}
	case printer.StateFinished:
		return rule{colour: ColourFinished, named: true}
	case printer.StateStopped:
		return rule{colour: ColourStopped, named: true}
	case printer.StateError:
		return rule{colour: ColourError, named: true}
	case printer.StateUnknown:
		return rule{colour: ColourUnknown, named: true}
	}

	return rule{colour: ColourUnknown}
}

// ColourOf is the colour this build draws one state word in, and false for a word it has no
// reading of.
//
// It exists for the editor's routes rather than for Decide: the state table a person edits
// (statetable.go) reports each state's effective colour beside whether that colour is the store's
// or this package's, and a second table of colours written out in the route would be a second
// statement of Appendix A that could disagree with this one. The table and this code are the same
// statement — docs/product-requirements.md Appendix A says so — so the route asks this package.
//
// The two conditions the host has no word for are not here: they are ColourDisconnected and
// ColourStale, and they are computed from a reading rather than from a state word, so a caller
// that wants them names them.
func ColourOf(state string) (wled.RGB, bool) {
	held := ruleFor(state, true)

	return held.colour, held.named
}

// staleAt reports whether the newest fact in the snapshot is older than
// printer.StaleAfter at the moment asked about, or whether it never had one.
//
// It re-applies the rule internal/printer applies rather than only trusting
// snapshot.Stale, because at may be later than the moment the snapshot was taken:
// a snapshot kept for a minute is a minute older than it says, and a caller that
// kept one across a silence would otherwise show a green strip for a printer that
// stopped answering.
func staleAt(snapshot printer.Snapshot, at time.Time) bool {
	if snapshot.Stale || snapshot.LastChange.IsZero() {
		return true
	}

	return at.Sub(snapshot.LastChange) > printer.StaleAfter
}

// noPercent is Frame.Percent when there is no percentage to present. It is negative so that the
// field's zero stays the honest 0 % of a print that has not moved.
const noPercent = -1

// wholePercent is a progress figure as the whole percent a panel's digits show.
//
// It rounds rather than floors, which is the opposite of lit's choice and for the reason the unit
// differs: an LED of a 48-LED strip is over two percent, so flooring keeps the bar from claiming
// more than the printer said, while a digit is the number itself and a panel that showed "40 %" for
// 40.6 is a display rounding a reading — which is what a percentage is. The bar and the digits can
// therefore differ by the one unit between them, and the digits are what a person quotes.
//
// A figure outside 0..100 is clamped rather than refused, as lit clamps it: a firmware that reports
// 101 % must not put an unreadable number on a panel.
func wholePercent(progress float64) int {
	if !(progress >= 0) {
		// NaN, as well as the negative a firmware should never send.
		return 0
	}

	return int(math.Round(min(progress, 100)))
}

// jobName is the name the printer gives the job on the bed: the name it shows for the file when it
// reports one shortened, and otherwise the file's own name without its directory.
//
// Empty when the printer has reported neither, which is a printer that has not said what it is
// printing and not a job without a name.
func jobName(snapshot printer.Snapshot) string {
	if display := strings.TrimSpace(snapshot.Job.Display.Value); display != "" {
		return display
	}

	path := strings.TrimSpace(snapshot.Job.Path.Value)
	if path == "" {
		return ""
	}

	if slash := strings.LastIndexAny(path, `/\`); slash >= 0 && slash+1 < len(path) {
		return path[slash+1:]
	}

	return path
}

// lit is how many of total LEDs a progress figure fills.
//
// PROVISIONAL. Q-17 is open: floor or nearest. This build floors, so the bar never
// claims more than the printer reported — at 99.9 % of 48 the strip shows 47, not a
// bar that looks finished a moment early. To take the other answer, replace the
// math.Floor call with math.Round — one call.
//
// A percentage outside 0..100 is clamped rather than trusted: a firmware that
// reports 101 must not light an LED that does not exist.
func lit(progress float64, total int) int {
	if total <= 0 || !(progress > 0) {
		// !(progress > 0) is false for NaN as well as for zero and negatives.
		return 0
	}

	if progress >= 100 {
		return total
	}

	filled := int(math.Floor(progress / 100 * float64(total)))
	if filled > total {
		return total
	}

	return filled
}
