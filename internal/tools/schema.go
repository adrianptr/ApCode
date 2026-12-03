package tools

import (
	"encoding/json"
	"strings"
)

// schema builds the JSON schema of the arguments of a tool, from the text of
// its properties and the names of the required ones.
func schema(properties string, required ...string) json.RawMessage {
	var b strings.Builder
	b.WriteString(`{"type":"object","properties":`)
	b.WriteString(properties)
	if len(required) > 0 {
		quoted, _ := json.Marshal(required)
		b.WriteString(`,"required":`)
		b.Write(quoted)
	}
	b.WriteString("}")
	return json.RawMessage(b.String())
}
