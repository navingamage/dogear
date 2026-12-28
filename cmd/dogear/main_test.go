package main

import (
	"strings"
	"testing"

	"github.com/navingamage/dogear/internal/chrome"
	"github.com/navingamage/dogear/internal/demo"
)

func TestCommands(t *testing.T) {
	for _, c := range []struct {
		args []string
		code int
		want string
	}{
		{nil, 2, "dogear check"},
		{[]string{"help"}, 0, "Exit status"},
		{[]string{"list"}, 0, "battery dies"},
		{[]string{"script"}, 0, "data-keep-clear"},
		{[]string{"check"}, 2, "address of one page"},
		{[]string{"check", "https://example.org/apply"}, 2, "--submit-to example.org"},
		{[]string{"check", "localhost", "--cookie", "nonsense"}, 2, "name=value"},
	} {
		var out, errw strings.Builder
		if code := run(c.args, &out, &errw); code != c.code || !strings.Contains(out.String()+errw.String(), c.want) {
			t.Errorf("%v exited %d and printed %s%s", c.args, code, out.String(), errw.String())
		}
	}
}

func TestCheckExitStatus(t *testing.T) {
	if _, err := chrome.Find(); err != nil {
		t.Skip(err)
	}
	s, err := demo.Start()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(s.Close)
	for _, c := range []struct {
		name, url string
		code      int
		want      string
	}{
		{"forgetful", s.Forgetful, 1, "lost 8 of 8 answers"},
		{"kept", s.Kept, 0, "survived all 2 mishaps"},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			var out, errw strings.Builder
			code := run([]string{"check", c.url, "--cookie", demo.Cookie, "--only", "refresh,crash"}, &out, &errw)
			if code != c.code || !strings.Contains(out.String(), c.want) {
				t.Errorf("exited %d and printed\n%s%s", code, out.String(), errw.String())
			}
		})
	}
}
