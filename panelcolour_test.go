package main

// One frame, one colour, however many lights it is written to.
//
// The panel and the strip are two bindings on one printer, and a dialog is decided once: the driver
// composes the frame, /status publishes it, and each writer is handed that same frame. What a person
// reads on the route and what each controller is told therefore have to be the same colour, and on
// 0.10.0 they were not — the strip was written the dialog's error red and the panel's own segment was
// left in the dark background its establishing body painted, because the body carried a constant
// instead of the frame. The panel's *pixels* were right, which is exactly why nobody saw it from
// across the room: the picture is drawn over the segment, and only a read of the controller's own
// state shows what colour the light underneath it was left in.
//
// The two tests below are the same assertion against the two shapes, because the paths differ: a
// panel with a layout draws a composed picture over DDP and its segment is the establishing body,
// while a strip has no picture at all and its segment is the frame. A fix that made the panel right by
// changing the strip would be a second defect, so the strip's case is here and not assumed.

import (
	"context"
	"testing"

	"github.com/nothingmn/wled-printer-status/internal/printer"
	"github.com/nothingmn/wled-printer-status/internal/render"
	"github.com/nothingmn/wled-printer-status/internal/wled"
)

// attentionWithADialog is the live shape: a machine stopped on ATTENTION asking for a person, with the
// wrong-filament code open. ATTENTION's own amber is the colour the panel must not be given, which is
// what makes this a test of the dialog override reaching the light rather than a test of a default.
func attentionWithADialog(t *testing.T, code string) printer.Snapshot {
	t.Helper()

	snapshot := snapshotOf(printer.StateAttention, true, false, composedAt)
	snapshot.Dialog = &printer.Dialog{
		Code:  code,
		Title: "Filament not matching",
		Text:  "The filament doesn't match what the G-code asks for.",
	}

	return snapshot
}

// composedPanel is a writer on a 256x64 panel whose store draws a layout, which is the arrangement
// that sends a dialog's picture over DDP rather than writing the frame as two rectangles.
func composedWriter(t *testing.T) (*panelStrip, *writer) {
	t.Helper()

	light := newPanelStrip()

	pen := newWriter(light, 128, quiet)
	pen.setPanel(light.info)
	pen.store = &handTable{shape: &layout{bar: true, percent: true, name: true}}

	return light, pen
}

// litColours is the colour of every segment this controller was written and told to draw, in order:
// the establishing body's segment for a composed picture, and the frame's own body for a strip.
//
// A switched-off segment is skipped on purpose. An off segment draws nothing, its colour is not a
// picture of anything, and demanding a colour of it would be this test failing a body for a field
// nobody can see — the same reason panelSegments sends no bounds for one.
func litColours(light *fakeStrip) []wled.RGB {
	colours := make([]wled.RGB, 0, len(light.shown()))

	for _, call := range light.shown() {
		for _, segment := range call.segments {
			if segment.On {
				colours = append(colours, segment.Colour)
			}
		}
	}

	return colours
}

// TestAPanelIsWrittenTheColourTheFrameReports is the defect this file exists for, at the level of the
// driver: a binding on a panel geometry, a dialog open, and the segment the controller is told to hold
// is the frame's colour and not the state's and not a constant.
//
// It fails on 0.10.0 with the dark background, which is what a person would never see on the wall and
// would find in the controller's state the moment they looked.
func TestAPanelIsWrittenTheColourTheFrameReports(t *testing.T) {
	light, pen := composedWriter(t)

	snapshot := attentionWithADialog(t, "13805")
	driver := newDriver(fakeReadings{snapshot: snapshot}, pen, light, quiet)
	driver.leds = 16384

	frame, _, _ := driver.compose(snapshot, composedAt)

	if frame.Colour != render.ColourError {
		t.Fatalf("the dialog's frame is %+v, want the error red %+v: this test is about the frame reaching the panel",
			frame.Colour, render.ColourError)
	}

	if frame.Colour == render.ColourAttention {
		t.Fatal("the fixture is meant to be a dialog on an amber state, and the frame is already amber")
	}

	pushed := pushInto(pen)

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	go pen.run(ctx)

	pen.submitScene(scene{frame: frame, state: printer.StateAttention, since: composedAt})
	light.waitForPaints(t, 1)

	colours := litColours(light.fakeStrip)
	if len(colours) == 0 {
		t.Fatal("the panel was written no lit segment at all: a dialog's picture has to establish the panel it is drawn on")
	}

	for index, colour := range colours {
		if colour != frame.Colour {
			t.Fatalf("the panel's segment %d was left in %+v and the frame it is a picture of is %+v (status reports %+v): one frame, two colours",
				index, colour, frame.Colour, frame.Colour)
		}
	}

	if pushed.pushed() == 0 {
		t.Fatal("the dialog's picture was never pushed to the panel: this test would pass on a panel written no picture at all")
	}
}

// TestAStripIsWrittenTheColourTheFrameReports is the other half, and it is here because the panel's
// fix runs through the establishing body, which a strip never makes: a strip's dialog is the frame
// written as two segments, and that path must keep handing the controller the frame's colour.
func TestAStripIsWrittenTheColourTheFrameReports(t *testing.T) {
	light := newFakeStrip()

	pen := newWriter(light, 128, quiet)
	pen.setPanel(wled.Info{LEDCount: 48})

	snapshot := attentionWithADialog(t, "13805")
	driver := newDriver(fakeReadings{snapshot: snapshot}, pen, light, quiet)
	driver.leds = 48

	frame, _, _ := driver.compose(snapshot, composedAt)

	if frame.Colour != render.ColourError {
		t.Fatalf("the dialog's frame is %+v, want the error red %+v", frame.Colour, render.ColourError)
	}

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	go pen.run(ctx)

	pen.submitScene(scene{frame: frame, state: printer.StateAttention, since: composedAt})
	light.waitForPaints(t, 1)

	shown := light.shown()
	if len(shown) == 0 || len(shown[0].segments) == 0 {
		t.Fatal("the strip was written no body at all")
	}

	lit := shown[0].segments[0]
	if !lit.On {
		t.Fatalf("the strip's first segment is switched off: %+v", shown[0].segments)
	}

	if lit.Colour != frame.Colour {
		t.Fatalf("the strip was written %+v and the frame it is a picture of is %+v", lit.Colour, frame.Colour)
	}
}
