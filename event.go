// The event layer: what happened, as opposed to what is happening.
//
// Every frame this module has ever written is a function of the printer's state at the moment
// it was decided. Green while it prints, a bar as the job moves, the finished colour once it
// has finished, and the same picture again a minute later because a controller that rebooted
// needs it. That is a status display, and it is the right thing for the ninety-nine minutes of
// an hour in which nothing changes.
//
// It cannot say the one thing a person actually wants from a light across a room: that
// something *just happened*. A whole panel in the finished green looks exactly the same in the
// first second of a finished print as it will at dinner time; the transition — the moment worth
// noticing — is the one thing a frame cannot carry, because a frame does not know what came
// before it. An event does: it is a function of the two states, not of one.
//
// So this file is one step of that: a decision from (the state the printer was in, the state it
// moved to, the controller's geometry) to (a picture, a duration), and the writer's machinery
// for holding that picture for its duration and then going back to the frame it would have
// shown. Nothing here reads a clock: the writer stamps the deadline from its own, which is what
// lets a test move an hour through an event without waiting for one.
//
// # The word is drawn in pixels, and that is a correction
//
// The first build used WLED's own Scrolling Text effect (id 122) and put the word in the
// segment's name, which is the only string that effect can draw. On the operator's panel it
// does not honour the segment it is given: four different groupings, every parameter named, and
// each attempt lit only the first few columns on the left of the 256-wide panel — the operator
// watched all four and reported the same fragment. The second build drew the word itself and
// sent it one LED at a time through a JSON state body, which this firmware accepted and didn't
// draw — four bodies, 200 each, nothing lit. So the word is not a name and not an effect any
// more: it is a glyph table this repository owns (internal/text), rasterised onto the panel by
// this package, and pushed as pixels over DDP (pixels.go). Nothing in this file asks a
// controller to draw anything, and nothing sends a picture over the JSON API.
//
// The name is still written once per event, by the body that establishes the panel, because
// it is how /json/state says which picture the panel is holding and a datagram cannot carry a
// string. The steady frame that takes the light back clears it, so that no word outlives its
// own hold — see stripSegments in drive.go.
//
// The list is deliberately one entry long. Print start and a filament change are both wanted
// and neither has an animation or a duration decided, and inventing either would be a product
// decision made quietly in a code change. What one entry needs is written on eventFor.
package main

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/nothingmn/wled-printer-status/internal/render"
	"github.com/nothingmn/wled-printer-status/internal/text"
	"github.com/nothingmn/wled-printer-status/internal/wled"
)

const (
	// finishedWord is what the panel spells out when a print completes.
	//
	// Every character of it has to be in internal/text's font, which holds the capitals, the
	// digits, a space, a full stop, a hyphen and a percent sign. A word outside that set is
	// refused by the rasteriser rather than drawn short.
	finishedWord = "FINISHED"

	// finishedWordScale is how many pixels of the panel one pixel of the glyph table becomes.
	//
	// At 5, the eight glyphs and their seven one-pixel gaps are 47 glyph columns, so the word is
	// 235 pixels across and 35 down — 5*47 and 5*7. The operator's panel is 256x64, which leaves
	// 21 columns and 29 rows of slack, so the word sits at column 10 and row 14 with room above
	// and below it; 35 pixels of height on a panel 64 high is the "letters you can read from a
	// doorway" this is for. internal/text's tests hold that arithmetic. A panel too small for it
	// is given no word rather than a smaller or a clipped one — see eventFor.
	finishedWordScale = 5

	// finishedEventHolds is how long the word holds the light before the steady finished
	// frame takes it back: one minute.
	//
	// Chosen by this seat, not settled with the operator, and named here so that it is one
	// line to change. A minute is long enough that somebody who looks up when the printer
	// stops sees the word rather than a green panel, and short enough that the panel is not
	// still saying FINISHED an hour later — the steady frame already says a job finished,
	// and it is the picture the light is meant to rest in. It is also inside the write
	// budget by construction: the event's own writes are one painting when it starts and one
	// when it ends, however long it holds.
	//
	// It is also the preview routes' default hold, because a preview that held for a
	// different length than the event would be telling the operator about a look he will not
	// get.
	finishedEventHolds = time.Minute

	// previewHoldCeiling is the longest hold POST /preview-finished and POST /preview-pattern
	// will run for a caller who asks: five minutes.
	//
	// The operator's need is three, with room to walk to the panel and look without racing
	// the clock, so the ceiling is above that and not far above it. The point of a ceiling at
	// all is the accident: a preview takes the light away from the printer's own picture for
	// as long as it runs, so a hold of an hour typed as a number of seconds is a status
	// display that stops being one, and the person who typed it is looking at the panel, not
	// at the route. Past it the request is refused by name rather than clamped, because a
	// hold silently shortened to five minutes would be a look the caller was told he had and
	// did not.
	previewHoldCeiling = 300 * time.Second
)

// ErrHoldOutOfRange is a hold that is not a length these routes will run: not a whole number of
// seconds, not positive, or past previewHoldCeiling.
//
// It is a refusal rather than a clamp, and it says what the range is, because the caller is a
// person who is about to walk away from the keyboard: the one thing he must not be given is a
// hold that is not the one he asked for.
var ErrHoldOutOfRange = errors.New("the hold is not a length this module will run")

// holdFrom is how long the event a preview fires should hold the light.
//
// Absent, it is finishedEventHolds, which is what the routes did before there was a parameter at
// all and what the printer's own event still does. Given, it is a whole number of seconds between
// one and previewHoldCeiling; anything else is ErrHoldOutOfRange rather than a guess, and the
// sentence names both the default and the ceiling so that a caller who guessed wrong can fix it
// without reading this file.
func holdFrom(r *http.Request) (time.Duration, error) {
	given := strings.TrimSpace(r.URL.Query().Get("hold"))
	if given == "" {
		return finishedEventHolds, nil
	}

	seconds, err := strconv.Atoi(given)
	if err != nil {
		return 0, fmt.Errorf("%w: %q is not a whole number of seconds; it defaults to %d and may not exceed %d",
			ErrHoldOutOfRange, given, int(finishedEventHolds/time.Second), int(previewHoldCeiling/time.Second))
	}

	if seconds < 1 || seconds > int(previewHoldCeiling/time.Second) {
		return 0, fmt.Errorf("%w: %d seconds is outside it; it defaults to %d and may not exceed %d",
			ErrHoldOutOfRange, seconds, int(finishedEventHolds/time.Second), int(previewHoldCeiling/time.Second))
	}

	return time.Duration(seconds) * time.Second, nil
}

// percentFrom is the progress a preview of the composed panel asks for: a whole number 0 to 100,
// and required.
//
// Required rather than defaulted, unlike hold. A hold has an answer the event itself gives — its
// own minute — while a progress has none: a picture drawn at no progress at all would be a panel
// with no digits and no bar, which is not a preview of anything the printer will do. And a caller
// who typed `precent=41` must be told that nothing was drawn from it, rather than shown a picture
// that quietly ignored the parameter.
func percentFrom(r *http.Request) (int, error) {
	given := strings.TrimSpace(r.URL.Query().Get("percent"))
	if given == "" {
		return 0, errors.New("percent is required: it is the progress to draw, as a whole number 0 to 100")
	}

	value, err := strconv.Atoi(given)
	if err != nil {
		return 0, fmt.Errorf("percent is %q, and it is a whole number 0 to 100", given)
	}

	if value < 0 || value > 100 {
		return 0, fmt.Errorf("percent is %d, and a percentage is 0 to 100", value)
	}

	return value, nil
}

// finishedWordBackground is what the panel is painted behind the word.
//
// It is the colour the steady frame already gives the part of the range a job has not filled,
// read from render rather than written out here so that the two pictures cannot drift: the
// event stands in front of that picture, and a background of a different colour would be the
// light changing twice for one thing. Today that colour is black.
//
//nolint:gochecknoglobals // one value, computed once from the renderer's own rule.
var finishedWordBackground = render.Frame{}.Unfilled()

// The refusals a preview answers with, so that the route can tell them apart without reading a
// sentence. Both mean "this light cannot show the word", and they are separate because what the
// operator does about each is different: one is a setting, and one is the hardware it names.
var (
	// ErrPreviewBorrowedSegment means this writer drives one segment of a controller somebody
	// else also drives. An animation nobody asked for is the one thing a zone's owner would not
	// have agreed to, so the preview refuses exactly where the event itself refuses.
	ErrPreviewBorrowedSegment = errors.New("the module is driving a borrowed segment, and an animation is not something it puts on a light somebody else is using")

	// ErrPreviewNotDrawable means the controller cannot show this word: it reported no matrix,
	// so it is a strip, or its panel is too small for the word at finishedWordScale.
	ErrPreviewNotDrawable = errors.New("this light cannot carry the word")
)

// event is one thing the printer did, as the light shows it: a word, the colour it is drawn in,
// and how long it holds the light before the steady frame comes back.
//
// It is a value and not a func, so that the decision that makes one is pure and a test can
// compare two of them. The writer, not this type, decides when the hold started.
//
// # A pattern is an event too, with no word in it
//
// The diagnostic ladder — solid, border, quarters — travels the writer's event path unchanged: it
// is stored in the same slot, painted by the same painter, repeated once a second and handed back
// by the same deadline. The only difference is where the pixels come from, and that is what
// pattern is: when it is set, the picture is laid out by pattern.go and word and colour are not
// used at all. Keeping them in one type rather than adding a second path is deliberate — the
// repeat, the hold, the hand-back and the refusal of a borrowed segment are the parts that cost
// measurements, and a second path would be a second place for them to be wrong.
type event struct {
	// word is what the panel is asked to spell, in the font internal/text carries. paintEvent
	// rasterises it; no controller is asked to draw a string. It is empty on a pattern event.
	word string
	// pattern is the name of a diagnostic picture to draw instead of a word — one of solid,
	// border and quarters, as pattern.go holds them. It is empty on the finished word, which is
	// the only event the printer itself fires.
	pattern string
	// preset is the name of one of the light's own presets, run for the moment's length and then
	// put back. It is empty on every other kind of event.
	//
	// This is the one picture this module does not draw: a preset carries its own segments,
	// brightness and LED map, so the light renders it and the module only names it
	// (docs/product-requirements.md §2.3, docs/design/v2/events/). What the module owes is the
	// capture before it runs and the give-back after — see writer.takeLight and writer.giveLightBack.
	preset string
	// plain is a frame drawn as the normal segments write, whole light in one colour, instead of
	// as pixels: the picture a moment shows when what it says is a colour.
	//
	// It is not a second composer. A colour needs no pixels — one JSON body carries it, and this
	// firmware keeps a body until something writes another — so it goes through the writer's own
	// paint, which is the path the steady frame takes, borrowed zone and all.
	plain *render.Frame
	// colour is what the word's lit pixels are drawn in. Every other pixel of the panel is
	// finishedWordBackground for the length of the hold. Unused by a pattern, which carries a
	// colour per pixel.
	colour wled.RGB
	// holds is how long the word keeps the light, and zero for a moment that holds until the
	// state it was fired for moves.
	holds time.Duration
	// state is the state this event was fired for, which is what a hold with no deadline ends on.
	// It is stamped by the driver that fired it rather than read from the writer's standing scene:
	// the scene is whatever tick arrived last, and an event taken one tick later would end on the
	// transition that caused it. Empty on the preview routes, which are not about a state.
	state string

	// picture is the composed panel frame this event draws instead of a word: the operator's
	// layout, the frame it draws, and the moment its rotation is read at. It is nil for the word
	// and for the patterns.
	//
	// It is here rather than in a second path through the writer because everything expensive
	// about an event is the machinery around the picture — the establishing body, the
	// once-a-second repeat that keeps live mode alive, the deadline and the hand-back — and a
	// second path would be a second place for each of those to be wrong. A preview of the panel's
	// own picture is therefore an event like the word is, and the steady picture a printing panel
	// holds is painted by the same function (writer.paintEvent) the preview goes through.
	picture *panelPicture
}

// label is what this event is called in a log line and on the segment the establishing body
// writes: the word, or the pattern's name, or — for a composed frame — the one word a log line can
// say about a picture that changes once a second.
//
// One name for all three because they are the same fact — which picture the panel is holding — and
// the log line, the /json/state name and the route's own parameter then all say the same word. A
// composed frame's establishing body clears the name instead of writing one (see paintEvent), so
// this string reaches the log and never the controller's segment.
func (ev event) label() string {
	switch {
	case ev.picture != nil:
		return "composed"
	case ev.preset != "":
		return ev.preset
	case ev.plain != nil:
		return "colour"
	case ev.pattern != "":
		return ev.pattern
	}

	return ev.word
}

// noun is what kind of picture this event is, for a sentence a person reads: "word", "pattern",
// "picture", "preset" or "colour".
func (ev event) noun() string {
	switch {
	case ev.picture != nil:
		return "picture"
	case ev.preset != "":
		return "preset"
	case ev.plain != nil:
		return "colour"
	case ev.pattern != "":
		return "pattern"
	}

	return "word"
}

// needsAPanel reports whether this picture is drawn as a rectangle and nothing else: a word
// rasterised across one, or a composed frame whose bar is a band of rows.
//
// A pattern is not one of them, and that is the whole of why a strip can be diagnosed: its pixels
// are laid out along the run instead (see pattern.go), so the same ladder runs on a 48-LED strip
// and on a 256x64 panel.
func (ev event) needsAPanel() bool {
	return ev.picture != nil || (ev.pattern == "" && ev.plain == nil && ev.preset == "")
}

// wholeLight reports whether showing this event means taking the whole light: pixels, a word, a
// pattern, a composed picture or a preset all do, and a plain colour does not.
//
// It is the rule fire and preview both refuse on, written once. A borrowed zone is a segment of a
// light somebody else drives, and an animation nobody asked for is the one thing its owner would not
// have agreed to — but a colour is what this module borrowed the zone to show, so a moment that
// shows a colour is the module's normal business there.
func (ev event) wholeLight() bool {
	return ev.picture != nil || ev.preset != "" || ev.pattern != "" || ev.word != ""
}

// bodyColour is the colour the establishing body leaves segment 0 in: the frame's own colour for a
// composed picture, and the dark background for a word or a diagnostic pattern.
//
// A composed picture is a frame the driver decided — a dialog's red, a printing green — and /status
// publishes that frame's colour for the binding. The panel's own segment has to be left in that
// colour, or one frame reaches two lights in two colours: a strip given the frame over JSON, and a
// panel given something no frame ever decided. The pixels still carry the picture and the layout's
// own background is still the background; this is the colour the panel rests in when realtime ends,
// and a person walking past a panel whose stream was lost should see the state the printer is in
// rather than a hole.
//
// A word or a pattern is not a frame: its pixels are the state's colour on the dark background,
// /status reports the frame the state is in and not the word, and painting the whole panel a bright
// colour underneath a word would be this function inventing a picture nobody decided.
func (ev event) bodyColour() wled.RGB {
	if ev.picture != nil {
		return ev.picture.frame.Colour
	}

	return finishedWordBackground
}

// segmentName is what the establishing body calls segment 0: the word this event spells, or the
// pattern's name, and nothing at all for a composed frame.
//
// Nothing, because a composed frame is not a word: a name on that segment is a string a controller
// may later draw with a text effect, and this firmware keeps a name through a body that does not
// mention one — the failure §5.13 records, where "FINISHED" outlived its own event. The word keeps
// its name because /json/state then says which word the panel is holding, which is the one thing
// this transport cannot say for itself. A plain colour and a preset are not words either, and their
// own delivery paths do not write an establishing body at all.
func (ev event) segmentName() string {
	if ev.picture != nil || ev.plain != nil || ev.preset != "" {
		return ""
	}

	return ev.label()
}

// draw is the picture this event puts on the panel: a composed frame when it carries one, a
// diagnostic pattern when it carries one of those, and otherwise the word rasterised in the event's
// colour on the event's background.
//
// It returns the pixels rather than painting them, so that the one function that decides where a
// word sits is internal/text, the one function that decides where a layout puts its parts is
// layout.go, and the one function that decides what a pattern looks like is pattern.go. The painter
// only carries the result.
//
// at is the moment the picture is drawn at, and only a composed frame reads it: its rotation is a
// function of the clock, so a hold that lasts two minutes draws the name and the digits in turn
// rather than freezing whichever half it started on. The picture is copied before the moment is
// written into it, so that drawing is pure however many goroutines hold the event.
func (ev event) draw(geometry panel, at time.Time) ([]wled.RGB, error) {
	if ev.picture != nil {
		picture := *ev.picture
		picture.at = at

		return picture.draw(geometry)
	}

	if ev.pattern != "" {
		return patternFrame(ev.pattern, geometry)
	}

	if _, err := text.Place(ev.word, finishedWordScale, geometryOf(geometry)); err != nil {
		return nil, err
	}

	lit, err := text.Raster(ev.word, finishedWordScale, geometryOf(geometry))
	if err != nil {
		return nil, err
	}

	return wordFrame(geometry, lit, ev.colour), nil
}

// finishedWordEvent is the picture a completed print is given, and the one the preview route
// fires. It is a function, and both paths call it, so that what an operator previews is
// provably what his panel will do when the print ends.
func finishedWordEvent() event {
	return event{word: finishedWord, colour: render.ColourFinished, holds: finishedEventHolds}
}

// The event list is the moment table's, and it lives in momenttable.go and moments.go: which pairs
// of state words are a moment (momentFor), what one binding's row for that moment shows
// (momentEvent), and how the writer holds it (this file).
//
// There used to be one special case here — PRINTING to FINISHED gives the word FINISHED in the
// finished green for a minute — and it was the finished moment written twice: once as this case and
// once as momentDefault's row. The case is gone and the row is the statement. What the row says is
// exactly what the case said, which is what makes the change invisible on the light: an install that
// never opens the Events screen fires the same word, in the same colour, for the same minute.
//
// The rules the case carried are the rules the moment table keeps, and each is still pinned by a
// test:
//
//   - A controller that reported no matrix cannot carry a word, so a Word moment there is its colour
//     instead — §2.3's locked fallback, and what the case did by refusing outright.
//   - A panel too small for the word at finishedWordScale gets the colour for the same reason: a
//     smaller, broken or clipped word is a decision nobody made. The preview route still says the
//     size out loud, because a person who asked for the word deserves the sentence.
//   - Only a transition is a moment. A restart is not one — the driver's first look is a baseline —
//     and a state that stood still is not twenty moments.
//   - A pause that ends in a finish is not a moment: nobody has said whether a job that was paused
//     and then completed should celebrate, and momentFor has no pair for it rather than a guess.

// showsNothing reports whether this event asks for no picture at all, which is what a moment whose
// `shows` is Nothing becomes.
func (ev event) showsNothing() bool {
	return ev.picture == nil && ev.preset == "" && ev.plain == nil &&
		ev.pattern == "" && ev.word == ""
}

// holdPhrase is a hold as a log line says it: a length, and "as long as its state lasts" for a moment
// that has none.
func holdPhrase(holds time.Duration) string {
	if holds <= 0 {
		return " as long as its state lasts"
	}

	return " for " + holds.String()
}

// geometryOf is a panel as the rasteriser reads one, so that the one place that decides where a
// word sits is internal/text and this package only says how big the light is.
func geometryOf(geometry panel) text.Geometry {
	return text.Geometry{Width: geometry.width, Height: geometry.height}
}

// heldEvent is one event the light is showing: the event, the moment its hold ends, and whether
// its body has actually reached the controller.
//
// It lives on the writer's own goroutine and is never touched by another, which is why it needs
// no lock — and why until is stamped there rather than where the event was fired: the clock a
// test moves is the writer's.
type heldEvent struct {
	event
	until   time.Time
	painted bool

	// state is the state the driver was showing when this event was taken, which is what a hold with
	// no deadline ends on: a moment fired for a pause holds until the state word moves, and that is
	// the one thing that makes "until it resumes" a rule rather than a guess.
	state string

	// took is the whole light as it was found, for the one kind of event that does not draw its own
	// picture: a preset. It is given back when the hold ends, when a newer event takes the hold, when
	// a pause switches the light off and when the writer stops — see giveLightBack.
	took *takenLight

	// frame is the picture the panel was given when the hold started, and repush is when the
	// next repeat of it is due. A still picture has to outlive the controller's own realtime
	// hold, so it is pushed again every repeat for as long as the hold lasts — see pixels.go for
	// the rate and the arithmetic behind it.
	frame  []wled.RGB
	repush time.Time

	// pushFails counts repeats this hold has failed, so that a controller which has stopped
	// taking datagrams costs one line and not one a second. The hold continues: the picture
	// may still be on the panel, and the frame after the event is where a dead controller is
	// reported.
	pushFails int
}

// standingState is the state a scene says it is showing, and empty for no scene at all.
func standingState(standing *scene) string {
	if standing == nil {
		return ""
	}

	return standing.state
}

// holdLeft is how long this hold has left, and false when it is over.
//
// A hold with a deadline is over when the clock passes it. A hold with none — a moment whose `for`
// is `forever` — is over when the state it was fired for has moved, which is what the screen's
// "until it resumes", "until it is cleared" and "until it answers" mean; it reports the next repeat
// as what is left so that the loop wakes to keep a pushed picture alive without spinning.
func (h *heldEvent) holdLeft(now time.Time, standing *scene) (time.Duration, bool) {
	if h.until.IsZero() {
		if standing != nil && standing.state != h.state {
			return 0, false
		}

		return pixelRepeat, true
	}

	left := h.until.Sub(now)

	return left, left > 0
}

// fire offers one event to the writer and never waits for it, the way submit offers a frame.
//
// Two things are decided here rather than in paintEvent, and both are rules rather than
// conveniences:
//
//   - **A borrowed segment is never given a picture nobody asked for.** The module was pointed at
//     one zone of somebody else's controller to show a progress colour in, not to perform in. An
//     animation is unrequested — the operator asked for it on his own panel, and a zone of his desk
//     light is not that panel — and on a controller other people and processes also write to, the
//     safest place for a picture nobody asked for is nowhere. So the event stops here, before it is
//     stored, and says so once. A **plain colour** passes: colouring the zone is what this module
//     borrowed it for, so a moment that shows a colour is not an animation there.
//   - **Nothing is queued.** One slot, latest wins, exactly like a frame: two events in quick
//     succession are one event, and the newer one is the true account of what the printer did.
func (w *writer) fire(ev event) {
	if w.segment != nil && ev.wholeLight() {
		w.logf("%s: the %q event was not drawn: segment %d on %s is borrowed, and an animation is not something this module puts on a light somebody else is using",
			name, ev.label(), *w.segment, w.where)

		return
	}

	if w.fired.Swap(&ev) != nil {
		// An event was already waiting and the ring that put it there is still pending: a
		// second ring would buy nothing and would outlive the look it asked for.
		return
	}

	select {
	case w.wake <- struct{}{}:
	default:
	}
}

// preview fires one event now, on the operator's behalf, and says whether the light will show
// it. The four POST /preview-* routes are the only callers.
//
// It is the same event the printer's own transitions fire — finishedWordEvent, not a copy of it —
// so that looking at the preview tells a person what his light will do when the print ends, rather
// than what some other picture would look like.
//
// It refuses, with a typed error the route turns into a code, exactly the cases in which the light
// cannot be asked for the picture:
//
//   - a borrowed segment, for the reason fire gives: somebody else's light is not this module's
//     to animate;
//   - a light that has said nothing about how many pixels it drives, so there is nowhere to draw;
//   - a word or a composed picture on a controller that reported no matrix, which is a strip. A
//     pattern is not refused there: a strip is one run of pixels and pattern.go lays the same
//     picture along it, because the ladder is the instrument that says whether anything is lit and
//     a strip has to be testable;
//   - a word or a picture that does not fit the geometry it is drawn at, refused here rather than
//     after the event has been offered to the writer.
//
// What it does not do is write anything itself. It stores the event in the writer's one slot
// and rings the writer's bell, so the pixels go out on the writer's own goroutine — behind the
// same gate, the same backoff and the same one-line-per-widening failure log as every other
// write. A preview therefore cannot reach the controller in a way a real event could not, and
// it cannot outlast the hold, because the writer's own deadline is what ends it.
//
// It stores rather than swapping the way fire does: a preview is something a person just asked
// for, so it replaces an event that was waiting rather than being dropped because the printer
// happened to fire one a moment earlier. If an event is on the light at that moment, this one is
// taken when that hold ends, and the reporter is told the light took it.
func (w *writer) preview(ev event) error {
	if w.segment != nil {
		return fmt.Errorf("%w: segment %d on %s", ErrPreviewBorrowedSegment, *w.segment, w.where)
	}

	geometry := w.paintPanel()
	if !geometry.sized() {
		return fmt.Errorf("%w: %s has not said how many pixels it drives, so a %s has nowhere to be drawn",
			ErrPreviewNotDrawable, w.where, ev.noun())
	}

	if ev.needsAPanel() && !geometry.matrix() {
		return fmt.Errorf("%w: %s reported no matrix, and a %s needs a two-dimensional panel",
			ErrPreviewNotDrawable, w.where, ev.noun())
	}

	// The picture is laid out here and thrown away — 16,384 pixels once per request — so that
	// a word which does not fit, a pattern this build does not hold, or a layout whose bands do
	// not fit this panel, is refused before the event is stored rather than after it has been
	// offered to the writer. The painter lays it out again on the writer's own goroutine; the
	// cost is one frame per preview, which is the cheapest thing in this file.
	if _, err := ev.draw(geometry, w.now()); err != nil {
		return fmt.Errorf("%w: %w", ErrPreviewNotDrawable, err)
	}

	w.fired.Store(&ev)

	select {
	case w.wake <- struct{}{}:
	default:
	}

	return nil
}

// takeEvent moves a fired event into the light, stamped with the moment its hold ends.
//
// The deadline is measured from when the writer takes the event and not from when it was fired:
// the interval between the two is one tick at most, and a hold that started while the previous
// paint was still in flight would be a hold nobody could name a length for. A hold with no length —
// a moment whose `for` is `forever` — is stamped with no deadline at all, and ends when the state it
// was fired for moves (see holdLeft).
//
// A light a preset moment took is given back before a newer event takes the hold, because the
// capture lives on the hold: overwriting it would leave the operator's light running a moment's
// preset with nothing left that knows what was there before.
func (w *writer) takeEvent(ctx context.Context) {
	fired := w.fired.Swap(nil)
	if fired == nil {
		return
	}

	if w.held != nil && w.held.took != nil {
		w.giveLightBack(ctx, w.held.took)
	}

	until := time.Time{}
	if fired.holds > 0 {
		until = w.now().Add(fired.holds)
	}

	state := fired.state
	if state == "" {
		state = standingState(w.standing.Load())
	}

	w.held = &heldEvent{event: *fired, until: until, state: state}

	// An event takes the light from a state table's word. The word is re-established when the event's
	// hold ends — `speak` finds the state still carrying it — and leaving it recorded as up would have
	// the next repeat push pixels over an establishing body that named the event instead, which is a
	// segment whose name and picture disagree.
	w.spoken = nil
}

// deliverEvent paints one event and reports what happened to the status route, so that a light
// which took the word and a light which refused it are distinguishable without looking at the
// panel.
//
// The frame that went out is kept on the hold, because the hold pushes that same frame again
// every pixelRepeat until it ends: the picture does not move, and only its repetition is what
// keeps the panel drawing it.
func (w *writer) deliverEvent(ctx context.Context, ev event) error {
	switch {
	case ev.preset != "":
		return w.startPreset(ctx, ev)
	case ev.plain != nil:
		if err := w.report(func() error { return w.paint(ctx, *ev.plain) }); err != nil {
			return err
		}

		// A moment that shows a colour is on the light until its hold ends, so the thumbnail says the
		// same colour rather than the steady frame the light is not showing.
		plain := *ev.plain
		w.holding.Store(&holding{plain: &plain})

		return nil
	}

	frame, err := w.paintReported(ctx, ev)
	if err != nil {
		return err
	}

	if w.held != nil {
		w.held.frame = frame
		w.held.repush = w.now().Add(w.repeat())
	}

	return nil
}

// startPreset runs one of the light's own presets for a moment, and takes the light first so that it
// can be put back.
//
// The capture comes before the run and is kept on the hold, because that is where the give-back
// finds it: the hold's end, a newer event taking the hold, a pause and the writer stopping all call
// giveLightBack with it. A run that fails leaves nothing taken — the operator's light was not
// changed — and is reported as a failed write, so the doubling window applies to it like any other.
func (w *writer) startPreset(ctx context.Context, ev event) error {
	var taken *takenLight

	err := w.report(func() error {
		found, readErr := w.takeLight(ctx)
		if readErr != nil {
			return readErr
		}

		if runErr := w.light.RunPreset(ctx, ev.preset); runErr != nil {
			return runErr
		}

		taken = found

		return nil
	})
	if err != nil {
		return fmt.Errorf("the preset %q was not run: %w", ev.preset, err)
	}

	if w.held != nil {
		w.held.took = taken
	}

	// A preset is running on the light, and no reconstruction of it exists: the thumbnail says so
	// rather than drawing the steady frame, which is not what is on the wall.
	w.holding.Store(&holding{preset: ev.preset})

	w.logf("%s: the light is running its own preset %q for the moment%s", name, ev.preset, holdPhrase(ev.holds))

	return nil
}

// paintReported paints one picture and records what the controller did with it, so that a light
// which took the word and a light which refused it are distinguishable without looking at the panel.
//
// It is one function rather than two because the two callers are the same write: an event, which
// holds the light for its own duration, and a state's word, which holds it while its state does.
// Both are the event's painter underneath, and a second copy of the report around it would be a
// second place for a write to reach a controller without the status route knowing.
func (w *writer) paintReported(ctx context.Context, ev event) ([]wled.RGB, error) {
	var frame []wled.RGB

	err := w.report(func() error {
		var pushErr error

		frame, pushErr = w.paintEvent(ctx, ev)

		return pushErr
	})
	if err != nil {
		return nil, err
	}

	return frame, nil
}

// paintEvent draws one event: the word, in the event's colour, on a dark panel, and returns the
// picture it put on the panel so that the hold can push it again.
//
// # The sequence, and why it is this one
//
//  1. **Establish the panel.** One SetSegments body gives segment 0 the whole panel, switched on,
//     in finishedWordBackground, with the word as the segment's own name — and switches segment
//     1, the frame's remainder, off. It writes no brightness and no power: both are
//     controller-wide, the operator set them, and a picture does not get to move them. What it
//     does write is the geometry the panel falls back to when live mode ends, and the name the
//     state read reports while the word is up: a datagram carries neither.
//
//     Segment 1 is not tidiness. It is the frame's remainder, the black part of a progress bar,
//     and the panel draws segments in order — so a remainder left on from the frame before the
//     event is drawn **over** the word the moment live mode ends. Measured on the live panel the
//     first time this event ran: segment 1 held columns 28..256 in black and the word was a
//     fragment on the left, which is the same fragment this whole change exists to stop showing.
//
//     The name travels with it because /json/state then says which picture the panel is holding.
//     It is the establishing body that has to clear it again, not the frames after it: this
//     firmware keeps a segment's name through a body that does not mention one, measured on the
//     panel, which is why the steady body carries `"n":""` — see stripSegments in drive.go.
//
//  2. **Push the word as pixels.** One DDP frame — the whole panel, 16,384 pixels, 35 datagrams —
//     in the event's colour where the rasteriser lit a pixel and in finishedWordBackground
//     everywhere else. A JSON body carrying the same colours one LED at a time is accepted by
//     this firmware and drawn by nothing, which is why the pixels do not go that way; pixels.go
//     has the four measurements and what the controller will not report about them.
//
//     A diagnostic pattern takes this step instead of the rasteriser: the frame is solid, border
//     or quarters as pattern.go lays it out, and the establishing body carries the pattern's name
//     rather than a word. Steps 1 and 3 and the hold around them are the same for both, which is
//     the point — a pattern is a look at the same machinery the word uses, not a second path
//     through the writer.
//
//     The frame goes out in requests of about 490 bytes rather than 16,384 colours in a
//     document, so the panel is never showing half a picture: a datagram names where its pixels
//     belong, and the frame is pushed with the push flag on its last one, which is when the
//     controller draws it.
//
//  3. **Confirm it was taken.** One read of /json/info, because live=true is the only thing this
//     transport can prove. A controller that answers live=false has drawn its own segments and
//     not the word, and that is one line in the log rather than a silence.
//
// A strip, and a panel too small for the word, are refused here as well as in eventFor: a
// second lock on the same door costs one comparison, and the preview route reaches this function
// by a path the decision table never walks.
func (w *writer) paintEvent(ctx context.Context, ev event) ([]wled.RGB, error) {
	geometry := w.paintPanel()

	if !geometry.sized() {
		return nil, fmt.Errorf("the %q %s was not drawn: %s has not said how many pixels it drives, and a picture needs them",
			ev.label(), ev.noun(), w.where)
	}

	if ev.needsAPanel() && !geometry.matrix() {
		return nil, fmt.Errorf("the %q %s was not drawn: %s reports no matrix, and a picture needs one",
			ev.label(), ev.noun(), w.where)
	}

	// How long this controller keeps drawing a pushed picture, read from the controller once per
	// light: the repeat that keeps the picture alive and the wait the hand-back falls back to are both
	// chosen against it, and the 2500 ms default is only what a controller that cannot be asked gets.
	w.noteLiveHold(ctx)

	frame, err := ev.draw(geometry, w.now())
	if err != nil {
		return nil, fmt.Errorf("the %q %s was not drawn: %w", ev.label(), ev.noun(), err)
	}

	// One body for every picture this module paints over DDP, and the three ways it differs are the
	// three the picture decides: the word travels as the segment's own name, because that is how
	// /json/state says which word the panel is holding, a composed frame is named nothing because a
	// segment's name is a string a controller may later draw with an effect and this module's steady
	// body clears it again anyway (see stripSegments), and the colour the segment is left in is the
	// frame's own for a composed picture and the dark background for a word (see bodyColour).
	if err = w.light.SetSegments(ctx, establishingBody(geometry, ev.segmentName(), ev.picture != nil, ev.bodyColour())); err != nil {
		return nil, err
	}

	if err = w.pushWord(frame); err != nil {
		return nil, fmt.Errorf("the %q %s's pixels did not reach %s: %w", ev.label(), ev.noun(), w.where, err)
	}

	w.confirmRealtime(ctx, ev.label(), ev.noun())

	return frame, nil
}

// establishingBody is the one JSON body a picture pushed over DDP needs underneath it: segment 0
// given the whole panel, switched on, in the background colour, and segment 1 — the frame's
// remainder — switched off.
//
// Segment 1 is not tidiness. It is the frame's remainder, the black part of a progress bar, and the
// panel draws segments in order — so a remainder left on from the frame before the picture is drawn
// **over** the picture the moment live mode ends. Measured on the live panel the first time the word
// ran: segment 1 held columns 28..256 in black and the word was a fragment on the left, which is the
// same fragment the whole change exists to stop showing.
//
// name is what the segment is called and clear the empty string instead: `n` is carried because
// /json/state then says which word the panel is holding, and cleared because a composed frame is not
// a word and a name would outlive it on this firmware, which keeps a segment's name through a body
// that does not mention one.
//
// colour is what the segment is left in, and it comes from `bodyColour` rather than being written
// here: a body that always painted the dark background left the panel's own segment a colour no
// frame had decided, so one frame reached two lights in two colours.
func establishingBody(geometry panel, name string, clear bool, colour wled.RGB) []wled.SegmentWrite {
	segment := wled.SegmentWrite{
		ID:        firstSegment,
		First:     0,
		Count:     geometry.width,
		FirstRow:  0,
		RowCount:  geometry.height,
		On:        true,
		Colour:    colour,
		Name:      name,
		ClearName: clear,
	}

	return []wled.SegmentWrite{segment, {ID: remainderSegment, On: false}}
}
