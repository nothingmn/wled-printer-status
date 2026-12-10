package printer

import (
	"encoding/json"
	"strings"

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
