package oauth2

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"reflect"
	"regexp"
	"strings"
	"testing"

	"github.com/MontFerret/ferret/v2"
	ferretnet "github.com/MontFerret/ferret/v2/pkg/net"
	ferrethttp "github.com/MontFerret/ferret/v2/pkg/net/http"
	"github.com/MontFerret/ferret/v2/pkg/runtime"
	"github.com/MontFerret/ferret/v2/pkg/sdk/sdktest"
)

// caseEquivalenceQuery calls every security::oauth2 function once. "NS::name"
// marks each call so variants can respell the namespace and function names
// without changing anything else in the query.
const caseEquivalenceQuery = `
let provider = NS::discover(@issuer, { insecureAllowHTTP: true })
let manual = NS::provider({
	tokenEndpoint: @issuer + "/token",
	insecureAllowHTTP: true
})
let client = NS::client(provider, {
	clientID: "test-client",
	clientSecret: "test-secret"
})
let issued = NS::client_credentials(client, { scope: ["users:read"] })
let refreshed = NS::refresh(client, issued)
let extension = NS::token(client, {
	grant_type: "urn:ietf:params:oauth:grant-type:jwt-bearer",
	assertion: "test-assertion"
})
return {
	manualEndpoint: manual.tokenEndpoint,
	accessToken: NS::access_token(issued),
	refreshToken: NS::refresh_token(refreshed),
	idToken: NS::id_token(issued),
	tokenType: NS::token_type(issued),
	scopes: NS::scopes(refreshed),
	expiresAt: NS::expires_at(issued),
	expired: NS::expired(issued),
	validFor: NS::valid_for(issued),
	header: NS::auth_header(extension)
}
`

var (
	caseEquivalenceCall    = regexp.MustCompile(`NS::([a-z_]+)`)
	caseEquivalenceKeyword = regexp.MustCompile(`(?m)^(let|return)\b`)
)

func TestModuleNamesResolveCaseInsensitively(t *testing.T) {
	t.Parallel()

	server := httptest.NewServer(http.HandlerFunc(serveCaseEquivalenceOAuth))
	// Subtests run in parallel after this function returns, so the server
	// must outlive it.
	t.Cleanup(server.Close)

	network, err := ferretnet.New(
		ferretnet.WithHTTPPolicies(ferrethttp.WithAllowLocalhost(true)),
	)
	if err != nil {
		t.Fatalf("construct network: %v", err)
	}

	tests := []struct {
		name      string
		prelude   string
		namespace string
		function  func(string) string
		keyword   func(string) string
	}{
		{
			name:      "lowercase",
			namespace: "security::oauth2",
			function:  strings.ToLower,
			keyword:   strings.ToLower,
		},
		{
			name:      "uppercase",
			namespace: "SECURITY::OAUTH2",
			function:  strings.ToUpper,
			keyword:   strings.ToUpper,
		},
		{
			name:      "mixed-case",
			namespace: "Security::OAuth2",
			function:  titleSegments,
			keyword:   strings.ToLower,
		},
		{
			name:      "lowercase alias",
			prelude:   "use security::oauth2 as oauth2\n",
			namespace: "oauth2",
			function:  strings.ToLower,
			keyword:   strings.ToLower,
		},
		{
			name:      "uppercase import with mixed-case alias",
			prelude:   "USE SECURITY::OAUTH2 AS OAuth2\n",
			namespace: "OAuth2",
			function:  titleSegments,
			keyword:   strings.ToUpper,
		},
	}

	want := map[string]any{
		"manualEndpoint": server.URL + "/token",
		"accessToken":    "cc-access",
		"refreshToken":   "rotated-refresh",
		"idToken":        "cc-id",
		"tokenType":      "Bearer",
		"scopes":         []any{"users:read"},
		"expiresAt":      nil,
		"expired":        false,
		"validFor":       nil,
		"header":         map[string]any{"Authorization": "Bearer extension-access"},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()

			query := caseEquivalenceCall.ReplaceAllStringFunc(caseEquivalenceQuery, func(call string) string {
				return test.namespace + "::" + test.function(strings.TrimPrefix(call, "NS::"))
			})
			query = test.prelude + caseEquivalenceKeyword.ReplaceAllStringFunc(query, test.keyword)

			harness := sdktest.New(
				t,
				ferret.WithModules(New()),
				ferret.WithNetwork(network),
				ferret.WithRuntimeParam("issuer", runtime.NewString(server.URL)),
			)

			output, err := collectResult(harness.Run(context.Background(), query))
			if err != nil {
				t.Fatalf("run query:\n%s\nerror: %v", query, err)
			}

			var got map[string]any
			if err := json.Unmarshal(output.Data, &got); err != nil {
				t.Fatalf("decode result: %v", err)
			}

			if !reflect.DeepEqual(got, want) {
				t.Fatalf("result = %#v, want %#v", got, want)
			}
		})
	}
}

// titleSegments respells a snake_case name as mixed case, for example
// client_credentials as Client_Credentials.
func titleSegments(name string) string {
	segments := strings.Split(name, "_")
	for i, segment := range segments {
		if segment != "" {
			segments[i] = strings.ToUpper(segment[:1]) + segment[1:]
		}
	}

	return strings.Join(segments, "_")
}

// serveCaseEquivalenceOAuth is a form-aware authorization server that serves
// discovery metadata and deterministic client_credentials, refresh_token, and
// JWT-bearer extension grant responses without expirations.
func serveCaseEquivalenceOAuth(writer http.ResponseWriter, request *http.Request) {
	issuer := "http://" + request.Host

	if request.Method == http.MethodGet && request.URL.Path == "/.well-known/oauth-authorization-server" {
		writeCaseEquivalenceJSON(writer, map[string]any{
			"issuer":         issuer,
			"token_endpoint": issuer + "/token",
		})

		return
	}

	if request.Method != http.MethodPost || request.URL.Path != "/token" {
		http.Error(writer, "unexpected request", http.StatusNotFound)

		return
	}

	clientID, clientSecret, ok := request.BasicAuth()
	if !ok || clientID != "test-client" || clientSecret != "test-secret" {
		http.Error(writer, "invalid client authentication", http.StatusUnauthorized)

		return
	}

	rawBody, err := io.ReadAll(request.Body)
	if err != nil {
		http.Error(writer, "read form", http.StatusBadRequest)

		return
	}

	body, err := url.ParseQuery(string(rawBody))
	if err != nil {
		http.Error(writer, "invalid form", http.StatusBadRequest)

		return
	}

	switch {
	case body.Get("grant_type") == "client_credentials" && body.Get("scope") == "users:read":
		writeCaseEquivalenceJSON(writer, map[string]any{
			"access_token":  "cc-access",
			"token_type":    "Bearer",
			"refresh_token": "cc-refresh",
			"id_token":      "cc-id",
			"scope":         "users:read",
		})
	case body.Get("grant_type") == "refresh_token" && body.Get("refresh_token") == "cc-refresh":
		writeCaseEquivalenceJSON(writer, map[string]any{
			"access_token":  "refreshed-access",
			"token_type":    "Bearer",
			"refresh_token": "rotated-refresh",
		})
	case body.Get("grant_type") == "urn:ietf:params:oauth:grant-type:jwt-bearer" &&
		body.Get("assertion") == "test-assertion":
		writeCaseEquivalenceJSON(writer, map[string]any{
			"access_token": "extension-access",
			"token_type":   "bearer",
		})
	default:
		http.Error(writer, "invalid grant", http.StatusBadRequest)
	}
}

func writeCaseEquivalenceJSON(writer http.ResponseWriter, body map[string]any) {
	writer.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(writer).Encode(body)
}
