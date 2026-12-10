// The two calls a hand-back makes: how long this controller's own realtime hold is, and the one
// write that ends realtime without waiting it out.
//
// Both are asserted against a server in this process, byte for byte where a body is involved: what
// goes down the socket is what the firmware reads, and a struct compared here would be a test of
// this package's encoding rather than of the request a controller is sent.
package wled

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

// cfgBody is /json/cfg as the operator's panel answers it, cut down to the section this package
// reads. The 25 is measured, not invented: http://10.0.0.136/json/cfg and http://10.0.0.253/json/cfg
// both answered {"if":{"live":{"timeout":25,...}}} on 2026-12-10.
const cfgBody = `{
  "rev": [1, 0],
  "vid": 2411200,
  "id": {"md": "WLED", "name": "morpheus"},
  "if": {
    "sync": {"port": 21324, "send": {"en": true, "dir": false, "ret": 0}, "recv": {"en": false, "grp": 1}},
    "live": {"en": true, "mso": false, "port": 5568, "mc": false, "timeout": 25, "maxbri": false, "no-gc": true, "offset": 0}
  },
  "hw": {"led": {"total": 16384, "maxpwr": 850, "maxseg": 16}}
}`

// TestTheControllersOwnHoldIsReadFromItsConfiguration is the read: the figure comes from the
// controller, in seconds, and 25 means twenty-five seconds.
func TestTheControllersOwnHoldIsReadFromItsConfiguration(t *testing.T) {
	server := serve(t, http.StatusOK, cfgBody)

	hold, err := client(t, server.URL).LiveTimeout(context.Background())
	if err != nil {
		t.Fatalf("LiveTimeout: %v", err)
	}

	if hold != 25*time.Second {
		t.Fatalf("the controller's hold reads as %s, want 25s: the firmware's timeout is in seconds", hold)
	}

	// The firmware's own default is written as a whole number of seconds too, and 2500 ms arrives
	// as 2 — truncated by the firmware, not by this package. It is read as said rather than
	// adjusted into something a person did not configure.
	server = serve(t, http.StatusOK, `{"if":{"live":{"timeout":2}}}`)

	hold, err = client(t, server.URL).LiveTimeout(context.Background())
	if err != nil {
		t.Fatalf("LiveTimeout: %v", err)
	}

	if hold != 2*time.Second {
		t.Fatalf("a controller that says 2 reads as %s, want 2s", hold)
	}
}

// TestAControllerThatCannotSayItsHoldIsAnError is the absence, and it is an error rather than a
// zero: the caller has a default of its own, and "it did not say" is what tells it to use one.
func TestAControllerThatCannotSayItsHoldIsAnError(t *testing.T) {
	for _, answer := range []struct {
		name string
		body string
	}{
		{name: "no live section", body: `{"if":{"sync":{"port":21324}}}`},
		{name: "no timeout", body: `{"if":{"live":{"en":true}}}`},
		{name: "zero", body: `{"if":{"live":{"timeout":0}}}`},
		{name: "negative", body: `{"if":{"live":{"timeout":-5}}}`},
		{name: "not a configuration at all", body: `[]`},
	} {
		t.Run(answer.name, func(t *testing.T) {
			server := serve(t, http.StatusOK, answer.body)

			hold, err := client(t, server.URL).LiveTimeout(context.Background())
			if err == nil {
				t.Fatalf("a controller answering %s was read as a hold of %s, want an error", answer.body, hold)
			}

			if hold != 0 {
				t.Fatalf("a failed read answered %s, want no duration at all", hold)
			}
		})
	}
}

// TestTheHandBackAsksForLiveFalse is the write the hand-back makes, as the bytes a controller reads:
// one request, on /json/state, whose whole body is {"live":false}.
//
// It is the one write this package ever sends about realtime, and it is the opposite of the
// {"live":true} that would hijack a strip — the reason the body is pinned here rather than described.
func TestTheHandBackAsksForLiveFalse(t *testing.T) {
	var (
		method string
		path   string
		body   string
	)

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		raw, err := io.ReadAll(r.Body)
		if err != nil {
			t.Errorf("read the request body: %v", err)
		}

		method, path, body = r.Method, r.URL.Path, string(raw)

		_, _ = io.WriteString(w, `{"success":true}`)
	}))
	t.Cleanup(server.Close)

	if err := client(t, server.URL).EndLive(context.Background()); err != nil {
		t.Fatalf("EndLive: %v", err)
	}

	if method != http.MethodPost {
		t.Fatalf("the ask left realtime with %s, want a POST", method)
	}

	if path != "/json/state" {
		t.Fatalf("the ask went to %s, want /json/state", path)
	}

	if strings.TrimSpace(body) != `{"live":false}` {
		t.Fatalf("the ask's body is %q, want {\"live\":false}", body)
	}
}

// TestAControllerThatRefusesTheAskIsAnError is the refusal: a body WLED answers with its own error
// is returned as one, so that the caller can fall back to waiting rather than believing it.
func TestAControllerThatRefusesTheAskIsAnError(t *testing.T) {
	server := serve(t, http.StatusOK, `{"error":9}`)

	if err := client(t, server.URL).EndLive(context.Background()); err == nil {
		t.Fatal("a controller that answered an error was taken as having left realtime")
	}
}
