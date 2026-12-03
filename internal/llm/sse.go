package llm

import (
	"bufio"
	"io"
	"strings"
)

// sseEvent is one event of a stream of server-sent events.
type sseEvent struct {
	name string
	data string
}

// readSSE reads a stream of server-sent events, and calls f for each one,
// until the stream ends or f returns an error.
func readSSE(r io.Reader, f func(sseEvent) error) error {
	br := bufio.NewReader(r)
	var ev sseEvent
	var data []string
	dispatch := func() error {
		if len(data) == 0 && ev.name == "" {
			return nil
		}
		ev.data = strings.Join(data, "\n")
		out := ev
		ev, data = sseEvent{}, nil
		return f(out)
	}
	for {
		line, err := br.ReadString('\n')
		if line != "" {
			line = strings.TrimRight(line, "\r\n")
			switch {
			case line == "":
				if err := dispatch(); err != nil {
					return err
				}
			case strings.HasPrefix(line, ":"):
				// A comment, such as a keep-alive.
			default:
				field, value, _ := strings.Cut(line, ":")
				value = strings.TrimPrefix(value, " ")
				switch field {
				case "event":
					ev.name = value
				case "data":
					data = append(data, value)
				}
			}
		}
		if err != nil {
			if err == io.EOF {
				return dispatch()
			}
			return err
		}
	}
}
