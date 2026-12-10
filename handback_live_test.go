// The hand-back on the wire: the module asks a controller to leave realtime and the frame it writes
// is on the panel in the same step, instead of the module idling for a hold it guessed at.
//
// The defect these tests are written against was measured on the operator's own two controllers on
// 2026-12-10: both answer if.live.timeout: 25 in /json/cfg — twenty-five seconds — while 0.10.1
// carried 2500 ms as a constant. So when a picture ended the module stopped pushing, wrote the steady
// frame over JSON and waited two and a half seconds for a controller that was going to sit on the
// last pushed picture for twenty-five: the panel showed the stale picture while the strip beside it
// had already changed.
//
// These tests are the four shapes that fix has: a controller that leaves realtime when asked, one
// that ignores the ask, one that cannot say how long its hold is, and the rate chosen against what a
// controller reported. The requests are recorded as they go down the socket, because a body is what a
// controller reads and a struct compared here would be a test of this module's own encoder.
package main

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/nothingmn/wled-printer-status/internal/render"
	"github.com/nothingmn/wled-printer-status/internal/wled"
)

// askRequest is one request the test controller was sent, in the order it arrived.
type askRequest struct {
	method string
	path   string
	body   string
}

// liveController is a WLED controller as the hand-back meets it: it holds a pushed picture for a
// while, it answers whether it is live, and it may take or ignore the one write that ends realtime.
type liveController struct {
	mu sync.Mutex

	requests []askRequest
	live     bool

	// hold is what /json/cfg reports as if.live.timeout, in seconds, and 0 means the section is
	// absent — a firmware that cannot be asked.
	hold float64

	// ignores is a controller that answers 200 to {"live":false} and stays live: the case the
	// fallback exists for.
	ignores bool
}

func newLiveController(hold float64, live, ignores bool) *liveController {
	return &liveController{hold: hold, live: live, ignores: ignores}
}

func (c *liveController) server(t *testing.T) *httptest.Server {
	t.Helper()

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		raw, err := io.ReadAll(r.Body)
		if err != nil {
			t.Errorf("read the request body: %v", err)
		}

		c.mu.Lock()
		c.requests = append(c.requests, askRequest{method: r.Method, path: r.URL.Path, body: string(raw)})

		switch r.URL.Path {
		case "/json/info":
			c.mu.Unlock()

			_, _ = io.WriteString(w, `{"leds":{"count":16384,"matrix":{"w":256,"h":64}},"live":`+
				boolJSON(c.isLive())+`}`)

			return
		case "/json/cfg":
			hold := c.hold
			c.mu.Unlock()

			if hold <= 0 {
				_, _ = io.WriteString(w, `{"if":{"sync":{"port":21324}}}`)

				return
			}

			_, _ = io.WriteString(w, `{"if":{"live":{"en":true,"timeout":`+trimNumber(hold)+`}}}`)

			return
		case "/json/state":
			var body struct {
				Live *bool `json:"live"`
			}

			_ = json.Unmarshal(raw, &body)

			left := body.Live != nil && !*body.Live && !c.ignores

			if left {
				c.live = false
			}

			c.mu.Unlock()

			_, _ = io.WriteString(w, `{"success":true}`)

			return
		}

		c.mu.Unlock()

		_, _ = io.WriteString(w, `{"success":true}`)
	}))
	t.Cleanup(server.Close)

	return server
}

func (c *liveController) isLive() bool {
	c.mu.Lock()
	defer c.mu.Unlock()

	return c.live
}

// writes is every state write that carries a body, in order — the power and brightness the writer
// settles at start included, because a test that reads them by index would be reading the module's
// startup as part of the hand-back.
func (c *liveController) writes() []askRequest {
	c.mu.Lock()
	defer c.mu.Unlock()

	bodies := make([]askRequest, 0, len(c.requests))

	for _, request := range c.requests {
		if request.method == http.MethodPost && strings.TrimSpace(request.body) != "" {
			bodies = append(bodies, request)
		}
	}

	return bodies
}

// lastAsks is how many of the writes so far were the ask to leave realtime.
func (c *liveController) lastAsks() int {
	asks := 0

	for _, request := range c.writes() {
		if strings.TrimSpace(request.body) == `{"live":false}` {
			asks++
		}
	}

	return asks
}

// hold waits for the picture to be pushed, then for the hold to end, and hands back what was written
// after the ask. It returns the writes that followed the {"live":false} request, in order.
func (c *liveController) afterTheAsk() []askRequest {
	writes := c.writes()

	for index, request := range writes {
		if strings.TrimSpace(request.body) == `{"live":false}` {
			return writes[index+1:]
		}
	}

	return nil
}

func boolJSON(value bool) string {
	if value {
		return "true"
	}

	return "false"
}

// trimNumber writes a whole number of seconds as the firmware writes one: 25, not 25.0.
func trimNumber(value float64) string {
	return strconv.FormatFloat(value, 'f', -1, 64)
}

// waits is a clock the test can read: every wait the writer armed, in order, kept as the duration it
// asked for rather than as the moment it falls due, because the two questions a test asks are "did it
// wait at all" and "did it wait the controller's own hold".
type waits struct {
	mu     sync.Mutex
	arming []time.Duration
}

func (w *waits) after(d time.Duration) {
	w.mu.Lock()
	defer w.mu.Unlock()

	w.arming = append(w.arming, d)
}

// all is every wait armed so far, in order, for a failure message.
func (w *waits) all() []time.Duration {
	w.mu.Lock()
	defer w.mu.Unlock()

	return append([]time.Duration(nil), w.arming...)
}

func (w *waits) has(d time.Duration) bool {
	w.mu.Lock()
	defer w.mu.Unlock()

	for _, armed := range w.arming {
		if armed == d {
			return true
		}
	}

	return false
}

// TestAHandBackAsksTheControllerToLeaveRealtimeAndPaintsTheFrameInTheSameStep is the defect, on a
// controller that reports the 25 seconds both of the operator's controllers report.
//
// The picture is up, the hold ends, and what must happen in that one pass is the ask — one POST whose
// whole body is {"live":false} — followed by the steady frame, with no wait between them: the panel
// shows the frame about a second after the cause is gone rather than twenty-five seconds later. The
// module must never arm the wait it used to arm, which is the controller's hold plus the margin, and
// the frame that follows must be the plain one — no name, segment 0 in the state's own colour — so
// that it is the hand-back and not the picture's establishing body.
func TestAHandBackAsksTheControllerToLeaveRealtimeAndPaintsTheFrameInTheSameStep(t *testing.T) {
	at := time.Date(2026, time.December, 10, 9, 0, 0, 0, time.UTC)

	controller := newLiveController(25, false, false)
	server := controller.server(t)

	light, err := wled.New(server.URL, wled.WithHTTPClient(server.Client()))
	if err != nil {
		t.Fatalf("wled.New: %v", err)
	}

	var written logs

	clock := newFakeClock(at)

	pen := newWriter(light, 128, written.logf)
	pen.setPanel(wled.Info{LEDCount: 16384, MatrixWidth: 256, MatrixHeight: 64})
	clock.watch(pen)

	armed := &waits{}
	clockAfter := pen.after

	pen.after = func(d time.Duration) <-chan time.Time {
		armed.after(d)

		return clockAfter(d)
	}

	pushed := pushInto(pen)

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	go pen.run(ctx)

	pen.submit(render.Frame{Colour: render.ColourPrinting, Total: 16384, Reason: render.ReasonProgress})

	waitFor(t, "the steady frame to reach the panel", func() bool { return len(controller.writes()) >= 1 })
	clock.waitArmed(t, 0)

	// The panel takes live mode: that is what /json/info answers while a picture is up.
	controller.mu.Lock()
	controller.live = true
	controller.mu.Unlock()

	pen.fire(finishedWordEvent())

	waitFor(t, "the word to reach the panel", func() bool { return pushed.pushed() > 0 })

	// The hold runs out. Nothing here advances the clock by anything but the hold itself, so a module
	// that idled for twenty-five seconds could not show the frame at all: the fake clock never fires a
	// wait the test has not moved it past.
	pen.submit(render.Frame{Colour: render.ColourPrinting, Total: 16384, Reason: render.ReasonProgress})
	clock.Advance(finishedEventHolds)

	waitFor(t, "the ask to leave realtime", func() bool { return controller.lastAsks() == 1 })

	if got := controller.lastAsks(); got != 1 {
		t.Fatalf("the hand-back asked the controller to leave realtime %d times, want once", got)
	}

	after := controller.afterTheAsk()
	if len(after) == 0 {
		t.Fatalf("nothing was written after the ask; the writes were %+v", controller.writes())
	}

	frame := after[0]

	if frame.path != "/json/state" {
		t.Fatalf("the write after the ask went to %s, want /json/state", frame.path)
	}

	var body struct {
		Seg []struct {
			ID    int     `json:"id"`
			Col   [][]int `json:"col"`
			Name  *string `json:"n"`
			On    *bool   `json:"on"`
			Count int     `json:"stop"`
		} `json:"seg"`
	}

	if err := json.Unmarshal([]byte(frame.body), &body); err != nil {
		t.Fatalf("the frame after the ask does not decode: %v\n%s", err, frame.body)
	}

	if len(body.Seg) == 0 || len(body.Seg[0].Col) == 0 {
		t.Fatalf("the frame after the ask carries no colour: %s", frame.body)
	}

	got := body.Seg[0].Col[0]
	want := []int{int(render.ColourPrinting.R), int(render.ColourPrinting.G), int(render.ColourPrinting.B)}

	if len(got) != len(want) || got[0] != want[0] || got[1] != want[1] || got[2] != want[2] {
		t.Fatalf("the frame after the ask is drawn in %v, want the state's colour %v", got, want)
	}

	if body.Seg[0].Name != nil && *body.Seg[0].Name != "" {
		t.Fatalf("the frame after the ask still carries the name %q: that is the picture's establishing body, not the hand-back", *body.Seg[0].Name)
	}

	// The old wait — the controller's hold plus the margin — is what the module did instead of asking.
	// It must not be armed at all, and the log must say which path was taken.
	if armed.has(25*time.Second + handbackMargin) {
		t.Fatalf("the hand-back waited out the controller's 25s hold (%s) instead of asking it to leave realtime", 25*time.Second+handbackMargin)
	}

	lines := strings.Join(written.all(), "\n")

	if !strings.Contains(lines, "left realtime when asked") {
		t.Fatalf("the hand-back did not say the controller left realtime when asked: %q", lines)
	}

	if strings.Contains(lines, "waits out its") {
		t.Fatalf("the hand-back fell back to waiting though the controller left realtime: %q", lines)
	}

	// The figure it learned is the controller's own, and it is on one line a person can read.
	if !strings.Contains(lines, "holds a pushed picture for 25s") {
		t.Fatalf("the module did not report the hold it read from the controller: %q", lines)
	}

	if controller.isLive() {
		t.Fatal("the controller is still in realtime after the hand-back")
	}
}

// TestAControllerThatIgnoresLiveFalseIsWaitedOutForItsOwnHold is the fallback: a controller that
// answers 200 and stays live is not a controller this module can talk out of realtime, so the frame is
// written and the module waits that controller's own hold — read from it, not a constant — and says so.
//
// Both halves are asserted: the ask is made, and the wait is 25 s rather than 2.5 s, because 2.75 s is
// precisely the wait that was wrong.
func TestAControllerThatIgnoresLiveFalseIsWaitedOutForItsOwnHold(t *testing.T) {
	at := time.Date(2026, time.December, 10, 9, 0, 0, 0, time.UTC)

	controller := newLiveController(25, false, true)
	server := controller.server(t)

	light, err := wled.New(server.URL, wled.WithHTTPClient(server.Client()))
	if err != nil {
		t.Fatalf("wled.New: %v", err)
	}

	var written logs

	clock := newFakeClock(at)

	pen := newWriter(light, 128, written.logf)
	pen.setPanel(wled.Info{LEDCount: 16384, MatrixWidth: 256, MatrixHeight: 64})
	clock.watch(pen)

	armed := &waits{}
	clockAfter := pen.after

	pen.after = func(d time.Duration) <-chan time.Time {
		armed.after(d)

		return clockAfter(d)
	}

	pushed := pushInto(pen)

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	go pen.run(ctx)

	pen.submit(render.Frame{Colour: render.ColourPrinting, Total: 16384, Reason: render.ReasonProgress})

	waitFor(t, "the steady frame to reach the panel", func() bool { return len(controller.writes()) >= 1 })
	clock.waitArmed(t, 0)

	controller.mu.Lock()
	controller.live = true
	controller.mu.Unlock()

	pen.fire(finishedWordEvent())

	waitFor(t, "the word to reach the panel", func() bool { return pushed.pushed() > 0 })

	mark := clock.mark()

	pen.submit(render.Frame{Colour: render.ColourPrinting, Total: 16384, Reason: render.ReasonProgress})
	clock.Advance(finishedEventHolds)

	waitFor(t, "the ask to leave realtime", func() bool { return controller.lastAsks() == 1 })
	waitFor(t, "the frame to be written after the ask", func() bool {
		return len(controller.afterTheAsk()) > 0
	})

	lines := strings.Join(written.all(), "\n")

	if !strings.Contains(lines, "still reports live=true after being asked to leave realtime") {
		t.Fatalf("the hand-back did not say the controller ignored the ask: %q", lines)
	}

	// The writer arms the wait after the frame it follows, so the test waits for the arm rather than
	// assuming it has happened.
	clock.waitArmed(t, mark)

	if !armed.has(25*time.Second + handbackMargin) {
		t.Fatalf("the hand-back did not wait the controller's own 25s hold; the waits it armed were %v", armed.all())
	}

	if armed.has(realtimeTimeout + handbackMargin) {
		t.Fatalf("the hand-back waited the %s default against a controller that reported 25s", realtimeTimeout+handbackMargin)
	}

	// Three seconds in, nothing has been said about realtime: at the old 2.75 s wait the line would
	// already be there, and it is not.
	clock.Advance(3 * time.Second)

	if strings.Contains(strings.Join(written.all(), "\n"), "still drawing the pixels") {
		t.Fatalf("the hand-back finished its wait %s in, so it used the default and not the controller's own hold", 3*time.Second)
	}

	// The rest of the hold, and the read that proves it.
	advanceUntil(t, clock, 23*time.Second, "the hand-back to read what the controller says about realtime",
		func() bool { return strings.Contains(strings.Join(written.all(), "\n"), "still drawing the pixels") })

	if !strings.Contains(strings.Join(written.all(), "\n"), "its 25s realtime hold runs out") {
		t.Fatalf("the line about the controller still holding did not name the 25s it reported: %q", written.all())
	}
}

// holdlessStrip is a controller that takes {"live":false} and has nothing to say about how long its
// own hold is: a firmware whose configuration carries no if.live.timeout. The two are separate
// abilities on purpose — see pixels.go's liveHoldReader and realtimeEnder.
type holdlessStrip struct {
	*panelStrip

	mu   sync.Mutex
	ends int
}

func (s *holdlessStrip) EndLive(context.Context) error {
	s.mu.Lock()
	s.ends++
	s.mu.Unlock()

	// A controller that takes the ask leaves realtime, which is what /json/info then reports.
	s.takeRealtime(false)

	return nil
}

func (s *holdlessStrip) asks() int {
	s.mu.Lock()
	defer s.mu.Unlock()

	return s.ends
}

// TestAControllerThatCannotSayItsHoldFallsBackToTheDefault is the absence: a controller that cannot be
// asked how long it holds a picture is not a controller this module refuses, and it is not a hang. The
// 2500 ms default stands, the log says which number is being used, and the hand-back still ends.
func TestAControllerThatCannotSayItsHoldFallsBackToTheDefault(t *testing.T) {
	at := time.Date(2026, time.December, 10, 9, 0, 0, 0, time.UTC)

	strip := &holdlessStrip{panelStrip: newPanelStrip()}

	var written logs

	clock := newFakeClock(at)

	pen := newWriter(strip, 128, written.logf)
	pen.setPanel(strip.info)
	clock.watch(pen)

	pushed := pushInto(pen)

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	go pen.run(ctx)

	pen.submit(render.Frame{Colour: render.ColourPrinting, Total: 16384, Reason: render.ReasonProgress})
	strip.waitForPaints(t, 1)
	clock.waitArmed(t, 0)

	strip.takeRealtime(true)

	pen.fire(finishedWordEvent())

	waitFor(t, "the word to reach the panel", func() bool { return pushed.pushed() > 0 })

	lines := strings.Join(written.all(), "\n")

	// The figure is Go's own formatting of 2500 ms, and the point of the line is that a person can
	// read which number is in force when a controller cannot say.
	if !strings.Contains(lines, "cannot be asked how long it holds a pushed picture, so the 2.5s default stands") {
		t.Fatalf("the module did not say which number it was using: %q", lines)
	}

	mark := clock.mark()

	pen.submit(render.Frame{Colour: render.ColourPrinting, Total: 16384, Reason: render.ReasonProgress})
	clock.Advance(finishedEventHolds)

	// It can be asked to leave, and it does, so the frame follows the ask with no wait at all.
	waitFor(t, "the ask to leave realtime", func() bool { return strip.asks() == 1 })

	waitFor(t, "the steady frame to take the light back", func() bool {
		return len(steadyPaints(strip.panelStrip)) == 2
	})

	clock.waitArmed(t, mark)

	// Nothing hung: the wait the writer keeps after it is the heartbeat, never the hold it does not know.
	if strings.Contains(strings.Join(written.all(), "\n"), "waits out its") {
		t.Fatalf("a controller that left realtime was still waited out: %q", written.all())
	}
}

// TestTheRepeatStaysInsideWhateverHoldTheControllerReports is the rate, as arithmetic: a held picture
// is pushed again once a second against both numbers this module has met — the firmware's 2500 ms
// default and the 25 s both of the operator's controllers report — and never faster than that for any
// hold of two seconds or more.
//
// The one case it changes is a hold shorter than two seconds, where a second of silence is more than
// half of it: half the hold, floored at the firmware's own resolution on the setting. Nothing here
// makes any controller see more datagrams than 0.10.1 sent it.
func TestTheRepeatStaysInsideWhateverHoldTheControllerReports(t *testing.T) {
	for _, shape := range []struct {
		name string
		hold time.Duration
		want time.Duration
	}{
		{name: "the 25s both of the operator's controllers report", hold: 25 * time.Second, want: pixelRepeat},
		{name: "the firmware's 2500 ms default", hold: realtimeTimeout, want: pixelRepeat},
		{name: "the default as the firmware writes it, in whole seconds", hold: 2 * time.Second, want: pixelRepeat},
		{name: "a hold of four seconds", hold: 4 * time.Second, want: pixelRepeat},
		{name: "a hold of 1.5 s, where a second is more than half of it", hold: 1500 * time.Millisecond, want: 750 * time.Millisecond},
		{name: "a hold too short for half of it to be a rate", hold: 400 * time.Millisecond, want: quickRepeat},
		{name: "a controller that said nothing", hold: 0, want: pixelRepeat},
	} {
		t.Run(shape.name, func(t *testing.T) {
			if got := repeatFor(shape.hold); got != shape.want {
				t.Fatalf("a hold of %s is repeated every %s, want %s", shape.hold, got, shape.want)
			}
		})
	}

	// The two numbers that matter, stated as the margin rather than as the constant: the repeat is
	// inside both, and it is the same one second on each.
	for _, hold := range []time.Duration{realtimeTimeout, 25 * time.Second} {
		if repeatFor(hold) != pixelRepeat {
			t.Fatalf("a %s hold changed the repeat away from once a second", hold)
		}

		if repeatFor(hold) >= hold/2 {
			t.Fatalf("a %s hold is repeated every %s, which is not comfortably inside it", hold, repeatFor(hold))
		}
	}

	// A writer that could not ask its controller falls back to the default, and a writer that was
	// told 25 s keeps what it was told.
	if got := (&writer{}).holdFor(); got != realtimeTimeout {
		t.Fatalf("a writer that has not asked its controller holds for %s, want the %s default", got, realtimeTimeout)
	}

	if got := (&writer{liveHold: 25 * time.Second}).holdFor(); got != 25*time.Second {
		t.Fatalf("a writer told 25s holds for %s, want 25s", got)
	}
}
