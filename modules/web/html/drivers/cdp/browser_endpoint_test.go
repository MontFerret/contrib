package cdp

import (
	"strings"
	"testing"

	"github.com/mafredri/cdp/devtool"
)

func TestBrowserEndpointPreservesWebSocketAddress(t *testing.T) {
	for _, address := range []string{
		"ws://127.0.0.1:9222/devtools/browser/fixture?label=a%2Fb+z",
		"wss://browser.example.test/lease/abc%2Fdef?auth=fixture%2Btoken&mode=keep",
	} {
		endpoint, err := New(WithAddress(address)).browserEndpoint(t.Context())
		if err != nil || endpoint != address {
			t.Fatalf("browser endpoint = %q, err = %v; want %q", endpoint, err, address)
		}
	}

	_, err := New(WithAddress("wss://browser.example.test/%Q?token=example-secret")).browserEndpoint(t.Context())
	if err == nil || strings.Contains(err.Error(), "example-secret") {
		t.Fatal("invalid browser endpoint must produce an error without exposing its token")
	}
}

func TestBrowserDirectWebSocket(t *testing.T) {
	ctx, address, client := policyBrowser(t)
	version, err := devtool.New(address).Version(ctx)
	if err != nil {
		t.Fatal(err)
	}

	driver := New(WithAddress(version.WebSocketDebuggerURL), WithAllowedOrigins())
	t.Cleanup(func() { _ = driver.Close() })
	page := policyPage(t, ctx, driver, BlankPageURL)
	if value := policyEvaluate(t, ctx, page, "document.URL"); value != `"about:blank"` {
		t.Fatalf("document.URL = %q; want about:blank", value)
	}

	if err := page.Close(); err != nil {
		t.Fatal(err)
	}
	if err := driver.Close(); err != nil {
		t.Fatal(err)
	}
	if _, err := client.Browser.GetVersion(ctx); err != nil {
		t.Fatalf("browser did not remain available after driver.Close: %v", err)
	}
}
