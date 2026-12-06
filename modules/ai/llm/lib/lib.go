package lib

import (
	"github.com/MontFerret/ferret/v2/pkg/runtime"
)

// RegisterLib registers the ai::llm namespace functions.
func RegisterLib(ns runtime.Namespace) {
	ns.Function().A2().
		Add("model", Model).
		Add("session", Session)

	ns.Function().Var().
		Add("generate", Generate).
		Add("chat", Chat).
		Add("summarize", Summarize).
		Add("extract", Extract).
		Add("classify", Classify)

	ns.Function().A1().
		Add("reset", Reset).
		Add("fork", Fork).
		Add("history", History)
}
