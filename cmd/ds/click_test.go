package main

import (
	"slices"
	"strings"
	"testing"
)

// Each case is a way --click can go wrong: no link after it, a link a phone
// shouldn't open (not http or https, no host, spaces or control characters
// that would break the header), --click taken out of the message when it
// is only a word in it, or the flag left in when it comes before or after
// --title.
func TestClickArg(t *testing.T) {
	for _, tt := range []struct {
		args  []string
		click string
		rest  []string
		err   string
	}{
		{args: []string{"build", "done"}, rest: []string{"build", "done"}},
		{args: []string{"--click", "http://devbox:7421/#cave=c1", "a card"}, click: "http://devbox:7421/#cave=c1", rest: []string{"a card"}},
		{args: []string{"--title", "caves", "--click", "https://x.example/", "done"}, click: "https://x.example/", rest: []string{"--title", "caves", "done"}},
		{args: []string{"--click", "http://devbox/", "--title", "caves", "done"}, click: "http://devbox/", rest: []string{"--title", "caves", "done"}},
		{args: []string{"see", "--click", "http://devbox/"}, rest: []string{"see", "--click", "http://devbox/"}},
		{args: []string{"--click is a word"}, rest: []string{"--click is a word"}},
		{args: []string{"--title", "--click", "x"}, rest: []string{"--title", "--click", "x"}},
		{args: []string{"--click"}, err: "needs a link"},
		{args: []string{"--click", " "}, err: "needs a link"},
		{args: []string{"--click", "javascript:alert(1)", "x"}, err: "http:// or https://"},
		{args: []string{"--click", "file:///etc/passwd", "x"}, err: "http:// or https://"},
		{args: []string{"--click", "http://", "x"}, err: "http:// or https://"},
		{args: []string{"--click", "http://devbox/ a", "x"}, err: "http:// or https://"},
		{args: []string{"--click", "http://devbox/\r\nX: y", "x"}, err: "http:// or https://"},
	} {
		click, rest, err := clickArg(tt.args)
		switch {
		case tt.err != "":
			if err == nil || !strings.Contains(err.Error(), tt.err) {
				t.Errorf("clickArg(%q) error = %v, want one saying %q", tt.args, err, tt.err)
			}
		case err != nil || click != tt.click || !slices.Equal(rest, tt.rest):
			t.Errorf("clickArg(%q) = %q, %q, %v; want %q, %q", tt.args, click, rest, err, tt.click, tt.rest)
		}
	}
}
