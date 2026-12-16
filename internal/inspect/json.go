package inspect

import (
	"bytes"
	"encoding/json"
)

func RenderJSON(r *Report) ([]byte, error) {
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	enc.SetIndent("", "  ")
	if err := enc.Encode(r); err != nil { return nil, err }
	return buf.Bytes(), nil
}
