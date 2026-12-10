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

// seenAt is one frame of a window with the moment the host published it. The moment is what orders
// one observation against another: a frame that arrives late is still an old observation.
func seenAt(path, value string, at time.Time) Update {
	return Update{Path: path, Value: json.RawMessage(value), Seen: at}
}

// dialogWindowAt is one window's worth of the dialog subtree, dated by the host: the paths the
// machine publishes as the dialog opens, or a null for each of them as it closes.
func dialogWindowAt(code, title, text string, at time.Time) []Update {
	return []Update{
		seenAt(PathDialogCode, code, at),
		seenAt(PathDialogTitle, title, at),
		seenAt(PathDialogText, text, at),
	}
}

// raiseThenClear is the fixture the relapse tests share: a `13805` raised on the stream at one
// moment and answered at another, folded in that order.
func raiseThenClear(t *testing.T, clearedAt time.Time) State {
	t.Helper()

	raisedAt := appliedAt

	state, err := Apply(State{}, Record{ID: "d1", Connected: true},
		dialogWindowAt(`"13805"`, "", "", raisedAt), raisedAt)
	if err != nil {
		t.Fatalf("folding the raise: %v", err)
	}

	if got := state.Snapshot(raisedAt).Dialog; got == nil || got.Code != "13805" {
		t.Fatalf("the fixture never raised the dialog: %+v", got)
	}

	state, err = state.WithUpdates(dialogWindowAt("null", "null", "null", clearedAt), clearedAt)
	if err != nil {
		t.Fatalf("folding the clear: %v", err)
	}

	if got := state.Snapshot(clearedAt).Dialog; got != nil {
		t.Fatalf("the fixture never cleared the dialog: %+v", got)
	}

	return state
}

// TestAReplayedWindowDoesNotRaiseAClearedDialogAgain is the relapse the operator measured on
// 2026-12-10, written down as the seconds it lasted:
//
//	15:15:04  printer IDLE, no code   frame 200,0,0 dialog   just cleared
//	15:15:05  printer IDLE, no code   frame amber           correct
//	15:15:07  printer IDLE, no code   frame 200,0,0 dialog  WRONG: red again with no dialog
//	15:15:10  printer IDLE, no code   frame amber           settles
//
// An earlier clear relapsed for ten seconds the same way. The cause is the accumulated tree: the
// machine publishes a window a second, a window delivered late carries the dialog it carried when
// it was published, and folding it put the paths back — so a dialog the machine had answered was
// asserted again by an observation that was *older* than the clear.
//
// A dialog is now ordered by when the machine published it rather than by when it arrived, so a
// replay of the observation that raised it cannot raise it again, however many seconds it goes on.
func TestAReplayedWindowDoesNotRaiseAClearedDialogAgain(t *testing.T) {
	const relapse = 12

	raisedAt := appliedAt
	clearedAt := appliedAt.Add(3 * time.Second)

	state := raiseThenClear(t, clearedAt)

	// One window a second for twelve seconds — the ten the operator counted and two more — each of
	// them a replay of the window that raised the dialog, each arriving later than the clear.
	for second := 1; second <= relapse; second++ {
		arrivedAt := clearedAt.Add(time.Duration(second) * time.Second)

		var err error

		state, err = state.WithUpdates(dialogWindowAt(`"13805"`, "", "", raisedAt), arrivedAt)
		if err != nil {
			t.Fatalf("folding the replayed window %d: %v", second, err)
		}

		if got := state.Snapshot(arrivedAt).Dialog; got != nil {
			t.Fatalf("%d s after the clear, a replayed window raised %+v again: the dialog came back", second, got)
		}

		if _, held := state.tree[PathDialogCode]; held {
			t.Fatalf("%d s after the clear, the replayed code is back in the accumulated tree", second)
		}
	}
}

// TestADialogObservedAfterTheClearRaisesItImmediately is the other half of the ordering, and the
// half that keeps the fix from being a dialog switch that is stuck off: the watermark refuses an
// observation that is not newer than the clear, and an observation that *is* newer raises the
// dialog in the same fold, with no read and no second window in between.
//
// The boundary is checked as well as the raise, because that is where arrival order and observation
// order disagree: a window published at the instant of the clear is not newer than the clear, and it
// is refused — 0.10.2 raised it, which is exactly the relapse.
func TestADialogObservedAfterTheClearRaisesItImmediately(t *testing.T) {
	clearedAt := appliedAt.Add(3 * time.Second)

	state := raiseThenClear(t, clearedAt)

	// An observation at the very instant of the clear is not newer than it.
	state, err := state.WithUpdates(dialogWindowAt(`"13813"`, "", "", clearedAt), clearedAt.Add(time.Second))
	if err != nil {
		t.Fatalf("folding the same-instant window: %v", err)
	}

	if got := state.Snapshot(clearedAt.Add(time.Second)).Dialog; got != nil {
		t.Fatalf("an observation at the instant of the clear raised %+v: not newer is not newer", got)
	}

	// A microsecond later is a later observation, and a genuinely new dialog.
	later := clearedAt.Add(time.Microsecond)

	state, err = state.WithUpdates(dialogWindowAt(`"13813"`, "", "", later), clearedAt.Add(2*time.Second))
	if err != nil {
		t.Fatalf("folding the later window: %v", err)
	}

	got := state.Snapshot(clearedAt.Add(2 * time.Second)).Dialog
	if got == nil || got.Code != "13813" {
		t.Fatalf("a dialog observed after the clear gave %+v, want it raised at once", got)
	}
}

// TestAReadThatHasNotCaughtUpDoesNotBringTheClearedDialogBack is the live half of the same defect:
// the fifteen-second read is the host's own cache of the tree, and a read answered just after a
// clear can still carry the code the machine has already been answered for. Its content is undated —
// nothing in the record says when the machine published it — so it cannot outrank a clear, and the
// dialog does not come back through either of the two places a record carries one.
func TestAReadThatHasNotCaughtUpDoesNotBringTheClearedDialogBack(t *testing.T) {
	clearedAt := appliedAt.Add(3 * time.Second)

	state := raiseThenClear(t, clearedAt)

	// The host's cache, still carrying the code in the tree the record holds.
	stale := Record{ID: "d1", Connected: true, State: map[string]json.RawMessage{
		PathDialogCode:  json.RawMessage(`"13805"`),
		PathDialogTitle: json.RawMessage(`""`),
		PathDialogText:  json.RawMessage(`""`),
	}}

	state, err := state.WithRecord(stale, clearedAt.Add(2*time.Second))
	if err != nil {
		t.Fatalf("folding the stale read: %v", err)
	}

	if got := state.Snapshot(clearedAt.Add(2 * time.Second)).Dialog; got != nil {
		t.Fatalf("a read that had not caught up brought %+v back", got)
	}

	if _, held := state.tree[PathDialogCode]; held {
		t.Fatal("the stale read left the dialog's own path in the accumulated tree")
	}

	// The same read, with the dialog in the record's typed field instead of its tree.
	typed := Record{ID: "d1", Connected: true, Dialog: &Dialog{Code: "13805"}}

	state, err = state.WithRecord(typed, clearedAt.Add(3*time.Second))
	if err != nil {
		t.Fatalf("folding the stale typed read: %v", err)
	}

	if got := state.Snapshot(clearedAt.Add(3 * time.Second)).Dialog; got != nil {
		t.Fatalf("the record's own field brought %+v back", got)
	}

	// And a window that arrives afterwards and is newer than the clear still raises it: the
	// suppression is about age, not about the record being the source.
	state, err = state.WithUpdates([]Update{seenAt(PathDialogCode, `"13805"`, clearedAt.Add(4*time.Second))},
		clearedAt.Add(4*time.Second))
	if err != nil {
		t.Fatalf("folding the new window: %v", err)
	}

	if got := state.Snapshot(clearedAt.Add(4 * time.Second)).Dialog; got == nil || got.Code != "13805" {
		t.Fatalf("a dialog the machine raised after the clear gave %+v, want it up again", got)
	}
}
