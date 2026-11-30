package input

import (
	"reflect"
	"strings"
	"testing"
)

func key(code Code, mod Mod) Event { return Key{Code: code, Mod: mod} }

func char(r rune, mod Mod) Event { return Key{Code: KeyRune, Rune: r, Mod: mod} }

func TestDecode(t *testing.T) {
	tests := []struct {
		in   string
		want []Event
	}{
		{"a", []Event{char('a', 0)}},
		{"hè漢", []Event{char('h', 0), char('è', 0), char('漢', 0)}},
		{"\r\t\x7f\x08", []Event{key(KeyEnter, 0), key(KeyTab, 0), key(KeyBackspace, 0), key(KeyBackspace, Ctrl)}},
		{"\x00\x01\x14\n\x1c\x1f", []Event{char(' ', Ctrl), char('a', Ctrl), char('t', Ctrl), char('j', Ctrl), char('\\', Ctrl), char('_', Ctrl)}},
		{"\x1b", []Event{key(KeyEscape, 0)}},
		{"\x1b\x1b", []Event{key(KeyEscape, Alt)}},
		{"\x1ba", []Event{char('a', Alt)}},
		{"\x1b\r", []Event{key(KeyEnter, Alt)}},
		{"\x1b[", []Event{char('[', Alt)}},
		{"\x1bO", []Event{char('O', Alt)}},
		{"\x1b[A\x1b[B\x1b[C\x1b[D", []Event{key(KeyUp, 0), key(KeyDown, 0), key(KeyRight, 0), key(KeyLeft, 0)}},
		{"\x1bOA\x1bOH\x1bOF", []Event{key(KeyUp, 0), key(KeyHome, 0), key(KeyEnd, 0)}},
		{"\x1b\x1b[A", []Event{key(KeyUp, Alt)}},
		{"\x1b[1;5C\x1b[1;2A\x1b[1;8D", []Event{key(KeyRight, Ctrl), key(KeyUp, Shift), key(KeyLeft, Ctrl|Alt|Shift)}},
		{"\x1b[H\x1b[F\x1b[1~\x1b[4~", []Event{key(KeyHome, 0), key(KeyEnd, 0), key(KeyHome, 0), key(KeyEnd, 0)}},
		{"\x1b[2~\x1b[3;5~\x1b[5~\x1b[6~", []Event{key(KeyInsert, 0), key(KeyDelete, Ctrl), key(KeyPageUp, 0), key(KeyPageDown, 0)}},
		{"\x1bOP\x1b[15~\x1b[24~\x1b[1;2P", []Event{key(KeyF1, 0), key(KeyF5, 0), key(KeyF12, 0), key(KeyF1, Shift)}},
		{"\x1b[[A\x1b[[E", []Event{key(KeyF1, 0), key(KeyF5, 0)}},
		{"\x1b[Z", []Event{key(KeyTab, Shift)}},
		{"\x1b[13;5u\x1b[97;5u\x1b[27;6;13~", []Event{key(KeyEnter, Ctrl), char('a', Ctrl), key(KeyEnter, Ctrl|Shift)}},
		{"\x1b[I\x1b[O", []Event{Focus{Gained: true}, Focus{}}},
		{"\x1b[?1;2c", []Event{Unknown{Sequence: "\x1b[?1;2c"}}},
		{"\x1b[12;40R", []Event{Unknown{Sequence: "\x1b[12;40R"}}},
		{"\xffa", []Event{char('a', 0)}},
	}
	for _, tt := range tests {
		var d Decoder
		got := append(d.Feed([]byte(tt.in)), d.Flush()...)
		if !reflect.DeepEqual(got, tt.want) {
			t.Errorf("decode %q = %#v, want %#v", tt.in, got, tt.want)
		}
		if d.Pending() {
			t.Errorf("decode %q left pending input", tt.in)
		}
	}
}

func TestDecodeMouse(t *testing.T) {
	tests := []struct {
		in   string
		want Mouse
	}{
		{"\x1b[<0;1;1M", Mouse{Button: ButtonLeft, Action: Press}},
		{"\x1b[<0;10;5m", Mouse{X: 9, Y: 4, Button: ButtonLeft, Action: Release}},
		{"\x1b[<2;300;2M", Mouse{X: 299, Y: 1, Button: ButtonRight, Action: Press}},
		{"\x1b[<32;3;4M", Mouse{X: 2, Y: 3, Button: ButtonLeft, Action: Drag}},
		{"\x1b[<35;3;4M", Mouse{X: 2, Y: 3, Action: Move}},
		{"\x1b[<64;1;1M", Mouse{Button: WheelUp}},
		{"\x1b[<65;1;1M", Mouse{Button: WheelDown}},
		{"\x1b[<20;1;1M", Mouse{Button: ButtonLeft, Mod: Ctrl | Shift}},
		{"\x1b[M !!", Mouse{Button: ButtonLeft}},
		{"\x1b[M#\"#", Mouse{X: 1, Y: 2, Action: Release}},
	}
	for _, tt := range tests {
		var d Decoder
		got := d.Feed([]byte(tt.in))
		if !reflect.DeepEqual(got, []Event{tt.want}) {
			t.Errorf("decode %q = %#v, want %#v", tt.in, got, tt.want)
		}
	}
}

// TestDecodeSplit checks that input can arrive one byte at a time.
func TestDecodeSplit(t *testing.T) {
	in := "è\x1b[1;5C\x1b[<0;12;3M\x1b[200~a\r\nb\x1b[201~\x1bOP漢"
	var whole, split Decoder

	want := whole.Feed([]byte(in))
	var got []Event
	for i := range len(in) {
		got = append(got, split.Feed([]byte{in[i]})...)
	}

	if len(want) != 6 {
		t.Fatalf("decoded %d events, want 6: %#v", len(want), want)
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("split input = %#v, want %#v", got, want)
	}
}

func TestDecodePaste(t *testing.T) {
	var d Decoder

	if got := d.Feed([]byte("\x1b[200~one\rtwo\x1b[A\x1b[20")); got != nil {
		t.Fatalf("events before the end of the paste: %#v", got)
	}
	if !d.Pending() || !d.Pasting() {
		t.Fatal("decoder should be waiting for the end of the paste")
	}

	got := d.Feed([]byte("1~x"))
	want := []Event{Paste{Text: "one\ntwo\x1b[A"}, char('x', 0)}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("paste = %#v, want %#v", got, want)
	}
}

func TestDecodeUnfinishedPaste(t *testing.T) {
	var d Decoder

	d.Feed([]byte("\x1b[200~text"))
	got := d.Flush()
	if want := []Event{Paste{Text: "text"}}; !reflect.DeepEqual(got, want) {
		t.Errorf("Flush() = %#v, want %#v", got, want)
	}
	if d.Pending() {
		t.Error("decoder still pending after Flush")
	}
}

func TestDecodeHugePaste(t *testing.T) {
	var d Decoder
	text := strings.Repeat("è", maxPaste)

	events := d.Feed([]byte(pasteStart + text))
	events = append(events, d.Feed([]byte(pasteEnd))...)

	var b strings.Builder
	for _, ev := range events {
		b.WriteString(ev.(Paste).Text)
	}
	if len(events) < 2 || b.String() != text {
		t.Errorf("got %d pieces with %d bytes, want %d bytes", len(events), b.Len(), len(text))
	}
}

func TestDecodeLongSequence(t *testing.T) {
	var d Decoder

	d.Feed([]byte("\x1b[" + strings.Repeat("1", 2*maxSequence)))
	d.Flush()
	if d.Pending() {
		t.Error("an endless sequence must not stay pending")
	}
}

func FuzzDecoder(f *testing.F) {
	f.Add([]byte("\x1b[<0;1;1M\x1b[200~a\x1b[201~\x1b\x1b[1;5A\x1b[M !!"))
	f.Fuzz(func(t *testing.T, data []byte) {
		var d Decoder
		d.Feed(data)
		d.Flush()
		if d.Pending() {
			t.Errorf("input %q left pending after Flush", data)
		}
	})
}

func TestKeyString(t *testing.T) {
	tests := map[string]Key{
		"ctrl+t":    {Code: KeyRune, Rune: 't', Mod: Ctrl},
		"shift+tab": {Code: KeyTab, Mod: Shift},
		"space":     {Code: KeyRune, Rune: ' '},
		"f12":       {Code: KeyF12},
	}
	for want, k := range tests {
		if got := k.String(); got != want {
			t.Errorf("String() = %q, want %q", got, want)
		}
	}
}
