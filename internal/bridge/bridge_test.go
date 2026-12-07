package bridge

import (
	"os"
	"runtime"
	"testing"
)

func TestCall(t *testing.T) {
	s, err := Listen(func(r Request) Response {
		if r.Op == OpSend {
			return Response{Text: r.Agent + " to " + r.To}
		}
		return Response{Error: "no"}
	})
	if err != nil {
		t.Fatal(err)
	}
	if info, err := os.Stat(s.Dir); err != nil || runtime.GOOS != "windows" && info.Mode().Perm() != 0o700 {
		t.Errorf("the folder is not private: %v, %v", info.Mode(), err)
	}
	if got, err := Call(s.Socket, Request{Agent: "a", Op: OpSend, To: "b"}); got != "a to b" || err != nil {
		t.Errorf("%q, %v", got, err)
	}
	if _, err := Call(s.Socket, Request{Op: OpAgents}); err == nil || err.Error() != "no" {
		t.Errorf("error %v", err)
	}
	if err := s.Close(); err != nil {
		t.Fatal(err)
	}
	if _, err := Call(s.Socket, Request{}); err == nil {
		t.Error("a closed server answered")
	}
}
