package printer

import (
	"encoding/json"
	"strings"
	"time"

	"github.com/prusa3d/prusa-connect/sdk/deviceapi"
)

// RecordFromDevice reads the parts of a device the host answered with that this
// package tracks.
//
// Everything else a Device carries is left behind on purpose: the capabilities,
// the tags and the firmware are facts about the machine rather than readings of
// what it is doing, and a caller that wants them has the Device in its hand
// already. The state tree is handed over as it came — this package accumulates
// it and does not rewrite it. The dialog is carried because its code is the one
// thing on the record that names a problem specifically enough to say something
// about: see Dialog.
func RecordFromDevice(device deviceapi.Device) Record {
	record := Record{
		ID:        device.ID,
		Name:      device.Name,
		Connected: device.Connected,
		Retired:   device.Retired,
		State:     device.State,
		Dialog:    dialogFromDevice(device),
	}

	for _, issue := range device.Issues {
		record.Issues = append(record.Issues, Issue{
			Reason:   issue.Reason,
			Severity: issue.Severity,
			Detail:   issue.Detail,
		})
	}

	return record
}

// dialogFromDevice is the dialog a machine is waiting on, out of both places the
// host can carry one, and nil when it is waiting on nothing.
//
// Two places, because the typed field and the state tree disagree in practice and
// neither may be allowed to erase the other. The type is read first:
// `deviceapi.Dialog` is what the host's own payload builds from the state tree, and
// it is the field the sdk documents as the one a module branches on. The tree is
// read as well, because on a live instance the ordinary device listing has been
// seen answering `dialog: null` while its state map still held
// `"/dialog/code": "13805"` under a machine that was visibly waiting on a person.
// A null typed field is therefore **not** "no dialog": it is a field this build got
// no answer from, and the tree beside it is the same fact from the other end of the
// same read.
//
// The typed fields win where both carry one — they are the host's reading of the
// machine's own words — and the tree fills in whatever the type left empty.
//
// The buttons are left behind: a module cannot answer a dialog through a light, so
// a label nothing here can press is not a fact any picture uses.
func dialogFromDevice(device deviceapi.Device) *Dialog {
	held := Dialog{}
	open := false

	if device.Dialog != nil {
		open = true
		held = Dialog{Code: device.Dialog.Code, Title: device.Dialog.Title, Text: device.Dialog.Text}
	}

	if fromTree := dialogInState(device.State); fromTree != nil {
		open = true

		if held.Code == "" {
			held.Code = fromTree.Code
		}

		if held.Title == "" {
			held.Title = fromTree.Title
		}

		if held.Text == "" {
			held.Text = fromTree.Text
		}
	}

	if !open {
		return nil
	}

	return &held
}

// dialog is what the machine's screen is waiting on a person for at this moment, and nil when it
// waits for nothing.
//
// It is asked of the accumulated tree first and of the record second, and that order is the whole
// of the fix this function exists for. The record is read every fifteen seconds, so a dialog known
// only from there reached the light fifteen seconds after the machine raised it — measured on the
// operator's own panel on 2026-12-10, a `13805` dialog open at 14:34:48 and the light still amber
// at 14:35:03 — and stayed for up to another fifteen after the machine dropped it. The tree is fed
// by the telemetry stream, a window a second, and `/dialog/code` is a path the machine publishes
// like any other: it arrives and clears at that rate, so the light follows the machine rather than
// the host's reading of it.
//
// The record still answers: a machine that reports the dialog only in the request that reads it
// shows up here through the record's own field, and the record's fields fill in whichever of the
// code, the heading and the body the tree is silent about. See dialogFromDevice for why the two
// sources are both read at all.
func (s State) dialog() *Dialog {
	fromTree, told := dialogSubtree(s.tree)
	held := s.record.Dialog

	// The tree has been told something about a dialog — even if what it says is that there is none,
	// which is what a null on every path means — so it answers, and the record only fills the gaps.
	if told {
		if fromTree == nil {
			return nil
		}

		if held != nil {
			if fromTree.Code == "" {
				fromTree.Code = held.Code
			}

			if fromTree.Title == "" {
				fromTree.Title = held.Title
			}

			if fromTree.Text == "" {
				fromTree.Text = held.Text
			}
		}

		return fromTree
	}

	// The tree says nothing at all about a dialog, so the record's own field is the only word there
	// is — and a record carries no date. A clear that has been observed is newer than an undated
	// observation, so a read whose cache has not caught up cannot raise the dialog again through
	// here either: that was the relapse, a light back to red three seconds after the machine said
	// it was done.
	if !s.dialogRaises(time.Time{}) {
		return nil
	}

	return copyDialog(held)
}

// dialogRaises reports whether an observation made at seen may say a dialog is up, given the clear
// this state has already seen.
//
// An undated observation — the zero time, which is every read — may raise a dialog only while no
// clear has been observed at all. A dated one may raise one whenever it is strictly newer than the
// clear. That is the whole ordering: a later dialog raises immediately, an older one never again.
func (s State) dialogRaises(seen time.Time) bool {
	if s.dialogGoneAt.IsZero() {
		return true
	}

	return seen.After(s.dialogGoneAt)
}

// isDialogPath reports whether one path of the tree belongs to the dialog's own subtree.
func isDialogPath(path string) bool {
	return strings.HasPrefix(path, dialogPathRoot)
}

// dialogSubtree reports the dialog the accumulated tree holds, and whether it holds the subtree at
// all.
//
// The second answer is what tells "the machine cleared the dialog" from "the machine has never said
// anything about one". Both read as no dialog, but the first has to outrank a record that has not
// caught up yet, and the second has to leave the record free to say there is one — which is the
// difference between a light that follows the machine and a light that flickers red for a second
// every time a record read arrives.
func dialogSubtree(tree map[string]json.RawMessage) (*Dialog, bool) {
	if held := dialogInState(tree); held != nil {
		return held, true
	}

	for _, path := range []string{PathDialogCode, PathDialogTitle, PathDialogText} {
		if _, ok := tree[path]; ok {
			return nil, true
		}
	}

	return nil, false
}

// forgetDialog drops the accumulated dialog subtree: the host no longer holds a dialog, so the
// paths it published while one was up are not facts about the printer any more.
//
// It is called from a record read, and from the telemetry window that publishes the dialog's paths
// as null — the two ways the machine says it is waiting on nobody. A window about anything else must
// not do it: the very window that carries `/dialog/code` would drop it in the same breath, and the
// light would flicker red-on, red-off a second at a time, which is why this is not part of put.
func (s *State) forgetDialog() {
	for path := range s.tree {
		if strings.HasPrefix(path, dialogPathRoot) {
			delete(s.tree, path)
		}
	}
}

// dialogInState reads the reserved dialog subtree of the state tree, and nil when
// the machine is showing nothing there.
//
// It is the dialog as the machine published it, one path at a time: a code that is
// a string or a bare number, and the heading and body when this firmware sends them
// at all. A subtree with none of the three is no dialog — the host writes these
// paths only while one is up — which is why the answer is nil and not an empty
// dialog: an empty one would be a picture asking for a person.
func dialogInState(state map[string]json.RawMessage) *Dialog {
	if len(state) == 0 {
		return nil
	}

	held := Dialog{
		Code:  stateText(state[PathDialogCode]),
		Title: stateText(state[PathDialogTitle]),
		Text:  stateText(state[PathDialogText]),
	}

	if held.Code == "" && held.Title == "" && held.Text == "" {
		return nil
	}

	return &held
}

// stateText is one path's value as the text a picture can use: the string a machine
// published, or a bare number written as its own digits, and empty for anything
// else.
//
// Both spellings happen. The host's own fixtures carry a code as `"13501"` and as
// `13501`, and a code read as nothing because a firmware left out the quotes would
// be a dialog this module silently ignored.
func stateText(value json.RawMessage) string {
	if len(value) == 0 {
		return ""
	}

	var text string

	if err := json.Unmarshal(value, &text); err == nil {
		return strings.TrimSpace(text)
	}

	var number json.Number

	if err := json.Unmarshal(value, &number); err == nil {
		return number.String()
	}

	return ""
}
