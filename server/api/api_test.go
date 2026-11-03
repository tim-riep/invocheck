package api

import "testing"

func TestWantsHTML(t *testing.T) {
	for accept, want := range map[string]bool{
		"":                                    false,
		"*/*":                                 false,
		"application/json":                    false,
		"text/html":                           true,
		"text/html,application/xhtml+xml,*/*": true,
		"application/json, text/html":         false,
		"Text/HTML;q=0.9, application/json":   true,
	} {
		if got := wantsHTML(accept); got != want {
			t.Errorf("%q: %v", accept, got)
		}
	}
}
