// The second transport: the picture itself, as pixels over DDP.
//
// # Why the word is not pixels in a JSON body
//
// The word was written one LED at a time through the JSON API — a state body whose segment
// carried an "i" array, first the LED the run starts at, then one colour per LED. The
// controller answered every one of them {"success":true} and drew nothing. On the operator's
// 256x64 panel (morpheus, WLED 14.7.0-mdev) that was measured four ways: a hundred pixels at
// LED 7680 with the segment frozen, the same with it unfrozen, the same with the segment's
// four bounds declared in the body that carried the pixels, and a chunk of sixty colours in
// case the accepted size was far smaller than the 8 KiB budget believed — 200 on all four,
// no error logged, and the operator looked twice at a panel that stayed blank. The firmware's
// /json/state carries no "i" key at all, so a body that was accepted cannot even be read back
// to see what the controller made of it. Geometry writes on the same endpoint do render: the
// progress bar is segment bounds and it has always worked.
//
// So the picture goes on the transport built for pictures. DDP is a UDP datagram of raw RGB
// to port 4048, which is the buffer a WLED controller draws instead of its own segments while
// a stream is live. It carries no document, no segment and no name — a datagram cannot be read
// back and cannot carry a name — so the establishing body still goes out first over JSON, and
// the name the panel reports while the word is up is that body's doing.
//
// # The rate, and why it is not a stream
//
// A still picture needs no frame rate. It needs to outlive the controller's own realtime timeout:
// after that much silence WLED drops live mode and draws its own segments again. That figure is a
// setting on the controller, cfg.if.live.timeout in seconds, and it is not the same on every
// controller — the firmware's default is 2500 ms, and both of this operator's controllers answer
// **25** — so it is read once per light (noteLiveHold) and the rate is chosen against what was read.
// For every hold of two seconds or more that is the same 35 datagrams pushed again once a second
// (pixelRepeat): 2.5 times inside the default and 25 times inside the 25 s these controllers
// report, which survives one repeat arriving late or being lost. Faster buys nothing (the bytes
// never change) and costs the panel's WiFi: 16,384 pixels is 35 datagrams, so once a second is
// about 50 kB/s for as long as the word holds. It is not the JSON write budget of AGENTS.md 5.7:
// that budget is about a controller's single small web server, and a datagram never reaches it.
//
// # The hand-back
//
// When the hold ends the module stops pushing, **asks the controller to leave realtime**, and writes
// the steady frame over JSON. The ask is what makes the frame visible: a JSON state write does not
// end live mode by itself — measured on the device, live stayed true through a state write and went
// false only when the timeout ran out — so a module that only wrote the frame left the panel drawing
// the last pushed picture until the hold lapsed. On a controller holding for 25 s that was twenty-five
// seconds of a stale picture beside a strip that had already changed, which is the defect this
// hand-back exists to remove.
//
// So: one POST of {"live":false} (internal/wled's EndLive), the frame in the same pass, and one read
// of /json/info to prove live is false. A controller that refuses the ask, ignores it, or cannot be
// asked at all falls back to waiting its own hold — the behaviour this module had before — and says
// which path it took in the log. The read is the only proof there is: the pixels cannot be read back
// at all.
package main

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/nothingmn/wled-printer-status/internal/ddp"
	"github.com/nothingmn/wled-printer-status/internal/wled"
)

const (
	// realtimeTimeout is the **default** for how long a controller keeps drawing the pixels of a DDP
	// frame after the last datagram of it: WLED's own realtimeTimeoutMs default of 2500 ms.
	//
	// It is a default and not a fact about the hardware. The firmware makes it a setting —
	// cfg.if.live.timeout, in seconds — and both of this operator's controllers answer 25 there,
	// ten times this, which is exactly how a hand-back that waited this constant out left a panel on
	// a stale picture. The figure is therefore read from the controller once per light (see noteLiveHold)
	// and this stands only when the controller cannot be asked.
	realtimeTimeout = 2500 * time.Millisecond

	// pixelRepeat is how often a picture that is being held is pushed again: once a second, for the
	// length of the hold.
	//
	// A still picture needs only enough repeats to survive the controller's own hold, and one a
	// second is 2.5 times inside the 2500 ms default and 25 times inside the 25 s these controllers
	// report, while tolerating one late or lost repeat. The arithmetic behind the choice is in the
	// package comment above; the short of it is that this is 35 datagrams a second of identical
	// bytes, which is what a held picture costs and the least that will keep the panel drawing it.
	pixelRepeat = time.Second

	// quickRepeat is the floor under the one case where the repeat goes faster than pixelRepeat: a
	// controller whose own hold is shorter than two seconds, where a second of silence is more than
	// half of it. It is WLED's own resolution on the setting — cfg.if.live.timeout is whole seconds —
	// and it is the fastest this module has ever pushed a picture.
	quickRepeat = 250 * time.Millisecond

	// handbackMargin is how long past the controller's hold the hand-back waits when it has to wait
	// at all. The hold is the firmware's number and this module's clock is not the same clock, so the
	// read is taken a quarter of a second after the last moment the controller could still be drawing.
	handbackMargin = 250 * time.Millisecond
)

// liveHoldReader is a controller that can say how long it keeps drawing a pushed picture.
//
// It is an interface of its own rather than a method on strip because a controller that cannot be
// asked is a case in its own right — the 2500 ms default is exactly what it gets — and so is a
// controller that cannot be asked to leave realtime. Two small interfaces make both cases expressible
// without every fake controller in the tests growing a method it has nothing to say about.
type liveHoldReader interface {
	LiveTimeout(ctx context.Context) (time.Duration, error)
}

// realtimeEnder is a controller that can be asked to leave realtime now, rather than waited out.
type realtimeEnder interface {
	EndLive(ctx context.Context) error
}

// repeatFor is how often a held picture is pushed again against the hold the controller reports.
//
// It is pixelRepeat — once a second — for every hold of two seconds or more, which is both numbers
// this module has met: 2500 ms by the firmware's default and 25 s on the operator's controllers. The
// only case it changes is a hold shorter than that, where half of it is the fastest rate that keeps
// a still picture alive; it is floored at quickRepeat. It never goes faster than pixelRepeat for a
// hold of two seconds or more, and nothing here makes a controller see more datagrams than 0.10.1
// sent it.
func repeatFor(hold time.Duration) time.Duration {
	half := hold / 2

	switch {
	case hold <= 0:
		return pixelRepeat
	case half >= pixelRepeat:
		return pixelRepeat
	case half < quickRepeat:
		return quickRepeat
	default:
		return half
	}
}

// pixelPush is one controller's pixel transport, as this package uses it.
//
// It is an interface for the reason strip is one: a test watches the frames without a socket.
// Send takes the whole display in the controller's own order — pixel (x, y) is y*width+x — and
// Close releases the socket it opened.
type pixelPush interface {
	Send(frame []wled.RGB) error
	Close() error
}

// dialPixels opens the pixel transport for one controller's address, which is the base URL the
// operator set, and for a display of that many pixels.
//
// It is a separate function so that writer.dialPixels can be replaced in a test, and it is
// called once per writer and not once per frame: a socket opened a second is a socket closed a
// second.
func dialPixels(address string, pixels int) (pixelPush, error) {
	target, err := pixelTarget(address)
	if err != nil {
		return nil, err
	}

	return ddp.New(target, pixels)
}

// pixelTarget turns the controller's base URL into the "host:port" DDP is addressed to.
//
// The port is not a setting and is not read from the controller: WLED starts its DDP receiver
// in the firmware on 4048 whatever else is configured. The host is the one the operator named,
// so a module pointed at a second panel pushes at that panel — the address comes from the same
// setting the JSON client was built from and cannot drift from it.
func pixelTarget(address string) (string, error) {
	trimmed := strings.TrimSpace(address)
	if trimmed == "" {
		return "", fmt.Errorf("%w: the controller's address is not known", errNoPixelTarget)
	}

	parsed, err := url.Parse(trimmed)
	if err != nil {
		return "", fmt.Errorf("%w: %q is not an address: %v", errNoPixelTarget, address, err)
	}

	host := parsed.Hostname()
	if host == "" {
		return "", fmt.Errorf("%w: %q names no host", errNoPixelTarget, address)
	}

	return net.JoinHostPort(host, strconv.Itoa(ddp.DefaultPort)), nil
}

// errNoPixelTarget is why a controller's address could not be turned into a DDP target. The
// address is a setting, so this is a configuration mistake and it is said as one rather than
// sent as a datagram to nowhere.
var errNoPixelTarget = errors.New("the controller's address cannot be pushed to")

// wordFrame lays the word out as the whole panel, in the controller's own pixel order: the
// event's colour where the rasteriser lit a pixel, and the background everywhere else.
//
// The whole panel and not the rows the word sits in, because a datagram names where its pixels
// go and nothing else: the pixels outside the band would keep whatever the live buffer held
// from the frame before, which on the first push of a hold is the steady picture the panel was
// showing. Naming all 16,384 pixels costs sixteen more datagrams than a band of 35 rows and
// leaves nothing on the panel that this module did not decide.
func wordFrame(geometry panel, lit []int, colour wled.RGB) []wled.RGB {
	frame := make([]wled.RGB, geometry.width*geometry.height)

	for index := range frame {
		frame[index] = finishedWordBackground
	}

	for _, index := range lit {
		if index >= 0 && index < len(frame) {
			frame[index] = colour
		}
	}

	return frame
}

// pixelSender is the transport for this writer's controller, opened on first use.
//
// One socket per writer for the writer's whole life, and the writer's own goroutine is the only
// caller: a socket opened and closed per event would be a socket per minute on a light that is
// meant to be quiet, and it would need a lock the rest of this file does not.
func (w *writer) pixelSender(geometry panel) (pixelPush, error) {
	if w.push != nil {
		return w.push, nil
	}

	dial := w.dialPixels
	if dial == nil {
		dial = dialPixels
	}

	push, err := dial(w.where, geometry.width*geometry.height)
	if err != nil {
		return nil, err
	}

	w.push = push

	return push, nil
}

// closePixels releases the socket, and is called on the way out of the writer's goroutine.
//
// Nothing is sent to say goodbye: a datagram that stops arriving is how this transport ends, and a
// controller left in realtime goes back to its own segments when its hold runs out — its own hold,
// not this module's default, which is why the figure is read from it (see noteLiveHold). A writer
// that stops with a picture up asks it to leave instead: see leaveRealtime.
func (w *writer) closePixels() {
	if w.push == nil {
		return
	}

	_ = w.push.Close()
	w.push = nil
}

// pushWord puts one picture on the panel and returns when the controller has taken every
// datagram of it.
//
// A failed push is returned rather than retried here: the caller owns the retry, the log line
// and the hold, and a second retry path inside this one would be two answers to one question.
func (w *writer) pushWord(frame []wled.RGB) error {
	geometry := w.paintPanel()

	push, err := w.pixelSender(geometry)
	if err != nil {
		return err
	}

	if err := push.Send(frame); err != nil {
		return err
	}

	// The array that reached the controller, published for GET /frames: it is the picture on the
	// wall, and no reconstruction from a frame can say better than this what that is.
	w.publishPixels(frame, geometry.width, geometry.height)

	return nil
}

// republish pushes the picture a hold is already showing again.
//
// This is the whole of what keeps a picture on the panel: the controller drops live mode after its
// own realtime hold of silence, so a still picture is pushed again once a second for as long as it
// holds. For the word and for the patterns the bytes are the ones the hold started with — the
// picture does not move, which is why nothing here rebuilds it. A composed frame is the exception:
// its rotation is a function of the clock, so it is drawn again at the moment it goes out and the
// hold's own copy is replaced with what the panel now holds.
//
// A repeat is a write to the light, so it is recorded like any other write, through report. The
// rule it keeps is the one /status is read by: last_send answers "when did this module last write
// to this light", and a hold can last a minute — leaving the repeats out left the field standing
// at the instant the hold began, which is a change-age wearing a write-age label.
func (w *writer) republish(held *heldEvent) error {
	return w.report(func() error {
		push, err := w.pixelSender(w.paintPanel())
		if err != nil {
			return err
		}

		frame := held.frame

		if held.picture != nil {
			if frame, err = held.event.draw(w.paintPanel(), w.now()); err != nil {
				return err
			}

			held.frame = frame
		}

		return push.Send(frame)
	})
}

// until is how long the writer may wait before looking again: the earlier of the hold's end and
// the next repeat of the picture it is holding.
//
// A hold with no picture — one whose pixels never went out — waits only for its deadline, which
// is why the frame is checked for rather than trusted: a repeat of nothing would be a datagram a
// second carrying no word.
func (w *writer) until(held *heldEvent, wait time.Duration) time.Duration {
	if held.frame == nil {
		return wait
	}

	due := held.repush.Sub(w.now())
	if due < 0 {
		due = 0
	}

	if due < wait {
		return due
	}

	return wait
}

// confirmRealtime reads what the controller says about live mode, once, right after the picture's
// pixels have gone out.
//
// It is the only read-back this transport has. A datagram cannot be acknowledged and the
// firmware reports no per-LED colours, so "live=true" is the whole of what the device will say
// about the picture — and "live=false" is the one failure worth a line, because it means the
// panel is drawing its own segments and not the pixels just sent. The line names the picture by
// what it is — the word, the pattern's name, or "composed" — so that a pattern which did not take is
// not reported as the finished word.
func (w *writer) confirmRealtime(ctx context.Context, label, noun string) {
	info, err := w.light.Info(ctx)

	switch {
	case err != nil:
		w.logf("%s: the %q %s's pixels were pushed to %s and whether the panel took realtime cannot be read: %v",
			name, label, noun, w.where, err)
	case !info.Live:
		w.logf("%s: the %q %s's pixels were pushed to %s and the controller reports live=false: the panel is drawing its own segments and not the %s",
			name, label, noun, w.where, noun)
	}
}

// holdFor is how long this light keeps drawing a picture pushed into it after the last datagram:
// what the controller said, or realtimeTimeout when it could not be asked.
func (w *writer) holdFor() time.Duration {
	if w.liveHold > 0 {
		return w.liveHold
	}

	return realtimeTimeout
}

// repeat is how often this writer pushes a held picture again, chosen against this light's own hold.
func (w *writer) repeat() time.Duration {
	return repeatFor(w.holdFor())
}

// noteLiveHold asks the controller how long it keeps a pushed picture, once, and remembers it.
//
// One read per light per process life. cfg.if.live.timeout is a setting a person changes in WLED's
// own interface, not something that moves under this module, and a read per hold would be a request
// per event for a number that has not changed. A failure is not a failure of the picture: the 2500 ms
// default stands and the log says so, because a wrong hold is the delay this whole path exists to
// remove and a person reading the log is the one who can go and fix it.
func (w *writer) noteLiveHold(ctx context.Context) {
	if w.holdRead {
		return
	}

	w.holdRead = true

	reader, ok := w.light.(liveHoldReader)
	if !ok {
		w.logf("%s: %s cannot be asked how long it holds a pushed picture, so the %s default stands for "+
			"its repeats and for the wait a hand-back falls back to", name, w.where, realtimeTimeout)

		return
	}

	hold, err := reader.LiveTimeout(ctx)
	switch {
	case err != nil:
		w.logf("%s: %s's own realtime hold could not be read, so the %s default stands: %v",
			name, w.where, realtimeTimeout, err)
	case hold <= 0:
		w.logf("%s: %s reports a realtime hold of %s, so the %s default stands",
			name, w.where, hold, realtimeTimeout)
	default:
		w.liveHold = hold

		w.logf("%s: %s holds a pushed picture for %s (its own realtime timeout), so a held picture is "+
			"pushed again every %s", name, w.where, hold, w.repeat())
	}
}

// leaveRealtime asks the light to leave realtime at the hand-back, and reports whether it did.
//
// This is what makes the steady frame visible instead of merely written. A JSON state write does not
// end live mode by itself, and the module used to rely on the hold lapsing instead — 2500 ms by the
// firmware's default, 25 s on this operator's controllers, which is a panel left on a stale picture
// for twenty-five seconds while the strip beside it had already changed. WLED's state parser does
// end realtime on {"live":false}, so the ask goes out first and the frame is written in the same
// pass; /json/info is then read once, because the ask's answer is not the controller's state.
//
// A controller that refuses, ignores or cannot be asked reports false, and the caller waits that
// controller's own hold out — slow, but the behaviour this module had before. Whichever it is, the
// log says which path was taken and with which number.
func (w *writer) leaveRealtime(ctx context.Context) bool {
	ender, ok := w.light.(realtimeEnder)
	if !ok {
		w.logf("%s: %s cannot be asked to leave realtime, so the steady frame waits out its %s hold",
			name, w.where, w.holdFor())

		return false
	}

	if err := ender.EndLive(ctx); err != nil {
		w.logf("%s: %s did not leave realtime when asked, so the steady frame waits out its %s hold: %v",
			name, w.where, w.holdFor(), err)

		return false
	}

	info, err := w.light.Info(ctx)

	switch {
	case err != nil:
		w.logf("%s: %s was asked to leave realtime and whether it did cannot be read, so the steady "+
			"frame waits out its %s hold: %v", name, w.where, w.holdFor(), err)

		return false
	case info.Live:
		w.logf("%s: %s still reports live=true after being asked to leave realtime, so the steady "+
			"frame waits out its %s hold", name, w.where, w.holdFor())

		return false
	}

	return true
}

// confirmHandback proves the light went back to its own segments after an event that held it.
//
// It runs after the steady frame has been written, because the frame is what the panel shows once
// live mode ends. Where the controller left realtime when it was asked, there is nothing to wait for
// and the frame is already the visible picture: the read that proved it is the one leaveRealtime took,
// and this says so in one line. Where it did not — refused, ignored, or unable to be asked — the wait
// is that controller's own hold, read from the controller, and the read is taken past it.
//
// A controller that has still not left live mode is said so plainly: it is not a failure of the
// frame, but it is the fact that the frame is not on the panel yet.
//
// The line says "the picture" and not "the word" because a diagnostic pattern holds the panel
// through the same path, and the hold it ends is already gone by the time this runs: the label
// would have to be carried on the writer for one word of a log line, and which picture it was is
// on the lines either side of it.
func (w *writer) confirmHandback(ctx context.Context, left bool) {
	if left {
		w.logf("%s: the picture is off the panel and %s left realtime when asked, so the steady frame "+
			"is what it is showing: the light is back on its own segments", name, w.where)

		return
	}

	select {
	case <-ctx.Done():
		return
	case <-w.after(w.holdFor() + handbackMargin):
	}

	info, err := w.light.Info(ctx)

	switch {
	case err != nil:
		w.logf("%s: the picture is off the panel and whether %s has left realtime cannot be read: %v",
			name, w.where, err)
	case info.Live:
		w.logf("%s: the picture is off the panel and %s still reports live=true, so the panel is still drawing the pixels: its own segments return when its %s realtime hold runs out",
			name, w.where, w.holdFor())
	default:
		w.logf("%s: the picture is off the panel and %s reports live=false: the light is back on its own segments",
			name, w.where)
	}
}
