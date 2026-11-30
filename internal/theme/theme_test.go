package theme

import (
	"reflect"
	"testing"

	"github.com/aptecstudio/apcode/internal/screen"
)

func TestGet(t *testing.T) {
	if got := Get("missing", screen.Colors16).Name; got != Blue {
		t.Errorf("unknown theme gives %q, want %q", got, Blue)
	}
	for _, name := range []string{Blue, Black} {
		for _, level := range []screen.Level{screen.Colors16, screen.TrueColor} {
			th := Get(name, level)
			if th.CurrentLine.Bg == th.Screen.Bg {
				t.Errorf("%s, %v: the current line is invisible", name, level)
			}

			// Every role must be set.
			v := reflect.ValueOf(*th)
			for i := range v.NumField() {
				if v.Field(i).IsZero() {
					t.Errorf("%s: role %s is not set", name, v.Type().Field(i).Name)
				}
			}
		}
	}
}

func TestNext(t *testing.T) {
	if Next(Blue) != Black || Next(Black) != Blue {
		t.Error("Next must alternate between the two themes")
	}
}
