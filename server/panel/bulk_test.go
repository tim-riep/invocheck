package panel

import (
	"net/url"
	"testing"
)

// The job list says what a bulk change did, and ignores counts it could
// not have made.
func TestBulkMessage(t *testing.T) {
	for _, tc := range []struct{ q, flash, err string }{
		{"done=2&of=3", "2 of 3 selected checks changed.", ""},
		{"done=4&of=3", "", ""},
		{"done=1&of=999", "", ""},
		{"done=x&of=1", "", ""},
		{"bulk_error=none", "", "Tick at least one check."},
		{"bulk_error=many", "", "More than 200 checks match the filters; narrow them down."},
		{"bulk_error=note", "", "The note may have at most 1000 bytes of text."},
		{"bulk_error=confirm", "", "To delete the checks, tick the box that confirms it as well."},
		{"done=2&of=3&deleted=1", "2 of 3 selected checks deleted.", ""},
		{"", "", ""},
	} {
		q, _ := url.ParseQuery(tc.q)
		v := &view{Lang: "en"}
		bulkMessage(v, q)
		if v.Flash != tc.flash || v.Error != tc.err {
			t.Errorf("%s: flash %q error %q", tc.q, v.Flash, v.Error)
		}
	}
}
