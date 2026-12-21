package console

import (
	"fmt"
	"net/http"
	"net/url"
	"time"

	"github.com/mycophonic/primordium/fault"
	"go.farcloser.world/xhttp"
)

// HTTPClient returns the client New takes for the console at origin, with
// timeout bounding each call. The console's certificate is self-signed, so
// the system roots alone refuse it: fingerprint, the certificate's SHA-256
// in hex, pins the console to it instead, and the client then reaches no
// other host. With no fingerprint, the system roots apply.
//
// The transport is xhttp's, at the levels a console can meet: its TLS and
// its key are what its firmware ships, and not the caller's to raise.
func HTTPClient(origin, fingerprint string, timeout time.Duration) (*http.Client, error) {
	config := xhttp.Config{TLS: xhttp.Legacy, Certificates: xhttp.AnyKeys}

	if fingerprint != "" {
		base, err := url.Parse(origin)
		if err != nil || base.Host == "" {
			return nil, fmt.Errorf("%w: console URL %q", fault.ErrInvalidArgument, origin)
		}

		if config.Pin, err = xhttp.NewPin(base.Host, fingerprint); err != nil {
			return nil, fmt.Errorf("%w: %w", fault.ErrInvalidArgument, err)
		}
	}

	client := xhttp.NewClient(config)
	client.Timeout = timeout

	return client, nil
}
