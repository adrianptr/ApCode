package llm

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"
)

const (
	// idleTimeout is how long a stream may stay silent.
	idleTimeout = 90 * time.Second
	// maxErrorBody is how much of an error answer is read.
	maxErrorBody = 8 << 10
)

// apiError is a failure that the service reported, or a network failure.
type apiError struct {
	status  int           // The HTTP status, or zero.
	message string        // What the service said.
	wait    time.Duration // When to ask again, according to the service, or zero.
}

func (e *apiError) Error() string {
	if e.status == 0 {
		return e.message
	}
	return fmt.Sprintf("%d: %s", e.status, e.message)
}

// newClient makes the client that talks to a service. It does not follow
// redirects: a key must not be sent anywhere that the profile does not name.
func newClient() *http.Client {
	transport := http.DefaultTransport.(*http.Transport).Clone()
	transport.ResponseHeaderTimeout = 2 * time.Minute
	return &http.Client{
		Transport:     transport,
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}
}

// idleBody ends a stream that goes silent.
type idleBody struct {
	io.ReadCloser
	timer *time.Timer
}

func (b *idleBody) Read(p []byte) (int, error) {
	n, err := b.ReadCloser.Read(p)
	b.timer.Reset(idleTimeout)
	return n, err
}

func (b *idleBody) Close() error {
	b.timer.Stop()
	return b.ReadCloser.Close()
}

// post sends a JSON body and returns the answer, which the caller closes. A
// status that is not a success becomes an apiError.
func post(ctx context.Context, client *http.Client, url string, header map[string]string, body any) (io.ReadCloser, error) {
	data, err := json.Marshal(body)
	if err != nil {
		return nil, err
	}
	ctx, cancel := context.WithCancel(ctx)
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, url, bytes.NewReader(data))
	if err != nil {
		cancel()
		return nil, err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "text/event-stream")
	req.Header.Set("User-Agent", "ApCode")
	for k, v := range header {
		req.Header.Set(k, v)
	}
	resp, err := client.Do(req)
	if err != nil {
		cancel()
		return nil, &apiError{message: cleanNetError(err)}
	}
	if resp.StatusCode < 200 || resp.StatusCode > 299 {
		defer cancel()
		defer resp.Body.Close()
		raw, _ := io.ReadAll(io.LimitReader(resp.Body, maxErrorBody))
		return nil, &apiError{status: resp.StatusCode, message: errorMessage(raw, resp), wait: resetWait(resp.Header, time.Now())}
	}
	timer := time.AfterFunc(idleTimeout, cancel)
	return &cancelBody{ReadCloser: &idleBody{resp.Body, timer}, cancel: cancel}, nil
}

// cancelBody frees the context of the request when the body is closed.
type cancelBody struct {
	io.ReadCloser
	cancel context.CancelFunc
	once   sync.Once
}

func (b *cancelBody) Close() error {
	err := b.ReadCloser.Close()
	b.once.Do(b.cancel)
	return err
}

// cleanNetError gives the reason of a network failure without the address,
// which the user knows.
func cleanNetError(err error) string {
	text := err.Error()
	if i := strings.LastIndex(text, ": "); i >= 0 && strings.Contains(text, "\"http") {
		return text[i+2:]
	}
	return text
}

// errorMessage reads the message of an error answer: the one of the JSON body
// that the services send, or else the start of the text.
func errorMessage(raw []byte, resp *http.Response) string {
	var body struct {
		Error json.RawMessage `json:"error"`
		Msg   string          `json:"message"`
	}
	if json.Unmarshal(raw, &body) == nil {
		var detail struct {
			Message string `json:"message"`
		}
		if json.Unmarshal(body.Error, &detail) == nil && detail.Message != "" {
			return detail.Message
		}
		var text string
		if json.Unmarshal(body.Error, &text) == nil && text != "" {
			return text
		}
		if body.Msg != "" {
			return body.Msg
		}
	}
	text := strings.TrimSpace(string(raw))
	if text == "" {
		return http.StatusText(resp.StatusCode)
	}
	if len(text) > 300 {
		text = text[:300] + "..."
	}
	return text
}

// resetWait tells how long the service wants the client to wait, from the
// headers of an answer: the usual one, then those of the two protocols.
func resetWait(h http.Header, now time.Time) time.Duration {
	if v := h.Get("Retry-After"); v != "" {
		if secs, err := strconv.ParseFloat(v, 64); err == nil {
			return time.Duration(secs * float64(time.Second))
		}
		if at, err := http.ParseTime(v); err == nil {
			return max(at.Sub(now), 0)
		}
	}
	var wait time.Duration
	for _, name := range []string{
		"Anthropic-Ratelimit-Requests-Reset", "Anthropic-Ratelimit-Tokens-Reset",
		"Anthropic-Ratelimit-Input-Tokens-Reset", "Anthropic-Ratelimit-Output-Tokens-Reset",
	} {
		if at, err := time.Parse(time.RFC3339, h.Get(name)); err == nil && at.After(now) {
			// The latest of them: all the limits must be over.
			wait = max(wait, at.Sub(now))
		}
	}
	for _, name := range []string{"X-Ratelimit-Reset-Requests", "X-Ratelimit-Reset-Tokens"} {
		if d, err := time.ParseDuration(h.Get(name)); err == nil && d > 0 {
			wait = max(wait, d)
		}
	}
	return wait
}
