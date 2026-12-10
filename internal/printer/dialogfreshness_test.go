package printer

// The dialog's freshness: the machine publishes it a window at a time, and a light that waited for
// the fifteen-second record read showed it fifteen seconds late and held it eight seconds after it
// was answered. Measured on the operator's own panel on 2026-12-10, in a one-second capture:
//
//	14:34:48  ATTENTION  reason starting  code 13805 open, and the module still amber
//	14:35:03  ATTENTION  reason dialog    red, fifteen seconds after the code appeared
//	14:35:26  IDLE       reason dialog    the dialog cleared, the light still red
//	14:35:34  IDLE       not-a-live-job   red for eight seconds after the cause was gone
//
// A dialog is a path in the state tree like any other, so the telemetry stream carries it; these
// tests are that fact: it is known within one window of the machine raising it, and gone within one
// window of the machine dropping it.

import (
	"encoding/json"
	"testing"
	"time"
)

// dialogWindow is one telemetry window's worth of the dialog subtree: the paths the machine
// published as the dialog opened, and a null for each of them as it closed.
func dialogWindow(code, title, text string) []Update {
	return []Update{
		set(PathDialogCode, code),
		set(PathDialogTitle, title),
		set(PathDialogText, text),
	}
}

// TestTheDialogArrivesOnTheStreamRatherThanOnTheFifteenSecondRead is the appearance.
//
// The record was read a minute ago and says nothing; a window arrives carrying the code. The very
// next snapshot must say the machine is waiting on a person, because the light is the thing a person
// walks past and fifteen seconds of amber is fifteen seconds of the wrong picture.
func TestTheDialogArrivesOnTheStreamRatherThanOnTheFifteenSecondRead(t *testing.T) {
	state, err := Apply(State{}, Record{ID: "d1", Connected: true}, dialogWindow(`"13805"`, "", ""), appliedAt)
	if err != nil {
		t.Fatalf("folding the window: %v", err)
	}

	if got := state.Snapshot(appliedAt).Dialog; got == nil || got.Code != "13805" {
		t.Fatalf("a window carrying /dialog/code gave the snapshot %+v, want the code the machine published", got)
	}

	// And it is gone as soon as the machine says it is: the host publishes a null for a path it no
	// longer holds, which is the same fact as the machine closing the dialog.
	state, err = state.WithUpdates(dialogWindow("null", "null", "null"), appliedAt.Add(time.Second))
	if err != nil {
		t.Fatalf("folding the clear: %v", err)
	}

	if got := state.Snapshot(appliedAt.Add(time.Second)).Dialog; got != nil {
		t.Fatalf("a window with the dialog published as null left %+v standing", got)
	}
}

// TestTheTreeOutranksAReadThatHasNotCaughtUp is the precedence between the two sources: the tree is
// the machine's own word a second old, and the record is the host's reading of the same tree up to
// fifteen seconds old.
//
// A dialog the record still carries and the tree no longer does is a dialog somebody has answered.
// A dialog in the tree that the record does not carry is one the host has not caught up with. The
// tree wins in both directions, and the record's fields fill what the tree is silent about.
func TestTheTreeOutranksAReadThatHasNotCaughtUp(t *testing.T) {
	// The record still carries the dialog; the stream has already published its clear.
	state, err := Apply(State{}, Record{ID: "d1", Connected: true, Dialog: &Dialog{Code: "13805"}}, nil, appliedAt)
	if err != nil {
		t.Fatalf("folding the record: %v", err)
	}

	state, err = state.WithUpdates(dialogWindow("null", "null", "null"), appliedAt.Add(time.Second))
	if err != nil {
		t.Fatalf("folding the clear: %v", err)
	}

	if got := state.Snapshot(appliedAt.Add(time.Second)).Dialog; got != nil {
		t.Fatalf("the record's %+v outlived the machine's own clear", got)
	}

	// The tree carries the code and the machine's own words; the record carries only a code.
	// Nothing the tree says is lost, and the record fills the gap it can.
	state, err = Apply(State{}, Record{ID: "d1", Connected: true, Dialog: &Dialog{Code: "13805", Title: "Wrong filament"}},
		dialogWindow(`"13805"`, "", ""), appliedAt)
	if err != nil {
		t.Fatalf("folding both: %v", err)
	}

	got := state.Snapshot(appliedAt).Dialog
	if got == nil || got.Code != "13805" || got.Title != "Wrong filament" {
		t.Fatalf("the snapshot's dialog is %+v, want the machine's code with the record's heading", got)
	}
}

// TestAReadWithNoDialogForgetsTheOneTheTreeKept is the other half of the clear, for a host that never
// publishes the null: the accumulated tree keeps every path it was ever given, so the record read —
// which is the whole tree the host holds — is what says a code is no longer one.
//
// Without it a `13805` published once would be a light saying "the printer needs you" until the
// process restarted, which is worse than being late.
func TestAReadWithNoDialogForgetsTheOneTheTreeKept(t *testing.T) {
	state, err := Apply(State{}, Record{ID: "d1", Connected: true}, dialogWindow(`"13805"`, "", ""), appliedAt)
	if err != nil {
		t.Fatalf("folding the window: %v", err)
	}

	if got := state.Snapshot(appliedAt).Dialog; got == nil {
		t.Fatal("the dialog was not up before the read that clears it")
	}

	state, err = state.WithRecord(Record{ID: "d1", Connected: true}, appliedAt.Add(15*time.Second))
	if err != nil {
		t.Fatalf("folding the read: %v", err)
	}

	if got := state.Snapshot(appliedAt.Add(15 * time.Second)).Dialog; got != nil {
		t.Fatalf("a read with no dialog left %+v standing in the tree", got)
	}

	if _, held := state.tree[PathDialogCode]; held {
		t.Fatal("the read left the dialog's own path in the accumulated tree")
	}
}

// TestAWindowDoesNotForgetTheDialogItJustBrought is the failure the read's clearing rule would have
// if it lived anywhere but a read: every telemetry window re-applies the record it already holds, and
// a rule that dropped the dialog on any apply would drop the very path the window had just carried.
func TestAWindowDoesNotForgetTheDialogItJustBrought(t *testing.T) {
	state, err := Apply(State{}, Record{ID: "d1", Connected: true}, dialogWindow(`"13805"`, "", ""), appliedAt)
	if err != nil {
		t.Fatalf("folding the window: %v", err)
	}

	// A window about something else entirely, a second later: the progress moved, the dialog did not.
	state, err = state.WithUpdates([]Update{set(PathJobProgress, "42")}, appliedAt.Add(time.Second))
	if err != nil {
		t.Fatalf("folding the second window: %v", err)
	}

	if got := state.Snapshot(appliedAt.Add(time.Second)).Dialog; got == nil || got.Code != "13805" {
		t.Fatalf("a window about the progress dropped the dialog: %+v", got)
	}
}

// TestTheDialogPathRootCoversEveryoneTheTreeHolds is the constant the clearing rule leans on: it
// drops everything under /dialog/, and a path the machine publishes under another spelling would be
// a dialog this module could never forget.
func TestTheDialogPathRootCoversEveryoneTheTreeHolds(t *testing.T) {
	for _, path := range []string{PathDialogCode, PathDialogTitle, PathDialogText} {
		if !json.Valid([]byte(`"` + path + `"`)) {
			t.Fatalf("%q is not a path", path)
		}

		if len(path) <= len(dialogPathRoot) || path[:len(dialogPathRoot)] != dialogPathRoot {
			t.Fatalf("%q is not under %q, so a read could not forget it", path, dialogPathRoot)
		}
	}
}
