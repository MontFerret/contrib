package llm

import (
	"context"
	"reflect"
	"regexp"
	"strings"
	"testing"

	"github.com/MontFerret/ferret/v2"
	"github.com/MontFerret/ferret/v2/pkg/sdk/sdktest"
)

func TestFunctionNamesResolveCaseInsensitively(t *testing.T) {
	const query = `
		let model = ai::llm::model("openai", {
			model: "opaque/model-name",
			apiKey: "explicit-test-key"
		})
		let session = ai::llm::session(model, {})
		let first = ai::llm::chat(session, "first turn")
		let fork = ai::llm::fork(session)
		let history = ai::llm::history(fork)
		let reset = ai::llm::reset(session)
		return {
			generated: ai::llm::generate(model, "hello"),
			summary: ai::llm::summarize(model, "long source text"),
			extracted: ai::llm::extract(model, "Ada scored nine", {
				type: "object",
				properties: {
					name: {type: "string"},
					score: {type: "integer"}
				},
				required: ["name", "score"],
				additionalProperties: false
			}),
			classified: ai::llm::classify(model, "I was charged twice", ["billing", "technical"]),
			first: first,
			forkHistory: length(history),
			reset: reset,
			afterReset: length(ai::llm::history(session))
		}
	`

	canonical := regexp.MustCompile(`ai::llm::[a-z_]+`)
	spellings := []struct {
		rewrite func(name string) string
		name    string
	}{
		{
			name:    "lowercase",
			rewrite: func(name string) string { return "ai::llm::" + name },
		},
		{
			name:    "UPPERCASE",
			rewrite: func(name string) string { return "AI::LLM::" + strings.ToUpper(name) },
		},
		{
			name: "Mixed_Case",
			rewrite: func(name string) string {
				return "Ai::Llm::" + strings.ToUpper(name[:1]) + name[1:]
			},
		},
	}

	var (
		expected    any
		expectedRaw []byte
	)

	for _, spelling := range spellings {
		harness := sdktest.New(t, ferret.WithModules(New(WithProviderFactory(newFakeProviderFactory()))))
		script := canonical.ReplaceAllStringFunc(query, func(match string) string {
			return spelling.rewrite(strings.TrimPrefix(match, "ai::llm::"))
		})

		output, err := collectResult(harness.Run(context.Background(), script))
		if err != nil {
			t.Fatalf("%s: unexpected run error: %v", spelling.name, err)
		}

		var decoded any
		decodeOutput(t, output.Data, &decoded)

		if expectedRaw == nil {
			expected, expectedRaw = decoded, output.Data

			continue
		}

		if !reflect.DeepEqual(decoded, expected) {
			t.Fatalf("%s: got %s, want %s", spelling.name, output.Data, expectedRaw)
		}
	}

	var actual struct {
		Classified struct {
			Label string `json:"label"`
		} `json:"classified"`
		Generated string `json:"generated"`
		Summary   string `json:"summary"`
		First     string `json:"first"`
		Extracted struct {
			Name  string `json:"name"`
			Score int    `json:"score"`
		} `json:"extracted"`
		ForkHistory int  `json:"forkHistory"`
		AfterReset  int  `json:"afterReset"`
		Reset       bool `json:"reset"`
	}
	decodeOutput(t, expectedRaw, &actual)

	if actual.Generated != "generated response" ||
		actual.Summary != "generated response" ||
		actual.Extracted.Name != "Ada" ||
		actual.Extracted.Score != 9 ||
		actual.Classified.Label != "billing" ||
		actual.First != "first answer" ||
		actual.ForkHistory != 2 ||
		!actual.Reset ||
		actual.AfterReset != 0 {
		t.Fatalf("unexpected case-parity result: %#v", actual)
	}
}
