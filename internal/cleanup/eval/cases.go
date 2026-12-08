package eval

import (
	_ "embed"
	"encoding/json"
)

//go:embed testdata/cases.json
var casesJSON []byte

// Cases returns the bundled test set.
func Cases() ([]Case, error) {
	var cs []Case
	err := json.Unmarshal(casesJSON, &cs)
	return cs, err
}
