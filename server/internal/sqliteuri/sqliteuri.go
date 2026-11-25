// Package sqliteuri builds the data source names of the server's SQLite
// databases.
package sqliteuri

import (
	"net/url"
	"strings"
)

// escape keeps the characters of a path that a SQLite URI reads as its
// own: "?" starts the query, "#" the fragment, "%" an escape.
var escape = strings.NewReplacer("%", "%25", "?", "%3f", "#", "%23")

// DSN is the "file:" URI of the database file at path with the query q.
// The path is escaped: written as it is, a data directory or a backup
// named with "?", "#" or "%" opened another file (a?b.db opened "a").
func DSN(path string, q url.Values) string {
	return "file:" + escape.Replace(path) + "?" + q.Encode()
}
