package eval

import (
	_ "embed"
	"encoding/json"
)

//go:embed testdata/cases.json
var casesJSON []byte

// Paired cases measure the effect of changing only the Style for the same
// speech. Omitted expected text means keep the Default wording.
//
//go:embed testdata/paired.json
var pairedJSON []byte

// Cases returns the bundled test set.
func Cases() ([]Case, error) {
	var cs []Case
	if err := json.Unmarshal(casesJSON, &cs); err != nil {
		return nil, err
	}
	var pairs []struct{ Name, Transcript, Default, Style, Expected, Language string }
	if err := json.Unmarshal(pairedJSON, &pairs); err != nil {
		return nil, err
	}
	for _, p := range pairs {
		c := Case{Name: p.Name + "-default", Transcript: p.Transcript, Cleanup: p.Default, Language: p.Language, Style: "default"}
		cs = append(cs, c)
		c.Name, c.Style = p.Name+"-"+p.Style, p.Style
		if p.Expected != "" {
			c.Cleanup = p.Expected
		}
		cs = append(cs, c)
	}
	return cs, nil
}
