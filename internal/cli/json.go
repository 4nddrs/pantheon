package cli

import (
	"encoding/json"
	"io"
)

// newJSONEncoder returns the one JSON writer the CLI uses, so every --json output
// has the same indentation and newline behaviour.
func newJSONEncoder(w io.Writer) *json.Encoder {
	encoder := json.NewEncoder(w)
	encoder.SetIndent("", "  ")
	return encoder
}
