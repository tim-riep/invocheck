package mail

import (
	"bufio"
	"fmt"
	"net"
	"strings"
	"testing"

	"github.com/emersion/go-imap/v2"
	"github.com/emersion/go-imap/v2/imapclient"
)

// lyingIMAP is a server that answers each UID FETCH with a body of size
// bytes, whatever the mail's size said (review BV3).
func lyingIMAP(t *testing.T, size int) string {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { ln.Close() })
	go func() {
		for {
			c, err := ln.Accept()
			if err != nil {
				return
			}
			go func() {
				defer c.Close()
				w := bufio.NewWriter(c)
				fmt.Fprint(w, "* OK [CAPABILITY IMAP4rev1] ready\r\n")
				w.Flush()
				r := bufio.NewReader(c)
				for {
					line, err := r.ReadString('\n')
					if err != nil {
						return
					}
					tag, rest, _ := strings.Cut(strings.TrimSpace(line), " ")
					if strings.HasPrefix(strings.ToUpper(rest), "UID FETCH") {
						fmt.Fprintf(w, "* 1 FETCH (UID 1 BODY[] {%d}\r\n", size)
						body := strings.Repeat("x", 1024)
						for n := size; n > 0; n -= len(body) {
							if _, err := w.WriteString(body[:min(n, len(body))]); err != nil {
								return
							}
						}
						fmt.Fprint(w, ")\r\n")
					}
					fmt.Fprintf(w, "%s OK done\r\n", tag)
					if w.Flush() != nil {
						return
					}
				}
			}()
		}
	}()
	return ln.Addr().String()
}

func TestFetchBodyBounded(t *testing.T) {
	for _, c := range []struct {
		size int
		ok   bool
	}{{100, true}, {1000, true}, {1001, false}, {50 << 20, false}} {
		cl, err := imapclient.DialInsecure(lyingIMAP(t, c.size), nil)
		if err != nil {
			t.Fatal(err)
		}
		section := &imap.FetchItemBodySection{Peek: true}
		raw, err := fetchBody(cl, imap.UIDSetNum(1), section, 1000)
		if c.ok && (err != nil || len(raw) != c.size) {
			t.Errorf("%d bytes: %d %v", c.size, len(raw), err)
		}
		if !c.ok && (err == nil || raw != nil) {
			t.Errorf("%d bytes taken: %d", c.size, len(raw))
		}
		cl.Close()
	}
}
