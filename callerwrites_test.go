package main

// The writes as the caller: every route that changes a binding, a layout, a pause or a moment
// resolves the printer for the person who made the request, and refuses a printer that person may
// not see.
//
// 0.9.1 closed the reads. These are the other half, and they are two defects in one: a caller who
// could configure this module could bind a printer they could not see — and learn it exists from
// the binding — and `GET /pause` and the answer to a delete still listed bindings of other
// people's printers.
//
// The fixture is the module's own routes over one store, a watch on fakes and a host that answers
// per person, so that a test can say which printer is whose and read the store back to see that a
// refused change wrote nothing.

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/prusa3d/prusa-connect/sdk/routesapi"
)

// callerSurface is the editing and reading surface over one store and one host.
type callerSurface struct {
	mux   http.Handler
	live  *runner
	store *configTables
	dir   string
	host  *hostOf
}

// newCallerSurface builds the routes over the set, with a store of its own and a watch on fakes.
func newCallerSurface(t *testing.T, set bindings, host *hostOf) *callerSurface {
	t.Helper()

	forgetSeen()
	forgetBindings()
	current.Store(nil)
	sent.Store(nil)

	t.Cleanup(func() {
		forgetSeen()
		forgetBindings()
		current.Store(nil)
		sent.Store(nil)
	})

	ctx, stop := context.WithCancel(context.Background())
	t.Cleanup(stop)

	light := newFakeStrip()
	tables := storeFor(t, set)

	watch := &runner{
		newSource: func(b binding) (watchSource, error) {
			return &fixedSource{snapshot: printingJob(b.DeviceID, 40)}, nil
		},
		newLight: func(string) (strip, error) { return light, nil },
		logf:     quiet,
		tick:     5 * time.Millisecond,
		grace:    2 * time.Second,
		tables:   tables,
	}

	if err := watch.apply(ctx, set); err != nil {
		t.Fatalf("start the watch: %v", err)
	}

	t.Cleanup(watch.stop)

	fleet := func() devices { return host }

	mux := http.NewServeMux()
	bindingAPI{
		live:   watch,
		fleet:  fleet,
		parent: func() context.Context { return ctx },
		bound:  time.Second,
		tables: tables,
	}.mount(mux)
	tableAPI{
		live:   watch,
		fleet:  fleet,
		tables: tables,
		bound:  time.Second,
		clock:  at,
		zone:   func() string { return "America/Denver" },
	}.mount(mux)

	return &callerSurface{mux: mux, live: watch, store: tables, dir: tables.directory(), host: host}
}

// send runs one request as one person, body and query included, and answers with the status and the
// body as a map. An empty person is a request the host forwarded without naming anybody, which is
// the shape every route refuses.
func (c *callerSurface) send(t *testing.T, person, method, target, body string) (int, map[string]any) {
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
	c.mux.ServeHTTP(recorder, request)

	var answer map[string]any
	if raw := recorder.Body.Bytes(); len(raw) > 0 {
		if err := json.Unmarshal(raw, &answer); err != nil {
			t.Fatalf("%s %s answered something that is not JSON: %v (%s)", method, target, err, raw)
		}
	}

	return recorder.Code, answer
}

// stored is this module's document, exactly as it is on disk: the bytes a refused change must leave
// untouched.
func (c *callerSurface) stored(t *testing.T) string {
	t.Helper()

	document, err := os.ReadFile(storePath(c.dir))
	if err != nil {
		t.Fatalf("read this module's store: %v", err)
	}

	return string(document)
}

// storedPrinters is the printer of every binding the document carries, in the order it holds them:
// what the next start would run, read without resolving anything through a host.
func (c *callerSurface) storedPrinters(t *testing.T) []string {
	t.Helper()

	config, err := c.store.load()
	if err != nil {
		t.Fatalf("load this module's store: %v", err)
	}

	parsed, err := parseBindingEntries(config.Bindings)
	if err != nil {
		t.Fatalf("read the bindings out of the store: %v", err)
	}

	printers := make([]string, 0, len(parsed))

	for _, one := range parsed {
		printers = append(printers, one.Printer)
	}

	return printers
}

// code is the registered code a refusal carries.
func codeOf(t *testing.T, answer map[string]any) string {
	t.Helper()

	found, _ := answer["code"].(string)

	return found
}

// TestThePauseReadAnswersTheCallersOwnPrinters is the finding on the pause route: the answer names
// the caller's bindings and their fates, and a pause kept on somebody else's printer is not in it.
func TestThePauseReadAnswersTheCallersOwnPrinters(t *testing.T) {
	set, host := twoOwners()
	api := newCallerSurface(t, set, host)

	// One pause on the printer this caller may not see, written the way the route writes it.
	if _, err := api.store.revise(func(config *storedConfig) {
		one, err := (pauseRequest{For: "1h"}).pause(pauseOnBinding, "printer-b", at())
		if err != nil {
			t.Fatalf("build the fixture's pause: %v", err)
		}

		setPause(config, one)
	}); err != nil {
		t.Fatalf("write the fixture's pause: %v", err)
	}

	status, body := api.send(t, who, http.MethodGet, "/pause", "")
	if status != http.StatusOK {
		t.Fatalf("GET /pause answered %d for a caller who may see one printer: %v", status, body)
	}

	raw, _ := json.Marshal(body)
	if strings.Contains(string(raw), "printer-b") {
		t.Fatalf("GET /pause answered the other person's printer: %s", raw)
	}

	readings, _ := body["bindings"].([]any)
	if len(readings) != 1 {
		t.Fatalf("GET /pause answers %d bindings, want the one this caller may see: %v", len(readings), body)
	}

	pauses, _ := body["pauses"].([]any)
	if len(pauses) != 0 {
		t.Fatalf("GET /pause answers %d pause rows, want none: this caller has no pause, and the one "+
			"kept is on a printer they may not see: %v", len(pauses), body)
	}
}

// TestTheGlobalPauseStaysInTheAnswer is the half the filter must not take with it: a pause on the
// whole module is about every light on it, so it is everybody's to see.
func TestTheGlobalPauseStaysInTheAnswer(t *testing.T) {
	set, host := twoOwners()
	api := newCallerSurface(t, set, host)

	if status, body := api.send(t, who, http.MethodPut, "/pause", `{"for":"1h"}`); status != http.StatusOK {
		t.Fatalf("PUT /pause answered %d: %v", status, body)
	}

	status, body := api.send(t, who, http.MethodGet, "/pause", "")
	if status != http.StatusOK {
		t.Fatalf("GET /pause answered %d: %v", status, body)
	}

	if paused, _ := body["paused"].(bool); !paused {
		t.Fatalf("GET /pause does not report the global pause that is in force: %v", body)
	}

	if why, _ := body["why"].(string); why != pauseGlobal {
		t.Fatalf("GET /pause says the pause is %q, want %q: %v", why, pauseGlobal, body)
	}
}

// TestTheDeleteAnswerListsOnlyTheCallersOwnBindings is the second read leak: the answer to a delete
// is a list of bindings, and a list of bindings is a list of printers.
func TestTheDeleteAnswerListsOnlyTheCallersOwnBindings(t *testing.T) {
	set, host := twoOwners()
	api := newCallerSurface(t, set, host)

	status, body := api.send(t, who, http.MethodDelete, "/bindings/printer-a", "")
	if status != http.StatusOK {
		t.Fatalf("DELETE /bindings/printer-a answered %d for the caller who may see it: %v", status, body)
	}

	raw, _ := json.Marshal(body)
	if strings.Contains(string(raw), "printer-b") {
		t.Fatalf("the delete's answer names the other person's printer: %s", raw)
	}

	remaining, _ := body["remaining"].([]any)
	if len(remaining) != 0 {
		t.Fatalf("the delete answers %d remaining bindings, want none: the one left is a printer this "+
			"caller may not see: %v", len(remaining), body)
	}

	if count, _ := body["count"].(float64); int(count) != 0 {
		t.Fatalf("the delete answers count %v, want 0: %v", body["count"], body)
	}

	// And the bit beside them: `driving` is about this caller's own printers too, so a module still
	// driving somebody else's binding is not "driving" to the person who has just deleted their last
	// one. A `true` here is a `true` about a printer they may not see.
	if driving, _ := body["driving"].(bool); driving {
		t.Fatalf("the delete answers driving true after the caller's last binding was deleted, and the "+
			"one left is a printer they may not see: %v", body)
	}

	// The delete itself happened: what the caller owns is gone from the module and from its store.
	if left := api.storedPrinters(t); len(left) != 1 || left[0] != "printer-b" {
		t.Fatalf("the store holds %v after the delete, want the one binding that is not the caller's", left)
	}
}

// TestCreatingABindingOnAPrinterTheCallerCannotSeeIsRefused is the write side of the finding: the
// printer is resolved as the caller, so one they cannot see is refused and nothing is written.
func TestCreatingABindingOnAPrinterTheCallerCannotSeeIsRefused(t *testing.T) {
	for _, one := range []struct {
		name    string
		printer string
		because string
	}{
		{name: "a printer somebody else owns", printer: "printer-b", because: "GET /printers"},
		{name: "a printer this server does not hold", printer: "printer-z", because: "GET /printers"},
	} {
		t.Run(one.name, func(t *testing.T) {
			set, host := twoOwners()
			api := newCallerSurface(t, set, host)

			before := api.stored(t)

			status, body := api.send(t, who, http.MethodPost, "/bindings",
				`{"printer":"`+one.printer+`","controller":"http://10.0.0.136"}`)
			if status != http.StatusConflict {
				t.Fatalf("POST /bindings naming %s answered %d, want %d: %v",
					one.printer, status, http.StatusConflict, body)
			}

			if got := codeOf(t, body); got != BindingRefused.Code().String() {
				t.Fatalf("the refusal carries %q, want %q: %v", got, BindingRefused.Code().String(), body)
			}

			// The sentence has to send the caller somewhere they can act: the list they may read.
			detail, _ := body["detail"].(string)
			if !strings.Contains(detail, one.because) {
				t.Fatalf("the refusal reads %q, want it to name %s", detail, one.because)
			}

			if after := api.stored(t); after != before {
				t.Fatalf("a refused create wrote the store: %s", after)
			}
		})
	}
}

// TestCreatingABindingOnAVisiblePrinterStillWorks is the control: the same route, the same caller,
// a printer they may see — resolved by the name the operator gave it, in the wrong case.
func TestCreatingABindingOnAVisiblePrinterStillWorks(t *testing.T) {
	set, host := twoOwners()
	api := newCallerSurface(t, set, host)

	// printerNamed upper-cases the operator's name, which is what makes this a test of the
	// case-insensitive lookup and not of the id.
	status, body := api.send(t, who, http.MethodPost, "/bindings",
		`{"printer":"PRINTER-A","controller":"http://10.0.0.140"}`)
	if status != http.StatusCreated {
		t.Fatalf("POST /bindings naming a printer the caller may see answered %d, want %d: %v",
			status, http.StatusCreated, body)
	}

	if held := api.storedPrinters(t); len(held) != 3 {
		t.Fatalf("the store holds %d bindings after the create, want 3: %v", len(held), held)
	}
}

// invisibleWrites is every write a caller can make to a row that belongs to a printer, aimed at the
// printer this test's caller may not see.
//
// It is written out rather than derived from the mux because the point of the list is to be read:
// a route added later that changes a printer's row has to be added here.
func invisibleWrites() []struct {
	name   string
	method string
	path   string
	body   string
	code   string
} {
	return []struct {
		name   string
		method string
		path   string
		body   string
		code   string
	}{
		{name: "a binding replaced", method: http.MethodPut, path: "/bindings/printer-b",
			body: `{"printer":"printer-b","controller":"http://10.0.0.253"}`},
		{name: "a binding deleted", method: http.MethodDelete, path: "/bindings/printer-b"},
		{name: "a layout replaced", method: http.MethodPut, path: "/bindings/printer-b/layout",
			body: `{"bar":false}`},
		{name: "a layout deleted", method: http.MethodDelete, path: "/bindings/printer-b/layout"},
		{name: "a pause set", method: http.MethodPut, path: "/bindings/printer-b/pause",
			body: `{"for":"1h"}`},
		{name: "a pause cleared", method: http.MethodDelete, path: "/bindings/printer-b/pause"},
		{name: "a moment written", method: http.MethodPut,
			path: "/lights/10.0.0.253/moments/print-finished",
			body: `{"printer":"printer-b","enabled":true,"shows":"Nothing"}`},
		{name: "a moment deleted", method: http.MethodDelete,
			path: "/lights/10.0.0.253/moments/print-finished?printer=printer-b"},
	}
}

// TestEveryWriteOnAnInvisiblePrintersRowIsRefusedAndWritesNothing is the finding closed on four
// surfaces at once: a binding, its layout, its pause and a moment on a light that serves only other
// people's printers are all refused, answered as a name this module does not drive, and the store
// is byte for byte what it was.
func TestEveryWriteOnAnInvisiblePrintersRowIsRefusedAndWritesNothing(t *testing.T) {
	for _, one := range invisibleWrites() {
		t.Run(one.name, func(t *testing.T) {
			set, host := twoOwners()
			api := newCallerSurface(t, set, host)

			before := api.stored(t)

			status, body := api.send(t, who, one.method, one.path, one.body)
			if status != http.StatusNotFound {
				t.Fatalf("%s %s answered %d, want %d: %v", one.method, one.path, status, http.StatusNotFound, body)
			}

			got := codeOf(t, body)
			if got != BindingNotFound.Code().String() && got != ControllerNotFound.Code().String() {
				t.Fatalf("the refusal carries %q, want %q or %q: %v",
					got, BindingNotFound.Code().String(), ControllerNotFound.Code().String(), body)
			}

			// The refusal is the generic one, and says nothing about the other person's machine: the
			// printer's name and the light it sits on appear nowhere in it. The path the caller typed
			// is repeated back in `instance` and `params`, which is their own input and not this
			// module's answer about somebody else.
			detail, _ := body["detail"].(string)

			for _, leak := range []string{"PRINTER-B", "10.0.0.253", "printer-b"} {
				if strings.Contains(detail, leak) {
					t.Fatalf("%s %s named %q in its refusal: %s", one.method, one.path, leak, detail)
				}
			}

			if after := api.stored(t); after != before {
				t.Fatalf("a refused write changed the store: %s", after)
			}
		})
	}
}

// TestAVisiblePrintersOwnWritesStillSucceed is the control for the same eight routes: the caller
// who owns the printer makes each change, and each one is applied.
func TestAVisiblePrintersOwnWritesStillSucceed(t *testing.T) {
	writes := []struct {
		name   string
		method string
		path   string
		body   string
		status int
	}{
		{name: "a binding replaced", method: http.MethodPut, path: "/bindings/printer-a",
			body: `{"printer":"printer-a","controller":"http://10.0.0.136","segment":2}`, status: http.StatusOK},
		{name: "a layout replaced", method: http.MethodPut, path: "/bindings/printer-a/layout",
			body: `{"bar":false}`, status: http.StatusOK},
		{name: "a layout deleted", method: http.MethodDelete, path: "/bindings/printer-a/layout",
			status: http.StatusOK},
		{name: "a pause set", method: http.MethodPut, path: "/bindings/printer-a/pause",
			body: `{"for":"1h"}`, status: http.StatusOK},
		{name: "a pause cleared", method: http.MethodDelete, path: "/bindings/printer-a/pause",
			status: http.StatusOK},
		{name: "a moment written", method: http.MethodPut, path: "/lights/10.0.0.136/moments/print-finished",
			body: `{"printer":"printer-a","enabled":true,"shows":"Nothing"}`, status: http.StatusOK},
		{name: "a moment deleted", method: http.MethodDelete,
			path: "/lights/10.0.0.136/moments/print-finished?printer=printer-a", status: http.StatusOK},
		{name: "a binding deleted", method: http.MethodDelete, path: "/bindings/printer-a",
			status: http.StatusOK},
	}

	for _, one := range writes {
		t.Run(one.name, func(t *testing.T) {
			set, host := twoOwners()
			api := newCallerSurface(t, set, host)

			status, body := api.send(t, who, one.method, one.path, one.body)
			if status != one.status {
				t.Fatalf("%s %s answered %d, want %d: %v", one.method, one.path, status, one.status, body)
			}
		})
	}
}

// TestAHostThatCannotAnswerRefusesAWriteRatherThanWidening is the fail-closed half: a host that does
// not answer is a refusal on every one of these routes, and never a resolve against the fleet.
func TestAHostThatCannotAnswerRefusesAWriteRatherThanWidening(t *testing.T) {
	for _, one := range []struct {
		name   string
		method string
		path   string
		body   string
		status int
	}{
		{name: "a create resolving a printer", method: http.MethodPost, path: "/bindings",
			body: `{"printer":"printer-a","controller":"http://10.0.0.136"}`, status: http.StatusConflict},
		{name: "a delete resolving the binding", method: http.MethodDelete, path: "/bindings/printer-a",
			status: http.StatusServiceUnavailable},
		{name: "the pause read", method: http.MethodGet, path: "/pause",
			status: http.StatusServiceUnavailable},
	} {
		t.Run(one.name, func(t *testing.T) {
			set, host := twoOwners()
			host.err = errors.New("the host is not answering")

			api := newCallerSurface(t, set, host)
			before := api.stored(t)

			status, body := api.send(t, who, one.method, one.path, one.body)
			if status != one.status {
				t.Fatalf("%s %s answered %d with a host that cannot answer, want %d: %v",
					one.method, one.path, status, one.status, body)
			}

			if after := api.stored(t); after != before {
				t.Fatalf("%s %s wrote the store with a host that cannot answer: %s", one.method, one.path, after)
			}
		})
	}
}

// TestARequestWithNoCallerIsRefusedEveryWrite keeps the same rule the other routes already hold: a
// request the host attributed to nobody resolves nothing and changes nothing.
func TestARequestWithNoCallerIsRefusedEveryWrite(t *testing.T) {
	for _, one := range invisibleWrites() {
		t.Run(one.name, func(t *testing.T) {
			set, host := twoOwners()
			api := newCallerSurface(t, set, host)

			before := api.stored(t)

			// The same path, written for the printer the caller does see: the refusal must be about
			// the missing caller and not about the printer.
			path := strings.ReplaceAll(one.path, "printer-b", "printer-a")
			path = strings.ReplaceAll(path, "10.0.0.253", "10.0.0.136")
			body := strings.ReplaceAll(one.body, "printer-b", "printer-a")

			status, answer := api.send(t, "", one.method, path, body)
			if status != http.StatusForbidden {
				t.Fatalf("%s %s with no caller answered %d, want %d: %v",
					one.method, path, status, http.StatusForbidden, answer)
			}

			if got := codeOf(t, answer); got != NotPermitted.Code().String() {
				t.Fatalf("the refusal carries %q, want %q: %v", got, NotPermitted.Code().String(), answer)
			}

			if after := api.stored(t); after != before {
				t.Fatalf("a request with no caller changed the store: %s", after)
			}
		})
	}
}

// TestTheManifestSaysWhatAPanelPictureCarries is the egress sentence held to what the module really
// draws. A panel picture carries far more than a colour and a short word: it carries the printer's
// name and the job's, the percentage, the time left, the finish time, the temperatures, the material
// and the layer — as pixels. The five entries are one sentence written five times, because one
// controller and the next are the same connection to the same kind of device.
func TestTheManifestSaysWhatAPanelPictureCarries(t *testing.T) {
	var sends []string

	for _, line := range strings.Split(readManifest(t), "\n") {
		if rest, found := strings.CutPrefix(strings.TrimSpace(line), "sends: "); found {
			sends = append(sends, rest)
		}
	}

	if len(sends) != 5 {
		t.Fatalf("module.yaml carries %d egress sends, want one per declared light slot", len(sends))
	}

	for i, one := range sends {
		if one != sends[0] {
			t.Fatalf("egress entry %d sends %q and the first sends %q: the five entries are one connection and one sentence",
				i, one, sends[0])
		}
	}

	// Everything a person's panel shows, named as what crosses.
	for _, want := range []string{
		"printer's name", "job's name", "percentage", "time left", "finish time",
		"elapsed print time", "state as a word and a colour",
		"temperatures", "material", "layer",
	} {
		if !strings.Contains(sends[0], want) {
			t.Fatalf("the egress sends does not name %q, and a panel picture carries it: %q", want, sends[0])
		}
	}

	// And the two true statements about what is written where stay: a state write on 80, pixels
	// over DDP on 4048.
	for _, want := range []string{"HTTP port 80", "state", "DDP", "4048", "pixels"} {
		if !strings.Contains(sends[0], want) {
			t.Fatalf("the egress sends no longer says %q: %q", want, sends[0])
		}
	}
}

// TestTheNewestChangelogHeadingIsTheVersion is the release's third half: the tag, the manifest and
// the binary are held together by TestTheVersionAgreesInBothHalves, and this is the changelog
// heading an operator reads beside them. A heading left behind at the old number is a release whose
// entry does not exist.
func TestTheNewestChangelogHeadingIsTheVersion(t *testing.T) {
	version := strings.TrimSpace(strings.TrimPrefix(
		firstLineWith(t, readManifest(t), "version: "), "version: "))

	if version == "" {
		t.Fatal("module.yaml declares no version, so there is no number for the heading to be")
	}

	changelog, err := os.ReadFile("CHANGELOG.md")
	if err != nil {
		t.Fatalf("read CHANGELOG.md: %v", err)
	}

	var heading string

	for _, line := range strings.Split(string(changelog), "\n") {
		if rest, found := strings.CutPrefix(line, "## "); found {
			heading = rest

			break
		}
	}

	if name, _, _ := strings.Cut(heading, " — "); name != version {
		t.Fatalf("the newest changelog heading is %q and module.yaml declares %q", heading, version)
	}
}

// firstLineWith is the first line of document that has prefix, or the empty string.
func firstLineWith(t *testing.T, document, prefix string) string {
	t.Helper()

	for _, line := range strings.Split(document, "\n") {
		if strings.HasPrefix(line, prefix) {
			return line
		}
	}

	t.Fatalf("the document carries no line starting %q", prefix)

	return ""
}
