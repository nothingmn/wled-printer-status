package render

// The precedence a person is waiting on: a dialog is the reason somebody has to walk to the machine,
// so nothing about the job outranks it.
//
// Measured on the operator's own panel on 2026-12-10: a `13805` dialog opened at 14:34:48 while the
// machine was in ATTENTION with a job that had not started, and the light said `starting` in amber
// for fifteen seconds before it said `dialog` in red. The fifteen seconds were the dialog not being
// known yet — internal/printer's dialog now comes off the telemetry stream, a window a second — but
// the precedence is decided here and is pinned here, so that a frame that knows about the dialog can
// never be talked out of it by the phase the job is in.

import (
	"testing"

	"github.com/nothingmn/wled-printer-status/internal/printer"
)

// TestADialogOutranksAJobThatHasNotStarted is the frame rule on its own: the same reading, at 0 %,
// in ATTENTION, with and without a dialog.
//
// Without one the picture is the waiting yellow and the reason says the print is starting. With one
// it is the error red and the reason is the dialog itself — one call apart, no second pass, no clock
// moved: the frame a driver composes the moment the code is known is already the right one.
func TestADialogOutranksAJobThatHasNotStarted(t *testing.T) {
	tree := printingTree(printer.StateAttention, percent(0))

	starting := Decide(dialogSnapshot(t, true, tree, 0, nil), moment, Config{LEDs: strip})

	if starting.Reason != ReasonStarting {
		t.Fatalf("a job at 0 %% in ATTENTION with no dialog says %q, want %q", starting.Reason, ReasonStarting)
	}

	if starting.Colour != ColourIdle {
		t.Fatalf("a print that has not started is drawn %v, want the waiting yellow %v", starting.Colour, ColourIdle)
	}

	dialog := Decide(dialogSnapshot(t, true, tree, 0, &printer.Dialog{Code: "13805"}), moment, Config{LEDs: strip})

	if dialog.Reason != ReasonDialog {
		t.Fatalf("ATTENTION with a dialog up and a job at 0 %% says %q, want %q: a dialog outranks a job that has not started",
			dialog.Reason, ReasonDialog)
	}

	if dialog.Colour != ColourError {
		t.Fatalf("the dialog's frame is drawn %v, want the error red %v", dialog.Colour, ColourError)
	}

	if !dialog.Dialog.Open || dialog.Dialog.Code != "13805" {
		t.Fatalf("the frame carries %+v, want the dialog open with the code the machine raised", dialog.Dialog)
	}

	if dialog.Lit != 0 || dialog.Percent != -1 {
		t.Fatalf("the dialog's frame is filled to %d and says %d%%, want nothing filled and no percentage",
			dialog.Lit, dialog.Percent)
	}
}
