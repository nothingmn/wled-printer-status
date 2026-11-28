package main

// Who may see a light, and what a bulk write may touch: the surfaces the marketplace audit found
// still answering as the extension.
//
// Four classes are proved here, one test each, over one fixture — two printers on two lights, one
// of them the caller's:
//
//   - `POST /refresh` sweeps and answers the caller's own bindings, and a row about a printer they
//     may not see is not in the answer at all (R10, R11, R14);
//   - `POST /devices/{name}/restore` on a light that serves only somebody else's printers is refused
//     as a light this module does not drive, and nothing is dialled (R9, R14, R12);
//   - `POST /lights/{name}/ignore` names no binding whose printer the caller may not see (R10, R9);
//   - `GET /lights`, `GET /controllers` and `GET /devices/{name}/…` give one answer about whether a
//     light is this caller's to see (R8, R9, R10).
//
// The fixture mounts the routes the process mounts, over a store of its own, a watch holding the
// set, and a host that answers per person — so a test reads the answer a screen would get, not a
// handler assembled some other way.

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/prusa3d/prusa-connect/sdk/routesapi"
)

// visibilitySurface is the routes that name a light or a printer, over one store and one host.
type visibilitySurface struct {
	mux    http.Handler
	tables *configTables

	// dials counts the clients built for a light. A route that must be refused before anything is
	// dialled is proved by this staying at zero.
	mu    sync.Mutex
	dials []string
}

// newVisibilitySurface builds the surface over twoOwners' set — one printer on each of two lights,
// one printer per person — with a store holding both lights and five declared slots naming them.
func newVisibilitySurface(t *testing.T) *visibilitySurface {
	t.Helper()

	forgetSeen()
	forgetBindings()
	forgetPreview()
	current.Store(nil)
	sent.Store(nil)

	t.Cleanup(func() {
		forgetSeen()
		forgetBindings()
		forgetPreview()
		current.Store(nil)
		sent.Store(nil)
	})

	set, host := twoOwners()
	surface := &visibilitySurface{}

	tables := storeWithLights(t, set, "http://10.0.0.136", "http://10.0.0.253")
	surface.tables = tables

	ctx, stop := context.WithCancel(context.Background())
	t.Cleanup(stop)

	live := &runner{held: set, layout: defaultLayout(), logf: quiet}

	fleet := func() devices { return host }

	slots := func() []declaredLight {
		return []declaredLight{
			{Slot: 1, Address: "http://10.0.0.136", Filled: true},
			{Slot: 2, Address: "http://10.0.0.253", Filled: true},
			{Slot: 3},
			{Slot: 4},
			{Slot: 5},
		}
	}

	light := newFakeDevice()

	mux := http.NewServeMux()

	bindingAPI{
		live:   live,
		fleet:  fleet,
		parent: func() context.Context { return ctx },
		bound:  time.Second,
		tables: tables,
	}.mount(mux)

	tableAPI{live: live, fleet: fleet, tables: tables, bound: time.Second}.mount(mux)

	deviceAPI{
		live:   live,
		fleet:  fleet,
		bound:  time.Second,
		tables: tables,
		newDevice: func(address string) (controllerConfig, error) {
			surface.mu.Lock()
			surface.dials = append(surface.dials, address)
			surface.mu.Unlock()

			return light, nil
		},
	}.mount(mux)

	lightsAPI{live: live, fleet: fleet, bound: time.Second, tables: tables, slots: slots}.mount(mux)

	refreshAPI{fleet: fleet, bound: time.Second}.mount(mux)

	surface.mux = mux

	return surface
}

// storeWithLights is this module's document holding the set's bindings and a row per light, which is
// what an installed module has: the bindings it drives, and the lights they are driven on.
func storeWithLights(t *testing.T, set bindings, addresses ...string) *configTables {
	t.Helper()

	entries, err := storeEntries(set.identified())
	if err != nil {
		t.Fatalf("render the fixture's bindings for its store: %v", err)
	}

	document := storedConfig{Version: storeVersion, Bindings: entries}

	for _, address := range addresses {
		document.Lights = append(document.Lights, storedLight{
			Address:     address,
			CallsItself: "wled-" + nameOfController(lightKey(address)),
			Firmware:    "0.14.0",
			Pixels:      256,
			Kind:        lightKindStrip,
			ProbedAt:    at().UTC().Format(time.RFC3339),
		})
	}

	dir := t.TempDir()

	if _, err := saveStore(dir, document); err != nil {
		t.Fatalf("write the fixture's store: %v", err)
	}

	tables := &configTables{}
	tables.grant(dir)

	return tables
}

// send runs one request as one person and answers with the status and the body as a map.
func (s *visibilitySurface) send(t *testing.T, person, method, target, body string) (int, map[string]any) {
	t.Helper()

	path, query, _ := strings.Cut(target, "?")

	request, err := routesapi.Request{
		Method:    method,
		Path:      path,
		Query:     query,
		Body:      []byte(body),
		Principal: person,
	}.HTTP(context.Background())
	if err != nil {
		t.Fatalf("build %s %s as %q: %v", method, target, person, err)
	}

	recorder := httptest.NewRecorder()
	s.mux.ServeHTTP(recorder, request)

	var answer map[string]any
	if raw := recorder.Body.Bytes(); len(raw) > 0 {
		if err := json.Unmarshal(raw, &answer); err != nil {
			t.Fatalf("%s %s answered something that is not JSON: %v (%s)", method, target, err, raw)
		}
	}

	return recorder.Code, answer
}

// dialled is every address a client was built for, in order.
func (s *visibilitySurface) dialled() []string {
	s.mu.Lock()
	defer s.mu.Unlock()

	return append([]string(nil), s.dials...)
}

// TestTheRefreshSweepsOnlyTheCallersOwnPrinters is the bulk write as the caller: the sweep and its
// answer are the intersection of what this module drives and what this person may see, so the row
// for a printer they may not see is absent rather than blanked, and the counters count the caller's
// own.
func TestTheRefreshSweepsOnlyTheCallersOwnPrinters(t *testing.T) {
	for _, one := range []struct {
		person      string
		visible     string
		hidden      string
		hiddenLight string
	}{
		{person: who, visible: "printer-a", hidden: "printer-b", hiddenLight: "10.0.0.253"},
		{person: other, visible: "printer-b", hidden: "printer-a", hiddenLight: "10.0.0.136"},
	} {
		t.Run(one.person, func(t *testing.T) {
			surface := newVisibilitySurface(t)

			// Neither target is driven: the fixture has a watch that holds the set and starts no
			// driver, so each row answers "not being driven" — which is enough to prove which rows
			// the sweep chose, and it touches no controller.
			offerPreviews([]*previewTarget{
				{binding: "printer-a", printer: "printer-a", light: "10.0.0.136",
					where: "http://10.0.0.136", segment: -1, whole: true},
				{binding: "printer-b", printer: "printer-b", light: "10.0.0.253",
					where: "http://10.0.0.253", segment: -1, whole: true},
			})

			status, body := surface.send(t, one.person, http.MethodPost, "/refresh", "")
			if status != http.StatusOK {
				t.Fatalf("POST /refresh answered %d for %s: %v", status, one.person, body)
			}

			rows, _ := body["lights"].([]any)
			if len(rows) != 1 {
				t.Fatalf("POST /refresh answered %d rows for %s, want the one binding they may see: %v",
					len(rows), one.person, body)
			}

			row, _ := rows[0].(map[string]any)
			if got, _ := row["binding"].(string); got != one.visible {
				t.Fatalf("the sweep answered %q for %s, want %q", got, one.person, one.visible)
			}

			if count, _ := body["count"].(float64); int(count) != 1 {
				t.Fatalf("the answer counts %v bindings for %s, want 1: %v", body["count"], one.person, body)
			}

			// Nothing about the other person's printer is in the answer: not its id, not its light.
			raw, _ := json.Marshal(body)
			for _, leak := range []string{one.hidden, one.hiddenLight} {
				if strings.Contains(string(raw), leak) {
					t.Fatalf("POST /refresh as %s named %q: %s", one.person, leak, raw)
				}
			}
		})
	}
}

// TestTheRefreshWithNoVisiblePrinterSaysThereIsNothing is the other end of the same filter: a caller
// who may see none of the module's printers is answered the sentence a fresh install gets, rather
// than a count of somebody else's lights.
func TestTheRefreshWithNoVisiblePrinterSaysThereIsNothing(t *testing.T) {
	surface := newVisibilitySurface(t)

	offerPreview(&previewTarget{binding: "printer-b", printer: "printer-b", light: "10.0.0.253",
		where: "http://10.0.0.253", segment: -1, whole: true})

	status, body := surface.send(t, "user:stranger", http.MethodPost, "/refresh", "")
	if status != http.StatusOK {
		t.Fatalf("POST /refresh answered %d for a caller who may see no printer: %v", status, body)
	}

	if count, _ := body["count"].(float64); int(count) != 0 {
		t.Fatalf("the answer covers %v bindings for a caller who may see none: %v", body["count"], body)
	}

	note, _ := body["note"].(string)
	if !strings.Contains(note, "nothing to refresh") {
		t.Fatalf("the note reads %q, and it has to say there is nothing to refresh", note)
	}

	raw, _ := json.Marshal(body)
	if strings.Contains(string(raw), "10.0.0.253") {
		t.Fatalf("the answer named the light of a printer this caller may not see: %s", raw)
	}
}

// TestARestoreOnALightTheCallerCannotSeeIsRefusedAndDialsNothing is the destructive half of the
// finding: a light whose only printer is somebody else's answers as a light this module does not
// drive — the same code, the same sentence and the same status a name nobody knows gets — and no
// client is built for it, so nothing is read, written or rebooted.
func TestARestoreOnALightTheCallerCannotSeeIsRefusedAndDialsNothing(t *testing.T) {
	surface := newVisibilitySurface(t)

	status, refused := surface.send(t, who, http.MethodPost, "/devices/10.0.0.253/restore",
		`{"snapshot":"2026-11-19T18:30:00Z","confirm":true}`)
	if status != http.StatusNotFound {
		t.Fatalf("a restore on a light whose printer this caller may not see answered %d, want %d: %v",
			status, http.StatusNotFound, refused)
	}

	if got := codeOf(t, refused); got != ControllerNotFound.Code().String() {
		t.Fatalf("the refusal carries %q, want %q: %v", got, ControllerNotFound.Code().String(), refused)
	}

	if dials := surface.dialled(); len(dials) != 0 {
		t.Fatalf("the refusal built a client for %v, so it dialled a light it was refusing", dials)
	}

	// The same request for a name the module does not know at all: the same status and the same
	// sentence, because a light that is invisible must not answer as an existing one.
	unknownStatus, unknown := surface.send(t, who, http.MethodPost, "/devices/10.0.0.9/restore",
		`{"snapshot":"2026-11-19T18:30:00Z","confirm":true}`)

	if unknownStatus != status || detailOf(t, unknown) != detailOf(t, refused) {
		t.Fatalf("an invisible light answers %d %q and an unknown one answers %d %q: the two must be one answer",
			status, detailOf(t, refused), unknownStatus, detailOf(t, unknown))
	}

	// And the control: the caller's own light is resolved, so the route is not simply refusing every
	// restore. A light it may see gets past the light and is refused about the snapshot it named
	// instead — which is the fixture holding none, not a refusal of the light.
	_, own := surface.send(t, who, http.MethodPost, "/devices/10.0.0.136/restore",
		`{"snapshot":"2026-11-19T18:30:00Z","confirm":true}`)

	if got := codeOf(t, own); got != SnapshotNotFound.Code().String() {
		t.Fatalf("a restore on the caller's own light carries %q, want %q: %v",
			got, SnapshotNotFound.Code().String(), own)
	}
}

// TestTheIgnoreRefusalNamesNoInvisibleBinding is the refusal as the caller: a light in use cannot be
// ignored, and the sentence that says so names the bindings this person may see and no others — so
// the refusal is not a list of somebody else's device ids.
func TestTheIgnoreRefusalNamesNoInvisibleBinding(t *testing.T) {
	surface := newVisibilitySurface(t)

	status, refused := surface.send(t, who, http.MethodPost, "/lights/10.0.0.253/ignore", "")
	if status != http.StatusConflict {
		t.Fatalf("ignoring a light that serves only another person's printer answered %d, want %d: %v",
			status, http.StatusConflict, refused)
	}

	if got := codeOf(t, refused); got != LightRefused.Code().String() {
		t.Fatalf("the refusal carries %q, want %q: %v", got, LightRefused.Code().String(), refused)
	}

	detail := detailOf(t, refused)
	if strings.Contains(detail, "printer-b") {
		t.Fatalf("the refusal named the other person's binding: %q", detail)
	}

	if !strings.Contains(detail, "cannot be ignored") {
		t.Fatalf("the refusal reads %q, and it has to say the light cannot be ignored", detail)
	}

	// The control: a binding the caller may see is still named, because it is theirs to read.
	status, own := surface.send(t, who, http.MethodPost, "/lights/10.0.0.136/ignore", "")
	if status != http.StatusConflict {
		t.Fatalf("ignoring the light the caller's own printer is on answered %d, want %d: %v",
			status, http.StatusConflict, own)
	}

	if !strings.Contains(detailOf(t, own), "printer-a") {
		t.Fatalf("the refusal reads %q, and it has to name the binding this caller may see", detailOf(t, own))
	}
}

// TestLightsAndControllersAndDevicesAgreeAboutWhoMaySeeALight is the split closed: a light is the
// caller's to see or it is not, and the four routes that name one say the same thing. A light whose
// only printer is somebody else's is not a card on GET /lights, its slot is drawn empty, GET
// /controllers omits it, and the two routes that take its name answer as a light this module does
// not drive.
func TestLightsAndControllersAndDevicesAgreeAboutWhoMaySeeALight(t *testing.T) {
	surface := newVisibilitySurface(t)

	for _, one := range []struct {
		person  string
		visible string
		hidden  string
	}{
		{person: who, visible: "10.0.0.136", hidden: "10.0.0.253"},
		{person: other, visible: "10.0.0.253", hidden: "10.0.0.136"},
	} {
		t.Run(one.person, func(t *testing.T) {
			status, controllers := surface.send(t, one.person, http.MethodGet, "/controllers", "")
			if status != http.StatusOK {
				t.Fatalf("GET /controllers answered %d: %v", status, controllers)
			}

			listed := namesIn(t, controllers, "controllers")
			if len(listed) != 1 || listed[0] != one.visible {
				t.Fatalf("GET /controllers lists %v for %s, want just %q: %v",
					listed, one.person, one.visible, controllers)
			}

			// GET /lights: the card list is the same set, and the slot that names the hidden light
			// is drawn empty — the address and the facts are a fact about a light this person has
			// no row of their own on.
			status, lights := surface.send(t, one.person, http.MethodGet, "/lights", "")
			if status != http.StatusOK {
				t.Fatalf("GET /lights answered %d: %v", status, lights)
			}

			cards := namesIn(t, lights, "lights")
			if len(cards) != 1 || cards[0] != one.visible {
				t.Fatalf("GET /lights lists %v for %s, want just %q: %v",
					cards, one.person, one.visible, lights)
			}

			if count, _ := lights["count"].(float64); int(count) != 1 {
				t.Fatalf("GET /lights counts %v for %s, want 1: %v", lights["count"], one.person, lights)
			}

			slots, _ := lights["slots"].([]any)
			if len(slots) != 5 {
				t.Fatalf("GET /lights answers %d slots, want the declared five: %v", len(slots), lights)
			}

			for _, raw := range slots {
				slot, _ := raw.(map[string]any)

				address, _ := slot["address"].(string)
				filled, _ := slot["filled"].(bool)

				name := ""
				if address != "" {
					name = nameOfController(lightKey(address))
				}

				if name == one.hidden {
					t.Fatalf("GET /lights answers a slot naming %s, a light this caller may not see: %v", one.hidden, slot)
				}

				if filled && name != one.visible {
					t.Fatalf("GET /lights answers a filled slot at %q for %s, and only %q is theirs: %v",
						address, one.person, one.visible, slot)
				}
			}

			// GET /controllers/{name} and the devices routes: the hidden light is refused as a name
			// this module does not drive, with the controller's own code.
			for _, target := range []string{
				"/controllers/" + one.hidden,
				"/devices/" + one.hidden + "/presets",
				"/devices/" + one.hidden + "/snapshot",
			} {
				status, answer := surface.send(t, one.person, http.MethodGet, target, "")
				if status != http.StatusNotFound {
					t.Fatalf("GET %s as %s answered %d, want %d: %v", target, one.person, status, http.StatusNotFound, answer)
				}

				if got := codeOf(t, answer); got != ControllerNotFound.Code().String() {
					t.Fatalf("GET %s as %s carries %q, want %q: %v", target, one.person, got, ControllerNotFound.Code().String(), answer)
				}
			}
		})
	}
}

// namesIn is the `name` of every entry of one list in an answer, which is the light's identity on
// these routes.
func namesIn(t *testing.T, answer map[string]any, list string) []string {
	t.Helper()

	rows, _ := answer[list].([]any)

	out := make([]string, 0, len(rows))

	for _, raw := range rows {
		row, _ := raw.(map[string]any)

		if name, _ := row["name"].(string); name != "" {
			out = append(out, name)
		}
	}

	return out
}

// detailOf is the sentence a refusal carries, which is the part a person reads.
func detailOf(t *testing.T, answer map[string]any) string {
	t.Helper()

	said, _ := answer["detail"].(string)

	return said
}

// TestALightNoBindingDrivesIsStillEverybodys is the half the filter must not take with it: a light
// with no printer on it names no printer, so it is visible to every caller and its segment picker
// still works — which is what schema version 7's light-as-a-thing-of-its-own exists for.
func TestALightNoBindingDrivesIsStillEverybodys(t *testing.T) {
	set, host := twoOwners()
	tables := storeWithLights(t, set, "http://10.0.0.136", "http://10.0.0.253", "http://10.0.0.150")

	forgetSeen()
	t.Cleanup(forgetSeen)

	live := &runner{held: set, layout: defaultLayout(), logf: quiet}
	fleet := func() devices { return host }

	light := newFakeDevice()

	mux := http.NewServeMux()
	deviceAPI{
		live: live, fleet: fleet, bound: time.Second, tables: tables,
		newDevice: func(string) (controllerConfig, error) { return light, nil },
	}.mount(mux)
	lightsAPI{live: live, fleet: fleet, bound: time.Second, tables: tables}.mount(mux)

	surface := &visibilitySurface{mux: mux, tables: tables}

	status, lights := surface.send(t, who, http.MethodGet, "/lights", "")
	if status != http.StatusOK {
		t.Fatalf("GET /lights answered %d: %v", status, lights)
	}

	cards := namesIn(t, lights, "lights")
	found := false

	for _, card := range cards {
		if card == "10.0.0.150" {
			found = true
		}

		if card == "10.0.0.253" {
			t.Fatalf("GET /lights lists the light that serves only another person's printer: %v", cards)
		}
	}

	if !found {
		t.Fatalf("GET /lights lists %v, and a light with no printer on it is everybody's: %v", cards, lights)
	}

	status, answer := surface.send(t, who, http.MethodGet, "/devices/10.0.0.150/presets", "")
	if status != http.StatusOK {
		t.Fatalf("GET a preset list from a light with no printer on it answered %d: %v", status, answer)
	}
}
