package lib

import (
	"fmt"
	"strings"

	"github.com/MontFerret/ferret/v2/pkg/runtime"
)

func requireString(value runtime.Value, operation, name string) (string, error) {
	str, ok := value.(runtime.String)
	if !ok {
		return "", fmt.Errorf("document::pdf %s failed: %s must be a string", strings.ToLower(operation), name)
	}

	return str.String(), nil
}
