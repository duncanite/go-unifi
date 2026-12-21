package console_test

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/mycophonic/primordium/fault"
	"go.farcloser.world/xhttp"

	"github.com/duncanite/go-unifi/console"
	"github.com/duncanite/go-unifi/console/consoletest"
)

const origin = "https://192.0.2.1"

func TestHTTPClientRejectsAFingerprintThatIsNotASHA256(t *testing.T) {
	t.Parallel()

	for _, fingerprint := range []string{"zz", "abcd", "AB:CD"} {
		_, err := console.HTTPClient(origin, fingerprint, time.Second)
		if !errors.Is(err, fault.ErrInvalidArgument) || !errors.Is(err, xhttp.ErrPin) {
			t.Fatalf("HTTPClient(%q) err = %v, want ErrInvalidArgument and ErrPin", fingerprint, err)
		}
	}
}

func TestHTTPClientRejectsAPinWithNoConsoleToHoldToIt(t *testing.T) {
	t.Parallel()

	sum := strings.Repeat("ab", sha256.Size)

	for _, url := range []string{"", "192.0.2.1", "https://"} {
		if _, err := console.HTTPClient(url, sum, time.Second); !errors.Is(err, fault.ErrInvalidArgument) {
			t.Fatalf("HTTPClient(%q) err = %v, want ErrInvalidArgument", url, err)
		}
	}
}

func TestHTTPClientTakesAColonSeparatedFingerprint(t *testing.T) {
	t.Parallel()

	const sum = "AA:BB:CC:DD:EE:FF:00:11:22:33:44:55:66:77:88:99:AA:BB:CC:DD:EE:FF:00:11:22:33:44:55:66:77:88:99"

	client, err := console.HTTPClient(origin, sum, time.Second)
	if err != nil {
		t.Fatalf("HTTPClient: %v", err)
	}

	if client.Timeout != time.Second {
		t.Fatalf("Timeout = %v, want 1s", client.Timeout)
	}
}

// TestHTTPClientReachesThePinnedConsoleAndNoOther: the certificate the
// fingerprint names is the console, whoever signed it; any other
// certificate, and any other host, is not.
func TestHTTPClientReachesThePinnedConsoleAndNoOther(t *testing.T) {
	t.Parallel()

	srv := consoletest.New(consoletest.House())
	t.Cleanup(srv.Close)

	sum := sha256.Sum256(srv.Certificate().Raw)

	health := func(url, fingerprint string) error {
		httpClient, err := console.HTTPClient(url, fingerprint, 10*time.Second)
		if err != nil {
			t.Fatalf("HTTPClient: %v", err)
		}

		c, err := console.New(httpClient, srv.URL, consoletest.APIKey, "")
		if err != nil {
			t.Fatal(err)
		}

		_, err = c.Health(t.Context())

		return err
	}

	if err := health(srv.URL, hex.EncodeToString(sum[:])); err != nil {
		t.Fatalf("the pinned console: %v", err)
	}

	if err := health(srv.URL, strings.Repeat("ab", sha256.Size)); !errors.Is(err, xhttp.ErrPinMismatch) {
		t.Fatalf("another certificate's fingerprint: %v, want ErrPinMismatch", err)
	}

	if err := health(origin, hex.EncodeToString(sum[:])); !errors.Is(err, xhttp.ErrPinMismatch) {
		t.Fatalf("a client pinned to another host: %v, want ErrPinMismatch", err)
	}

	// With no fingerprint the system roots apply, and they do not know a
	// certificate the console made for itself.
	if err := health(srv.URL, ""); err == nil {
		t.Fatal("a self-signed console passed the system roots")
	}
}
