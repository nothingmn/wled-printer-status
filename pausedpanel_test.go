// The paused word as the panel draws it: the pixels, the rotation it stops, and the picture it leaves
// alone.
//
// The renderer's tests (internal/render/paused_test.go) pin the words. These pin that the words reach
// the light, which is the half the operator can see:
//
//  1. **`PAUSED 34%` is the picture, not one slide of it.** He watched the panel for forty-five
//     seconds and found three pictures rotating through it and no state in any of them. A word that
//     appeared one turn in three would be worse than no word — it reads as a fault — so the picture
//     drawn at one moment and the picture drawn a rotation later must be the same picture.
//  2. **`STOPPED` is drawn**, and it is the same one-line statement.
//  3. **The ordinary picture still rotates.** The rotation is what the word replaces, so a printing
//     panel must be unaffected: two moments a few seconds apart are two different pictures, exactly as
//     before this release.
//  4. **The composed picture is entered where the word is drawn and not where it is not** — a layout
//     with the name line switched off keeps the resting colour it has always drawn rather than a
//     panel composed into a blank one.
package main

import (
	"slices"
	"testing"
	"time"

	"github.com/nothingmn/wled-printer-status/internal/render"
	"github.com/nothingmn/wled-printer-status/internal/wled"
)

// pausedPanelFrame is the operator's printer while paused: a job on the bed at 34 %, the paused amber,
// PETG in the head, and the state word this release gives the panel.
func pausedPanelFrame(state string, percent int) render.Frame {
	return render.Frame{
		Colour:  render.ColourPaused,
		Total:   16384,
		Percent: percent,
		Name:    waitingFile,
		Reason:  render.ReasonPausedFrozen,
		State:   state,
		Panel: render.PanelFacts{
			RemainingSeconds: -1,
			PrintingSeconds:  -1,
			Nozzle:           render.Degrees{Now: 177.1, Target: 170, Reported: true},
			Bed:              render.Degrees{Now: 24.2, Target: 0, Reported: true},
			Material:         "PETG",
		},
	}
}

// drawAt is one composed picture of one frame at one moment, which is what the writer's once-a-second
// repeat does: the rotation is read from the clock, so the same frame is two pictures a few seconds
// apart.
func drawAt(t *testing.T, one layout, frame render.Frame, at time.Time) []wled.RGB {
	t.Helper()

	picture := panelPicture{frame: frame, layout: one, at: at}

	pixels, err := picture.draw(livePanel)
	if err != nil {
		t.Fatalf("the picture was not drawn: %v", err)
	}

	return pixels
}

// TestAPausedPanelDrawsTheWordAndHoldsIt is the report, at the light: one line reading `PAUSED 34%`,
// and the same picture at every moment of the rotation while the machine stays paused.
func TestAPausedPanelDrawsTheWordAndHoldsIt(t *testing.T) {
	frame := pausedPanelFrame("PAUSED", 34)

	lines, ok := frame.Waiting()
	if !ok {
		t.Fatal("a paused frame said nothing")
	}

	if want := []string{"PAUSED 34%"}; !slices.Equal(lines, want) {
		t.Fatalf("the statement is %q, want %q", lines, want)
	}

	want := waitingPixels(t, lines)
	got := litIndices(drawWith(t, defaultLayout(), frame))

	if !slices.Equal(got, want) {
		t.Fatalf("the panel lit %d pixels and the word is %d; the difference starts at %v",
			len(got), len(want), waitingDifference(got, want))
	}

	// The rotation stops. Every moment of two whole turns draws the same picture, so there is no slide
	// in which the machine's state is missing — he watched three pictures rotate through this panel
	// with no state in any of them.
	held := drawWith(t, defaultLayout(), frame)

	for offset := time.Second; offset <= 2*defaultLayout().rotate; offset += time.Second {
		if !slices.Equal(drawAt(t, defaultLayout(), frame, composedAt.Add(offset)), held) {
			t.Fatalf("the paused picture %s into the rotation is a different picture from the one it started with", offset)
		}
	}
}

// TestAStoppedPanelDrawsItsWord: the other state whose wall says nothing, drawn the same way.
func TestAStoppedPanelDrawsItsWord(t *testing.T) {
	frame := pausedPanelFrame("STOPPED", 34)
	frame.Colour, frame.Reason, frame.Percent = render.ColourStopped, render.ReasonNoLiveJob, -1

	lines, ok := frame.Waiting()
	if !ok {
		t.Fatal("a stopped frame said nothing")
	}

	if want := []string{"STOPPED"}; !slices.Equal(lines, want) {
		t.Fatalf("a stopped machine says %q, want %q", lines, want)
	}

	got := litIndices(drawWith(t, defaultLayout(), frame))
	if want := waitingPixels(t, lines); !slices.Equal(got, want) {
		t.Fatalf("the panel lit %d pixels and the word is %d; the difference starts at %v",
			len(got), len(want), waitingDifference(got, want))
	}

	if !slices.Equal(drawAt(t, defaultLayout(), frame, composedAt.Add(9*time.Second)), drawWith(t, defaultLayout(), frame)) {
		t.Fatal("the stopped picture changed on the rotation")
	}
}

// TestAPrintingPanelStillRotates is the release's other half: the word replaces the rotation only where
// the word is the better answer. A printing panel draws its percentage and its job name, and they still
// take turns.
func TestAPrintingPanelStillRotates(t *testing.T) {
	frame := composingFrame()

	if lines, ok := frame.Waiting(); ok {
		t.Fatalf("a printing machine said %q on the panel", lines)
	}

	first := drawAt(t, defaultLayout(), frame, composedAt)

	// Find a moment on the other half of the rotation by asking the rotation itself, rather than by
	// assuming where in its cycle the fixed instant sits.
	other := composedAt
	now := rotationHalf(composedAt, defaultLayout().rotate)

	for offset := time.Second; offset <= 2*defaultLayout().rotate; offset += time.Second {
		if rotationHalf(composedAt.Add(offset), defaultLayout().rotate) != now {
			other = composedAt.Add(offset)

			break
		}
	}

	if other.Equal(composedAt) {
		t.Fatal("no moment of the rotation draws the other half")
	}

	if slices.Equal(first, drawAt(t, defaultLayout(), frame, other)) {
		t.Fatal("a printing panel drew the same picture on both halves of the rotation")
	}
}

// TestAPausedPanelIsComposedOnlyWhereTheWordIsDrawn: a stopped panel is entered only because the word
// is the only thing that can say what happened — so a layout that draws no name, and therefore no
// statement, keeps its resting colour rather than being composed into a blank panel. A paused frame is
// composed either way: it is a job on the bed, which is what the layout has always drawn.
func TestAPausedPanelIsComposedOnlyWhereTheWordIsDrawn(t *testing.T) {
	paused := pausedPanelFrame("PAUSED", 34)
	stopped := pausedPanelFrame("STOPPED", 34)
	stopped.Colour, stopped.Reason, stopped.Percent = render.ColourStopped, render.ReasonNoLiveJob, -1

	if !drawsComposed(paused, livePanel, defaultLayout()) {
		t.Fatal("a paused frame with a percentage was not composed onto the panel")
	}

	if !drawsComposed(stopped, livePanel, defaultLayout()) {
		t.Fatal("a stopped frame with the name line on was not composed onto the panel")
	}

	named := defaultLayout()
	named.name = false

	if drawsComposed(stopped, livePanel, named) {
		t.Fatal("a stopped frame was composed for a layout that draws no name, and nothing could be drawn")
	}

	// And the states that are given no word are still not composed: an idle panel is its own colour.
	idle := render.Frame{Colour: render.ColourIdle, Total: 16384, Percent: -1, Reason: render.ReasonNoLiveJob, State: "IDLE"}
	if drawsComposed(idle, livePanel, defaultLayout()) {
		t.Fatal("an idle frame was composed onto the panel")
	}
}
