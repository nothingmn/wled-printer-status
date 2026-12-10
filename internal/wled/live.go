// Leaving realtime on purpose, and asking a controller how long its own hold is.
//
// # The measurement this file exists for
//
// The module holds a panel by pushing a picture into it over DDP, and a WLED controller draws that
// picture instead of its own segments until a hold lapses: cfg.if.live.timeout seconds of silence,
// with realtimeTimeoutMs = 2500 as the firmware's own default. The default is not what an operator
// necessarily has. Both of this operator's controllers answer 25 there — twenty-five seconds, ten
// times the default — read on 2026-12-10 from http://10.0.0.136/json/cfg and
// http://10.0.0.253/json/cfg, which is the whole reason a hand-back that waited the hold out left a
// panel on the last pushed picture for twenty-five seconds while the strip beside it changed.
//
// # live:false is the way out, and it is the firmware's own
//
// WLED ends realtime when a state body carries "live": false: its state parser reads that key and
// calls exitRealtime(), and it does so *before* it applies the segments in the same body
// (wled00/json.cpp in the 0.14 line, the block that tests root["live"] and branches on its bool).
// That is source-verified rather than measured on these two controllers, because this module was
// not allowed to write to them while the change was made — so a caller asks, then reads
// /json/info, and treats live=false as the proof the ask took. A firmware that ignores the key
// answers live=true there, and the caller waits the hold out instead, which is what this module
// did for every controller before this call existed.
package wled

import (
	"context"
	"fmt"
	"net/http"
	"time"
)

// LiveTimeout reads how long this controller keeps drawing a picture pushed into it after the last
// datagram: cfg.if.live.timeout, in seconds.
//
// It is a read of the controller and not a constant, because the figure is a setting a person
// changes in WLED's own interface and the two controllers this module was proved on answer 25 while
// the firmware's default is 2500 ms. A caller that assumed the default held a panel for ten times
// longer than it expected whenever a picture ended.
//
// A controller that does not carry the key, or carries a number that is not a positive number of
// seconds, is an error rather than a zero: "it did not say" and "it said nothing at all" are two
// different facts, and a caller with a default of its own needs to be able to tell them apart.
func (c *Client) LiveTimeout(ctx context.Context) (time.Duration, error) {
	var document struct {
		Interface struct {
			Live struct {
				// The firmware writes a whole number of seconds. It is read as a float so that a
				// build which writes 2.5 is understood rather than refused as the wrong type.
				Timeout *float64 `json:"timeout"`
			} `json:"live"`
		} `json:"if"`
	}

	if err := c.do(ctx, http.MethodGet, pathConfig, nil, &document); err != nil {
		return 0, err
	}

	seconds := document.Interface.Live.Timeout

	switch {
	case seconds == nil:
		return 0, fmt.Errorf("wled: %s%s carries no if.live.timeout", c.base, pathConfig)
	case *seconds <= 0:
		return 0, fmt.Errorf("wled: %s%s says its realtime timeout is %v seconds", c.base, pathConfig, *seconds)
	}

	return time.Duration(*seconds * float64(time.Second)), nil
}

// EndLive asks the controller to leave realtime now, so that the frame its caller writes next is
// what the light shows rather than the last picture pushed into it.
//
// The body is the whole request: {"live":false} on /json/state, which is the one thing WLED's state
// parser reads to call exitRealtime() — see this file's package comment for why that is source and
// not a measurement. The caller is expected to read /json/info afterwards and to fall back to
// waiting the controller's own hold when it still answers live=true; this call reports only what
// the request itself answered.
//
// It is not a write of {"live":true}, which this package still never sends: entering realtime is
// what a datagram does, and a module that pushed a picture only to hold the light in live mode would
// be a module that blanked somebody's strip on purpose.
func (c *Client) EndLive(ctx context.Context) error {
	if err := c.do(ctx, http.MethodPost, pathState, map[string]bool{"live": false}, nil); err != nil {
		return fmt.Errorf("wled: %s did not leave realtime when asked: %w", c.base, err)
	}

	return nil
}
