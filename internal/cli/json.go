package cli

import (
	"encoding/json/jsontext"
	"io"

	"github.com/tspotts/helium-hellbender/internal/jsonx"
)

// writeJSON writes v as indented JSON and a newline, the shape of the --json
// output since v1.
func writeJSON(w io.Writer, v any) error {
	b, err := jsonx.Marshal(v, jsontext.WithIndent("  "))
	if err != nil {
		return err
	}
	_, err = w.Write(append(b, '\n'))
	return err
}
