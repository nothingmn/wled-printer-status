// The panel's own segment, on the wire, when the frame's colour moves under a picture that is already
// up.
//
// Measured on the operator's own panel on 2026-12-10, during a real `13805` dialog: the panel's
// segment rested at 210,165,0 — the amber of the frame before the dialog — for the whole dialog while
// the strip beside it was 200,0,0 and the module's own frame said 200,0,0. The picture was red on the
// pixels and amber underneath it, so the colour the panel falls back to when the stream ends was
// fifteen minutes out of date and the two lights disagreed about one frame.
//
// The cause was that the establishing body is written once, when a composed picture takes the panel,
// and only the pixels are pushed after that. A frame whose colour changes is a change of the body —
// which is the segment a person reads with `GET /json/state` — and this is the test for it.
package main

import (
	"context"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/nothingmn/wled-printer-status/internal/printer"
	"github.com/nothingmn/wled-printer-status/internal/render"
	"github.com/nothingmn/wled-printer-status/internal/wled"
)

// dialogOnPanel is the frame the renderer decides for a machine that has raised a dialog, on the
// operator's own 256x64 panel: the error red, nothing filled, and the dialog's code on it.
//
// It comes through render.Decide from a printer snapshot rather than being assembled here, so the
// colour this test measures is the colour the driver would compose.
func dialogOnPanel(t *testing.T) render.Frame {
	t.Helper()

	return render.Decide(dialogSnapshot(t, &printer.Dialog{Code: "13805"}), composedAt, render.Config{LEDs: 16384})
}

// segmentColours is every colour the panel's own segment has been left in, in the order the module
// wrote them: one entry per JSON body that carried segment 0.
func segmentColours(strip *panelStrip) []string {
	colours := make([]string, 0, 8)

	for _, call := range strip.shown() {
		if len(call.segments) == 0 {
			continue
		}

		colours = append(colours, colourText(call.segments[0].Colour))
	}

	return colours
}

// colourText is one colour as a person reads it in the operator's own capture: 200,0,0.
func colourText(colour wled.RGB) string {
	return fmt.Sprintf("%d,%d,%d", colour.R, colour.G, colour.B)
}

// TestAPanelsSegmentTakesTheFramesColourWhenTheFrameChanges is the defect, on a panel that is already
// showing a composed picture.
//
// The frame is painting green and the picture is up; the dialog opens and the same picture is red. The
// panel's own segment must be red before the second pass is over — one extra body, not a re-entry of
// the whole picture — and the pixels must keep going out, because the picture is the same picture.
func TestAPanelsSegmentTakesTheFramesColourWhenTheFrameChanges(t *testing.T) {
	at := time.Date(2026, time.December, 10, 14, 34, 48, 0, time.UTC)

	strip := newPanelStrip()

	var written logs

	clock := newFakeClock(at)

	pen := newWriter(strip, 128, written.logf)
	pen.setPanel(strip.info)
	pen.store = &handTable{}
	pen.layout = defaultLayout()
	clock.watch(pen)

	pushed := pushInto(pen)

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	go pen.run(ctx)

	printing := render.Frame{Colour: render.ColourPrinting, Lit: 6717, Total: 16384, Percent: 41, Reason: render.ReasonProgress}
	pen.submit(printing)

	waitFor(t, "the composed picture to take the panel", func() bool {
		return len(strip.shown()) >= 1
	})

	clock.waitArmed(t, 0)

	if got := segmentColours(strip); len(got) == 0 || got[0] != colourText(render.ColourPrinting) {
		t.Fatalf("the panel's segment was left in %v, want the printing green", got)
	}

	// The dialog opens on top of the picture that is already up, which is the case that was measured:
	// the picture is not re-established, because it is the same picture in a new colour.
	waiting := dialogOnPanel(t)

	if waiting.Reason != render.ReasonDialog || waiting.Colour == printing.Colour {
		t.Fatalf("the dialog's frame is %+v for reason %q, want the error colour and the dialog's reason",
			waiting.Colour, waiting.Reason)
	}

	pen.submit(waiting)

	red := colourText(waiting.Colour)

	waitFor(t, "the panel's own segment to take the dialog's colour", func() bool {
		colours := segmentColours(strip)

		return len(colours) > 1 && colours[len(colours)-1] == red
	})

	colours := segmentColours(strip)

	if colours[len(colours)-1] != red {
		t.Fatalf("the panel's segment is %v, want its last write to be the dialog's %s", colours, red)
	}

	// The strip beside it is the same colour, which is the whole point: one frame, one colour, two
	// lights. The strip is written through the plain path and this asserts the frame that path was
	// given, so the two are compared as colours rather than as two pieces of code.
	if got := colourText(printing.Colour); got == red {
		t.Fatal("the two frames are the same colour, so this test proves nothing")
	}

	// One extra body and no more: the colour changed once, so the body is rewritten once, and the
	// repeats that follow are pixels only.
	writes := len(segmentColours(strip))

	// A short wait between the advances: the writer arms its next repeat after the push, and a clock
	// moved while it is still inside that push leaves a wait the test did not mean.
	for range 3 {
		clock.Advance(pixelRepeat)
		time.Sleep(2 * time.Millisecond)
	}

	deadline := time.Now().Add(time.Second)

	for pushed.pushed() <= 1 && time.Now().Before(deadline) {
		time.Sleep(time.Millisecond)
	}

	if got := pushed.pushed(); got <= 1 {
		t.Fatalf("the picture was pushed %d times after the body was restated; the log reads:\n%s",
			got, strings.Join(written.all(), "\n"))
	}

	if got := len(segmentColours(strip)); got != writes {
		t.Fatalf("the panel's body was written %d times for one colour change, want %d: a repeat is pixels", got, writes)
	}

	// Nothing was refused and nothing was said about a picture that did not reach the panel.
	if lines := strings.Join(written.all(), "\n"); strings.Contains(lines, "did not reach") {
		t.Fatalf("a write failed while the colour changed: %q", lines)
	}
}
