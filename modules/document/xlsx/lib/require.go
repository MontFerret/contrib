package lib

import (
	"fmt"
	"strings"

	"github.com/MontFerret/contrib/modules/document/xlsx/core"
	"github.com/MontFerret/ferret/v2/pkg/runtime"
)

func requireWorkbook(value runtime.Value, operation string) (*core.Workbook, error) {
	workbook, ok := value.(*core.Workbook)
	if !ok {
		return nil, fmt.Errorf("document::xlsx %s failed: expected XLSX workbook handle", strings.ToLower(operation))
	}

	return workbook, nil
}

func requireWorksheet(value runtime.Value, operation string) (*core.Worksheet, error) {
	sheet, ok := value.(*core.Worksheet)
	if !ok {
		return nil, fmt.Errorf("document::xlsx %s failed: expected XLSX worksheet handle", strings.ToLower(operation))
	}

	return sheet, nil
}

func requireString(value runtime.Value, operation, name string) (string, error) {
	str, ok := value.(runtime.String)
	if !ok {
		return "", fmt.Errorf("document::xlsx %s failed: %s must be a string", strings.ToLower(operation), name)
	}

	return str.String(), nil
}
