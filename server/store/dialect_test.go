package store

import "testing"

func TestRebindPostgres(t *testing.T) {
	for _, c := range []struct{ in, want string }{
		{`SELECT 1`, `SELECT 1`},
		{`SELECT a FROM t WHERE b = ? AND c = ?`, `SELECT a FROM t WHERE b = $1 AND c = $2`},
		{`SELECT '?' , "a?b", ? -- what?` + "\n" + `, ?`, `SELECT '?' , "a?b", $1 -- what?` + "\n" + `, $2`},
		{`SELECT 'it''s ?', ?`, `SELECT 'it''s ?', $1`},
		{`x LIKE ? ESCAPE '\' AND y = ?`, `x LIKE $1 ESCAPE '\' AND y = $2`},
		{`a - b = ?`, `a - b = $1`},
	} {
		if got := rebindPostgres(c.in); got != c.want {
			t.Errorf("rebindPostgres(%q) = %q, want %q", c.in, got, c.want)
		}
	}
}

func TestIntBools(t *testing.T) {
	in := []any{true, "x", false, int64(3)}
	out := intBools(in)
	if out[0] != int64(1) || out[1] != "x" || out[2] != int64(0) || out[3] != int64(3) {
		t.Fatalf("intBools = %v", out)
	}
	if in[0] != true {
		t.Fatal("intBools changed its input")
	}
}
