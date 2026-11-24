package pdfattach

import (
	"bytes"
	"fmt"
	"strconv"
)

// The values of PDF objects.
type (
	name   string
	text   []byte // a string object, literal or hexadecimal
	array  []any
	dict   map[name]any
	ref    struct{ num, gen int }
	stream struct {
		dict dict
		raw  []byte // the encoded data, a slice of the file
	}
)

// keyword is a bare token: obj, endobj, stream, R, true and so on.
type keyword string

func isSpace(c byte) bool {
	return c == 0 || c == '\t' || c == '\n' || c == '\f' || c == '\r' || c == ' '
}

func isDelim(c byte) bool {
	switch c {
	case '(', ')', '<', '>', '[', ']', '{', '}', '/', '%':
		return true
	}
	return false
}

// lexer reads the tokens of a PDF from pos.
type lexer struct {
	b   []byte
	pos int
}

func (l *lexer) skip() {
	for l.pos < len(l.b) {
		c := l.b[l.pos]
		if isSpace(c) {
			l.pos++
			continue
		}
		if c == '%' {
			for l.pos < len(l.b) && l.b[l.pos] != '\n' && l.b[l.pos] != '\r' {
				l.pos++
			}
			continue
		}
		return
	}
}

// token returns the next token: a value (number, name, text), a delimiter
// ("<<", ">>", "[", "]") as keyword, or a keyword.
func (l *lexer) token() (any, error) {
	l.skip()
	if l.pos >= len(l.b) {
		return nil, errEOF
	}
	c := l.b[l.pos]
	switch {
	case c == '<' && l.pos+1 < len(l.b) && l.b[l.pos+1] == '<':
		l.pos += 2
		return keyword("<<"), nil
	case c == '>' && l.pos+1 < len(l.b) && l.b[l.pos+1] == '>':
		l.pos += 2
		return keyword(">>"), nil
	case c == '[' || c == ']' || c == '{' || c == '}':
		l.pos++
		return keyword(string(c)), nil
	case c == '/':
		return l.name(), nil
	case c == '(':
		return l.literal()
	case c == '<':
		return l.hex()
	case c == ')' || c == '>':
		l.pos++
		return nil, fmt.Errorf("unexpected %q at %d", c, l.pos-1)
	}
	start := l.pos
	for l.pos < len(l.b) && !isSpace(l.b[l.pos]) && !isDelim(l.b[l.pos]) {
		l.pos++
	}
	w := l.b[start:l.pos]
	if c == '+' || c == '-' || c == '.' || (c >= '0' && c <= '9') {
		if i, err := strconv.ParseInt(string(w), 10, 64); err == nil {
			return i, nil
		}
		if f, err := strconv.ParseFloat(string(w), 64); err == nil {
			return f, nil
		}
	}
	return keyword(w), nil
}

func unhex(c byte) int {
	switch {
	case c >= '0' && c <= '9':
		return int(c - '0')
	case c >= 'a' && c <= 'f':
		return int(c-'a') + 10
	case c >= 'A' && c <= 'F':
		return int(c-'A') + 10
	}
	return -1
}

func (l *lexer) name() name {
	l.pos++ // '/'
	var b []byte
	for l.pos < len(l.b) && !isSpace(l.b[l.pos]) && !isDelim(l.b[l.pos]) {
		c := l.b[l.pos]
		if c == '#' && l.pos+2 < len(l.b) && unhex(l.b[l.pos+1]) >= 0 && unhex(l.b[l.pos+2]) >= 0 {
			c = byte(unhex(l.b[l.pos+1])<<4 | unhex(l.b[l.pos+2]))
			l.pos += 2
		}
		b = append(b, c)
		l.pos++
	}
	return name(b)
}

func (l *lexer) literal() (text, error) {
	l.pos++ // '('
	var b []byte
	depth := 1
	for l.pos < len(l.b) {
		c := l.b[l.pos]
		l.pos++
		switch c {
		case '(':
			depth++
		case ')':
			depth--
			if depth == 0 {
				return b, nil
			}
		case '\\':
			if l.pos >= len(l.b) {
				return nil, errEOF
			}
			e := l.b[l.pos]
			l.pos++
			switch e {
			case 'n':
				c = '\n'
			case 'r':
				c = '\r'
			case 't':
				c = '\t'
			case 'b':
				c = '\b'
			case 'f':
				c = '\f'
			case '\r':
				if l.pos < len(l.b) && l.b[l.pos] == '\n' {
					l.pos++
				}
				continue
			case '\n':
				continue
			default:
				if e >= '0' && e <= '7' {
					v := int(e - '0')
					for k := 0; k < 2 && l.pos < len(l.b) && l.b[l.pos] >= '0' && l.b[l.pos] <= '7'; k++ {
						v = v*8 + int(l.b[l.pos]-'0')
						l.pos++
					}
					c = byte(v)
				} else {
					c = e
				}
			}
		}
		b = append(b, c)
	}
	return nil, errEOF
}

func (l *lexer) hex() (text, error) {
	l.pos++ // '<'
	var b []byte
	hi := -1
	for l.pos < len(l.b) {
		c := l.b[l.pos]
		l.pos++
		if c == '>' {
			if hi >= 0 {
				b = append(b, byte(hi<<4))
			}
			return b, nil
		}
		if isSpace(c) {
			continue
		}
		v := unhex(c)
		if v < 0 {
			return nil, fmt.Errorf("bad hexadecimal string at %d", l.pos-1)
		}
		if hi < 0 {
			hi = v
		} else {
			b = append(b, byte(hi<<4|v))
			hi = -1
		}
	}
	return nil, errEOF
}

// parser reads objects; it resolves the /Length of a stream through r, if
// set.
type parser struct {
	lexer
	maxDepth int
	length   func(v any) (int64, bool) // the value of a /Length
	// endstream returns the offset of the first "endstream" at or after
	// start, -1 if none; nil searches the data.
	endstream func(start int) (int, error)
}

// value reads one object, with references n g R.
func (p *parser) value(depth int) (any, error) {
	if depth > p.maxDepth {
		return nil, &LimitError{What: fmt.Sprintf("objects nested deeper than %d", p.maxDepth)}
	}
	tok, err := p.token()
	if err != nil {
		return nil, err
	}
	switch t := tok.(type) {
	case int64:
		// n g R?
		save := p.pos
		if g, err := p.token(); err == nil {
			if gi, ok := g.(int64); ok {
				if r, err := p.token(); err == nil && r == keyword("R") {
					if t < 0 || t > 1<<31 || gi < 0 || gi > 1<<16 {
						return nil, fmt.Errorf("bad reference %d %d R", t, gi)
					}
					return ref{int(t), int(gi)}, nil
				}
			}
		}
		p.pos = save
		return t, nil
	case keyword:
		switch t {
		case "<<":
			d := dict{}
			for {
				k, err := p.token()
				if err != nil {
					return nil, err
				}
				if k == keyword(">>") {
					return d, nil
				}
				n, ok := k.(name)
				if !ok {
					return nil, fmt.Errorf("dictionary key is no name at %d", p.pos)
				}
				v, err := p.value(depth + 1)
				if err != nil {
					return nil, err
				}
				d[n] = v
			}
		case "[":
			var a array
			for {
				p.skip()
				if p.pos < len(p.b) && p.b[p.pos] == ']' {
					p.pos++
					return a, nil
				}
				v, err := p.value(depth + 1)
				if err != nil {
					return nil, err
				}
				a = append(a, v)
			}
		case "true":
			return true, nil
		case "false":
			return false, nil
		case "null":
			return nil, nil
		}
		return nil, fmt.Errorf("unexpected %q at %d", string(t), p.pos)
	}
	return tok, nil
}

// object reads "n g obj value endobj" at pos, with the data of a stream.
func (p *parser) object(num int) (any, error) {
	n, err := p.token()
	if err != nil {
		return nil, err
	}
	g, err := p.token()
	if err != nil {
		return nil, err
	}
	o, err := p.token()
	if err != nil {
		return nil, err
	}
	ni, ok1 := n.(int64)
	_, ok2 := g.(int64)
	if !ok1 || !ok2 || o != keyword("obj") {
		return nil, fmt.Errorf("no object at offset %d", p.pos)
	}
	if num >= 0 && int(ni) != num {
		return nil, fmt.Errorf("object %d expected, found %d", num, ni)
	}
	v, err := p.value(0)
	if err != nil {
		return nil, err
	}
	d, ok := v.(dict)
	if !ok {
		return v, nil
	}
	save := p.pos
	if t, err := p.token(); err != nil || t != keyword("stream") {
		p.pos = save
		return v, nil
	}
	// The data starts after the end of the line of "stream".
	if p.pos < len(p.b) && p.b[p.pos] == '\r' {
		p.pos++
	}
	if p.pos < len(p.b) && p.b[p.pos] == '\n' {
		p.pos++
	}
	start := p.pos
	end := -1
	if p.length != nil {
		if n, ok := p.length(d[name("Length")]); ok && n >= 0 && int64(start)+n <= int64(len(p.b)) {
			e := start + int(n)
			rest := p.b[e:min(len(p.b), e+32)]
			if bytes.Contains(rest, []byte("endstream")) {
				end = e
			}
		}
	}
	if end < 0 {
		// No usable /Length: the data ends before "endstream".
		i := -1
		if p.endstream != nil {
			var err error
			if i, err = p.endstream(start); err != nil {
				return nil, err
			}
		} else if k := bytes.Index(p.b[start:], []byte("endstream")); k >= 0 {
			i = start + k
		}
		if i < 0 {
			return nil, fmt.Errorf("stream without endstream at %d", start)
		}
		end = i
		for end > start && (p.b[end-1] == '\n' || p.b[end-1] == '\r') {
			end--
		}
	}
	p.pos = end
	return &stream{dict: d, raw: p.b[start:end]}, nil
}
