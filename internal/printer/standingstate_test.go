// The module's state, decided from the machine's word and the job's together.
//
// The report: the operator stopped a print and the module went on saying `IDLE`. The machine publishes the
// stop in `/job/state` and leaves `/state` at `IDLE` — measured on his device as `/state` `IDLE` with
// `/job/state` `STOPPED`, job id 2134, running false — so a state read off `/state` alone could not tell a
// stopped print from one that never started, and the state table's own `STOPPED` row was dead code.
//
// Four questions, and three of them are the ways the new reading could do harm:
//
//  1. **Stopped is read.** An idle machine holding a stopped job is `STOPPED`.
//  2. **Nothing else is invented.** An idle machine holding no job is still `IDLE`.
//  3. **A live machine is never overruled.** A `PRINTING` or `PAUSED` machine with a stopped job beside it
//     is printing or paused: the job word there is a leftover, not a report.
//  4. **A machine with something more specific to say keeps it** — an `ERROR` is not overwritten by a
//     stopped job.
package printer

import (
	"encoding/json"
	"testing"
	"time"
)

// standingAt is the instant these snapshots are taken at.
var standingAt = time.Date(2026, 12, 10, 23, 30, 0, 0, time.UTC)

// standingTree is the tree the operator's device published, with the two words given.
func standingTree(machine, job string) map[string]json.RawMessage {
	tree := make(map[string]json.RawMessage, 2)

	if machine != "" {
		tree[PathState] = json.RawMessage(`"` + machine + `"`)
	}

	if job != "" {
		tree[PathJobState] = json.RawMessage(`"` + job + `"`)
	}

	return tree
}

// standingSnapshot folds one pair of words and takes the snapshot the renderer would be given.
func standingSnapshot(t *testing.T, machine, job string) Snapshot {
	t.Helper()

	record := Record{ID: "printer-1", Name: "Hermes MK4", Connected: true, State: standingTree(machine, job)}

	state, err := Apply(State{}, record, nil, standingAt)
	if err != nil {
		t.Fatalf("folding the printer record: %v", err)
	}

	return state.Snapshot(standingAt)
}

// TestAStoppedJobIsTheMachinesState is the operator's own sequence at the end of it: he paused a print and
// then stopped it, and the machine's word went back to `IDLE` while the job's said `STOPPED`.
func TestAStoppedJobIsTheMachinesState(t *testing.T) {
	snapshot := standingSnapshot(t, StateIdle, StateStopped)

	if !snapshot.State.Known || snapshot.State.Value != StateStopped {
		t.Fatalf("an idle machine holding a stopped job reads %q (known %v), want %q",
			snapshot.State.Value, snapshot.State.Known, StateStopped)
	}

	// And a machine that has gone one step further back to READY says it there too: READY is the same
	// "nothing is happening" word, and it hides the same stop.
	if ready := standingSnapshot(t, StateReady, StateStopped); ready.State.Value != StateStopped {
		t.Fatalf("a ready machine holding a stopped job reads %q, want %q", ready.State.Value, StateStopped)
	}
}

// TestAnIdleMachineWithNoJobIsStillIdle is the assertion that keeps the sentence off every idle machine in
// the room: a printer that finished a job and let its job record go is idle, and stays idle.
func TestAnIdleMachineWithNoJobIsStillIdle(t *testing.T) {
	if snapshot := standingSnapshot(t, StateIdle, ""); snapshot.State.Value != StateIdle {
		t.Fatalf("an idle machine with no job reads %q, want %q", snapshot.State.Value, StateIdle)
	}

	// A job that finished is the ordinary end of a print, and the machine's own word covers it.
	if snapshot := standingSnapshot(t, StateIdle, StateFinished); snapshot.State.Value != StateIdle {
		t.Fatalf("an idle machine whose job finished reads %q, want %q", snapshot.State.Value, StateIdle)
	}
}

// TestALiveMachineIsNeverOverruledByItsJob is the trap: the job record outlives the job in some
// firmwares, so a stopped job beside a working machine must not turn a print into a stop.
func TestALiveMachineIsNeverOverruledByItsJob(t *testing.T) {
	for _, machine := range []string{StatePrinting, StateBusy, StatePaused, StateAttention} {
		if snapshot := standingSnapshot(t, machine, StateStopped); snapshot.State.Value != machine {
			t.Errorf("a %s machine holding a stopped job reads %q", machine, snapshot.State.Value)
		}
	}
}

// TestAMachineWithSomethingMoreSpecificToSayKeepsIt: an error is not a stop, and a word this build has no
// reading of is doubt rather than silence.
func TestAMachineWithSomethingMoreSpecificToSayKeepsIt(t *testing.T) {
	for _, machine := range []string{StateError, StateFinished} {
		if snapshot := standingSnapshot(t, machine, StateStopped); snapshot.State.Value != machine {
			t.Errorf("a %s machine holding a stopped job reads %q", machine, snapshot.State.Value)
		}
	}
}
