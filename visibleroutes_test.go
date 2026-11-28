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

// TestTheIgnoreRouteAnswersAnInvisibleLightAsAnUnknownOne is F2 closed. The ignore routes resolve a
// light from this module's own store, and resolving it there alone re-opened the distinction GET
// /lights was taught to hide (R9): a light whose every printer is somebody else's answered 409 with
// "it is shown by a binding", where a name nobody knows answers 404 — so one guess at a time the
// route listed who else is on this module. The two answers are one answer now: the same status, the
// same code, the same sentence, and nothing written.
func TestTheIgnoreRouteAnswersAnInvisibleLightAsAnUnknownOne(t *testing.T) {
	surface := newVisibilitySurface(t)

	for _, method := range []string{http.MethodPost, http.MethodDelete} {
		invisibleStatus, invisible := surface.send(t, who, method, "/lights/10.0.0.253/ignore", "")
		unknownStatus, unknown := surface.send(t, who, method, "/lights/10.0.0.9/ignore", "")

		if invisibleStatus != http.StatusNotFound {
			t.Fatalf("%s on a light that serves only another person's printer answered %d, want %d: %v",
				method, invisibleStatus, http.StatusNotFound, invisible)
		}

		if got := codeOf(t, invisible); got != LightNotFound.Code().String() {
			t.Fatalf("%s carries %q, want %q: %v", method, got, LightNotFound.Code().String(), invisible)
		}

		// One answer, in the shape a reader compares: the two sentences are the same sentence with the
		// name the caller typed substituted, because that name is their own input and not this
		// module's answer about somebody else's light.
		invisibleSaid := strings.ReplaceAll(detailOf(t, invisible), "10.0.0.253", "a name")
		unknownSaid := strings.ReplaceAll(detailOf(t, unknown), "10.0.0.9", "a name")

		if invisibleStatus != unknownStatus || invisibleSaid != unknownSaid {
			t.Fatalf("%s answers %d %q for a light whose printers are somebody else's, and %d %q for a name "+
				"nobody knows: the two must be one answer, or the route tells a caller that somebody else's "+
				"printer is on that light",
				method, invisibleStatus, detailOf(t, invisible), unknownStatus, detailOf(t, unknown))
		}

		if strings.Contains(detailOf(t, invisible), "printer-b") {
			t.Fatalf("%s named the other person's binding: %q", method, detailOf(t, invisible))
		}
	}

	// Nothing was written: the light is exactly as the store held it.
	config, err := surface.tables.load()
	if err != nil {
		t.Fatalf("read the fixture's store back: %v", err)
	}

	for _, light := range config.Lights {
		if light.Ignored && lightKey(light.Address) == "10.0.0.253" {
			t.Fatalf("a refused ignore wrote the light's row: %+v", light)
		}
	}

	// The control: the caller's own light is still in use, and still refused as such with the
	// binding this caller may read named in the sentence.
	status, own := surface.send(t, who, http.MethodPost, "/lights/10.0.0.136/ignore", "")
	if status != http.StatusConflict {
		t.Fatalf("ignoring the light the caller's own printer is on answered %d, want %d: %v",
			status, http.StatusConflict, own)
	}

	if !strings.Contains(detailOf(t, own), "printer-a") {
		t.Fatalf("the refusal reads %q, and it has to name the binding this caller may see", detailOf(t, own))
	}
}

// previewFixture offers two lights to the preview routes and answers the mux the process serves:
// printer-a on 10.0.0.136 is this test's caller's, printer-b on 10.0.0.253 is the other person's.
//
// Neither writer is running, and each is asked for the geometry its panel reports, so a preview that
// got as far as the writer is a preview stored in that writer's own slot (fired) rather than a
// refusal about geometry. A route that reached the wrong light therefore shows up in the fixture
// rather than in a log.
type previewFixture struct {
	mux         http.Handler
	ours        *writer
	oursLight   *panelStrip
	theirs      *writer
	theirsLight *panelStrip
}

// newPreviewFixture is the fixture over twoOwners' printers, one light each.
func newPreviewFixture(t *testing.T) *previewFixture {
	t.Helper()

	forgetSeen()
	forgetPreview()

	t.Cleanup(func() {
		forgetSeen()
		forgetPreview()
	})

	_, host := twoOwners()

	fixture := &previewFixture{oursLight: newPanelStrip(), theirsLight: newPanelStrip()}

	fixture.ours = newWriter(fixture.oursLight, 128, quiet)
	fixture.ours.where = "http://10.0.0.136"
	fixture.ours.setPanel(fixture.oursLight.info)

	fixture.theirs = newWriter(fixture.theirsLight, 128, quiet)
	fixture.theirs.where = "http://10.0.0.253"
	fixture.theirs.setPanel(fixture.theirsLight.info)

	offerPreviews([]*previewTarget{
		{pen: fixture.ours, printer: "printer-a", light: "10.0.0.136", where: "http://10.0.0.136",
			segment: -1, whole: true},
		{pen: fixture.theirs, printer: "printer-b", light: "10.0.0.253", where: "http://10.0.0.253",
			segment: -1, whole: true},
	})

	fixture.mux = routesOver(func() devices { return host })

	return fixture
}

// send runs one preview request as one person.
func (f *previewFixture) send(t *testing.T, person, path string) (int, map[string]any) {
	t.Helper()

	recorder := httptest.NewRecorder()
	f.mux.ServeHTTP(recorder, requestAs(t, person, http.MethodPost, path))

	var answer map[string]any
	if raw := recorder.Body.Bytes(); len(raw) > 0 {
		if err := json.Unmarshal(raw, &answer); err != nil {
			t.Fatalf("POST %s answered something that is not JSON: %v (%s)", path, err, raw)
		}
	}

	return recorder.Code, answer
}

// TestAPreviewNamingAnInvisiblePrintersLightIsRefusedAndDialsNothing is R14 on the preview routes —
// the finding that the three of them and the finished word took no principal at all, so a caller
// could put a picture on another person's panel for up to five minutes and the answer would name the
// controller it went to.
//
// The request names the other person's light on every preview route. Each one is refused as a light
// this module drives nothing of that the caller may see — the code, the status and the shape an
// unknown name gets — the sentence lists only the caller's own light, and nothing reached the
// writer or the controller: the event slot is empty and the panel was written nothing.
func TestAPreviewNamingAnInvisiblePrintersLightIsRefusedAndDialsNothing(t *testing.T) {
	fixture := newPreviewFixture(t)

	for _, path := range []string{
		"/preview-finished?light=10.0.0.253",
		"/preview-frame?percent=41&light=10.0.0.253",
		"/preview-pattern?pattern=solid&light=10.0.0.253",
	} {
		t.Run(path, func(t *testing.T) {
			fixture.theirs.fired.Store(nil)

			status, answer := fixture.send(t, who, path)
			if status != http.StatusNotFound {
				t.Fatalf("POST %s as %s answered %d, want %d for another person's light: %v",
					path, who, status, http.StatusNotFound, answer)
			}

			if got := codeOf(t, answer); got != ControllerNotFound.Code().String() {
				t.Fatalf("POST %s carries %q, want %q: %v", path, got, ControllerNotFound.Code().String(), answer)
			}

			detail := detailOf(t, answer)
			if !strings.Contains(detail, "10.0.0.136") {
				t.Fatalf("the refusal reads %q, want it to name the light this caller may see", detail)
			}

			if strings.Contains(detail, "printer-b") {
				t.Fatalf("the refusal named the other person's printer: %q", detail)
			}

			if fired := fixture.theirs.fired.Load(); fired != nil {
				t.Fatalf("POST %s stored the %q event on another person's light: the refusal has to happen "+
					"before anything reaches the writer", path, fired.label())
			}

			if wrote := fixture.theirsLight.wrote(); wrote != 0 {
				t.Fatalf("POST %s wrote %d requests to another person's controller", path, wrote)
			}

			if fired := fixture.ours.fired.Load(); fired != nil {
				t.Fatalf("POST %s that named another person's light also fired on the caller's own: %q",
					path, fired.label())
			}
		})
	}
}

// TestThePreviewAnswerNamesOnlyTheCallersOwnLights is the other half: a preview with no light named
// is answered for the caller's own printers and no others, and a caller who may see none of this
// module's lights is told there is nothing to preview rather than handed somebody else's.
func TestThePreviewAnswerNamesOnlyTheCallersOwnLights(t *testing.T) {
	fixture := newPreviewFixture(t)

	// The first caller's light, and only it: neither the other person's controller nor their printer
	// is anywhere in the answer.
	status, answer := fixture.send(t, who, "/preview-pattern?pattern=solid")
	if status != http.StatusAccepted {
		t.Fatalf("POST /preview-pattern answered %d as %s, want %d: %v", status, who, http.StatusAccepted, answer)
	}

	raw, _ := json.Marshal(answer)
	if strings.Contains(string(raw), "10.0.0.253") || strings.Contains(string(raw), "printer-b") {
		t.Fatalf("the answer to %s names the other person's light or printer: %s", who, raw)
	}

	if count, _ := answer["count"].(float64); int(count) != 1 {
		t.Fatalf("the answer covers %v lights for %s, want their one: %v", answer["count"], who, answer)
	}

	if got, _ := answer["controller"].(string); got != "http://10.0.0.136" {
		t.Fatalf("the answer names %q as the controller it painted, want the caller's own", got)
	}

	if fired := fixture.theirs.fired.Load(); fired != nil {
		t.Fatalf("a preview for %s stored an event on another person's light: %q", who, fired.label())
	}

	// And the other person gets the other light, which is the control: the scope is a filter and not
	// a refusal of everything.
	status, answer = fixture.send(t, other, "/preview-pattern?pattern=solid")
	if status != http.StatusAccepted {
		t.Fatalf("POST /preview-pattern answered %d as %s, want %d: %v", status, other, http.StatusAccepted, answer)
	}

	raw, _ = json.Marshal(answer)
	if strings.Contains(string(raw), "10.0.0.136") || strings.Contains(string(raw), "printer-a") {
		t.Fatalf("the answer to %s names the first person's light or printer: %s", other, raw)
	}

	// A caller who may see none of these printers is answered the sentence that says so, and it is a
	// sentence about their own view and not about whose lights exist.
	status, answer = fixture.send(t, "user:stranger", "/preview-pattern?pattern=solid")
	if status != http.StatusServiceUnavailable {
		t.Fatalf("a preview from a caller who may see no printer answered %d, want %d: %v",
			status, http.StatusServiceUnavailable, answer)
	}

	if got := codeOf(t, answer); got != PreviewNotRunning.Code().String() {
		t.Fatalf("the refusal carries %q, want %q: %v", got, PreviewNotRunning.Code().String(), answer)
	}

	raw, _ = json.Marshal(answer)
	if strings.Contains(string(raw), "10.0.0.136") || strings.Contains(string(raw), "10.0.0.253") {
		t.Fatalf("the refusal names a light this caller may not paint: %s", raw)
	}

	// A request the host attributed to nobody resolves nothing and paints nothing: the previews ask
	// the host who is calling, like every other route that acts on a light.
	status, answer = fixture.send(t, "", "/preview-pattern?pattern=solid")
	if status != http.StatusForbidden {
		t.Fatalf("a preview with no caller answered %d, want %d: %v", status, http.StatusForbidden, answer)
	}

	if got := codeOf(t, answer); got != NotPermitted.Code().String() {
		t.Fatalf("the refusal carries %q, want %q: %v", got, NotPermitted.Code().String(), answer)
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
