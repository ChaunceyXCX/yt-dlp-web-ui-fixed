package rpc

import (
	"encoding/json"
	"net/rpc"
	"strings"
	"testing"
)

// the real Service is registered by server.go at startup; the test registers a
// stub with the same name on the default server the jsonrpc codec serves from
type stubService struct{}

func (s *stubService) Running(args struct{}, out *[]string) error {
	*out = []string{"a", "b"}
	return nil
}

func init() {
	rpc.RegisterName("Service", &stubService{})
}

// Call() used to wait for the codec's Close(), which fires before the response
// is written (net/rpc dispatches calls in goroutines) — responses were randomly
// lost. Every response must come back complete.
func TestCallReturnsCompleteResponse(t *testing.T) {
	for i := 0; i < 200; i++ {
		req := newRequest(strings.NewReader(
			`{"method":"Service.Running","params":[],"id":"` + strings.Repeat("x", 300) + `"}`))

		res := req.Call()

		var parsed struct {
			Id     string   `json:"id"`
			Result []string `json:"result"`
			Error  any      `json:"error"`
		}
		if err := json.Unmarshal(res.(*syncBuffer).Bytes(), &parsed); err != nil {
			t.Fatalf("iteration %d: incomplete or garbled response: %v (%q)", i, err, res.(*syncBuffer).String())
		}
		if parsed.Error != nil {
			t.Fatalf("iteration %d: unexpected error: %v", i, parsed.Error)
		}
		if len(parsed.Result) != 2 {
			t.Fatalf("iteration %d: truncated result: %q", i, res.(*syncBuffer).String())
		}
	}
}

// a garbage request still terminates instead of hanging
func TestCallTerminatesOnGarbage(t *testing.T) {
	req := newRequest(strings.NewReader("not json at all"))
	res := req.Call()
	// no valid response is produced; Call must still return promptly
	_ = res.(*syncBuffer).Len()
}
