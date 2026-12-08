// Package qr encodes text as a QR code (ISO/IEC 18004, model 2) and
// draws it as SVG. It covers what the panels need, an otpauth URI of a
// second factor: byte mode, error correction level M (or L when M does
// not fit), versions 1 to 10, so at most 271 bytes.
package qr

import (
	"errors"
	"fmt"
	"strings"
)

// ErrTooLong is returned for a text beyond version 10 at level L.
var ErrTooLong = errors.New("qr: text too long")

// Code is an encoded QR code: Size×Size modules, true for dark.
type Code struct {
	Size    int
	Version int
	Level   byte // 'M' or 'L'
	Mask    int
	modules [][]bool
}

// Dark reports whether the module in row y, column x is dark.
func (c *Code) Dark(x, y int) bool { return c.modules[y][x] }

// blocks of a version and level: count of short blocks, data codewords of
// a short block (a long block has one more), count of long blocks, EC
// codewords per block.
type blocks struct{ short, data, long, ec int }

// Versions 1 to 10.
var tableM = [11]blocks{{}, {1, 16, 0, 10}, {1, 28, 0, 16}, {1, 44, 0, 26}, {2, 32, 0, 18}, {2, 43, 0, 24}, {4, 27, 0, 16}, {4, 31, 0, 18}, {2, 38, 2, 22}, {3, 36, 2, 22}, {4, 43, 1, 26}}
var tableL = [11]blocks{{}, {1, 19, 0, 7}, {1, 34, 0, 10}, {1, 55, 0, 15}, {1, 80, 0, 20}, {1, 108, 0, 26}, {2, 68, 0, 18}, {2, 78, 0, 20}, {2, 97, 0, 24}, {2, 116, 0, 30}, {2, 68, 2, 18}}

var alignment = [11][]int{{}, {}, {6, 18}, {6, 22}, {6, 26}, {6, 30}, {6, 34}, {6, 22, 38}, {6, 24, 42}, {6, 26, 46}, {6, 28, 50}}

func (b blocks) dataCodewords() int { return b.short*b.data + b.long*(b.data+1) }

// Encode encodes text in byte mode at the smallest version, with level M
// if it fits in version 10 and else level L.
func Encode(text string) (*Code, error) {
	for _, lv := range []struct {
		level byte
		bits  int
		table *[11]blocks
	}{{'M', 0, &tableM}, {'L', 1, &tableL}} {
		for v := 1; v <= 10; v++ {
			countBits := 8
			if v >= 10 {
				countBits = 16
			}
			b := lv.table[v]
			if 4+countBits+8*len(text) > 8*b.dataCodewords() {
				continue
			}
			return build(text, v, lv.level, lv.bits, b, countBits), nil
		}
	}
	return nil, ErrTooLong
}

func build(text string, version int, level byte, levelBits int, b blocks, countBits int) *Code {
	// The data bits: mode, count, bytes, terminator, padding.
	var bits []bool
	put := func(v, n int) {
		for i := n - 1; i >= 0; i-- {
			bits = append(bits, v>>i&1 == 1)
		}
	}
	put(4, 4)
	put(len(text), countBits)
	for i := 0; i < len(text); i++ {
		put(int(text[i]), 8)
	}
	capacity := 8 * b.dataCodewords()
	put(0, min(4, capacity-len(bits)))
	put(0, (8-len(bits)%8)%8)
	for pad := 0xEC; len(bits) < capacity; pad ^= 0xEC ^ 0x11 {
		put(pad, 8)
	}
	data := make([]byte, len(bits)/8)
	for i, bit := range bits {
		if bit {
			data[i/8] |= 0x80 >> (i % 8)
		}
	}

	// Split into blocks, add error correction, interleave.
	gen := generator(b.ec)
	var dataBlocks, ecBlocks [][]byte
	for i, off := 0, 0; i < b.short+b.long; i++ {
		n := b.data
		if i >= b.short {
			n++
		}
		dataBlocks = append(dataBlocks, data[off:off+n])
		ecBlocks = append(ecBlocks, remainder(data[off:off+n], gen))
		off += n
	}
	var all []byte
	for i := 0; i <= b.data; i++ {
		for _, d := range dataBlocks {
			if i < len(d) {
				all = append(all, d[i])
			}
		}
	}
	for i := 0; i < b.ec; i++ {
		for _, e := range ecBlocks {
			all = append(all, e[i])
		}
	}

	c := &Code{Size: 17 + 4*version, Version: version, Level: level}
	m := newMatrix(c.Size)
	m.functionPatterns(version)
	m.placeCodewords(all)
	best, bestScore := 0, -1
	for mask := 0; mask < 8; mask++ {
		t := m.clone()
		t.applyMask(mask)
		t.format(levelBits, mask)
		if s := t.penalty(); bestScore < 0 || s < bestScore {
			best, bestScore = mask, s
		}
	}
	if forceMask >= 0 {
		best = forceMask
	}
	m.applyMask(best)
	m.format(levelBits, best)
	c.Mask, c.modules = best, m.dark
	return c
}

// forceMask, if not -1, is the mask every code gets (tests).
var forceMask = -1

type matrix struct {
	n    int
	dark [][]bool
	fn   [][]bool // function modules, not data
}

func newMatrix(n int) *matrix {
	m := &matrix{n: n, dark: make([][]bool, n), fn: make([][]bool, n)}
	for i := range n {
		m.dark[i], m.fn[i] = make([]bool, n), make([]bool, n)
	}
	return m
}

func (m *matrix) clone() *matrix {
	t := newMatrix(m.n)
	for i := range m.n {
		copy(t.dark[i], m.dark[i])
		copy(t.fn[i], m.fn[i])
	}
	return t
}

func (m *matrix) set(x, y int, dark bool) { m.dark[y][x], m.fn[y][x] = dark, true }

func (m *matrix) functionPatterns(version int) {
	n := m.n
	for i := range n {
		m.set(6, i, i%2 == 0)
		m.set(i, 6, i%2 == 0)
	}
	finder := func(cx, cy int) {
		for dy := -4; dy <= 4; dy++ {
			for dx := -4; dx <= 4; dx++ {
				x, y := cx+dx, cy+dy
				if x < 0 || y < 0 || x >= n || y >= n {
					continue
				}
				d := max(abs(dx), abs(dy))
				m.set(x, y, d != 2 && d != 4)
			}
		}
	}
	finder(3, 3)
	finder(n-4, 3)
	finder(3, n-4)
	pos := alignment[version]
	for i, cy := range pos {
		for j, cx := range pos {
			if (i == 0 && j == 0) || (i == 0 && j == len(pos)-1) || (i == len(pos)-1 && j == 0) {
				continue
			}
			for dy := -2; dy <= 2; dy++ {
				for dx := -2; dx <= 2; dx++ {
					m.set(cx+dx, cy+dy, max(abs(dx), abs(dy)) != 1)
				}
			}
		}
	}
	m.format(0, 0) // reserve; written again with the mask
	if version >= 7 {
		rem := version
		for range 12 {
			rem = rem<<1 ^ (rem>>11)*0x1F25
		}
		bits := version<<12 | rem
		for i := range 18 {
			bit := bits>>i&1 == 1
			a, b := n-11+i%3, i/3
			m.set(a, b, bit)
			m.set(b, a, bit)
		}
	}
}

// format writes the format information of a level and mask (and the
// dark module).
func (m *matrix) format(levelBits, mask int) {
	data := levelBits<<3 | mask
	rem := data
	for range 10 {
		rem = rem<<1 ^ (rem>>9)*0x537
	}
	bits := (data<<10 | rem) ^ 0x5412
	bit := func(i int) bool { return bits>>i&1 == 1 }
	n := m.n
	for i := 0; i <= 5; i++ {
		m.set(8, i, bit(i))
	}
	m.set(8, 7, bit(6))
	m.set(8, 8, bit(7))
	m.set(7, 8, bit(8))
	for i := 9; i < 15; i++ {
		m.set(14-i, 8, bit(i))
	}
	for i := range 8 {
		m.set(n-1-i, 8, bit(i))
	}
	for i := 8; i < 15; i++ {
		m.set(8, n-15+i, bit(i))
	}
	m.set(8, n-8, true)
}

func (m *matrix) placeCodewords(data []byte) {
	n, i := m.n, 0
	for right := n - 1; right >= 1; right -= 2 {
		if right == 6 {
			right = 5
		}
		for vert := range n {
			for j := range 2 {
				x := right - j
				y := vert
				if (right+1)&2 == 0 {
					y = n - 1 - vert
				}
				if !m.fn[y][x] && i < len(data)*8 {
					m.dark[y][x] = data[i>>3]>>(7-i&7)&1 == 1
					i++
				}
			}
		}
	}
}

func (m *matrix) applyMask(mask int) {
	for y := range m.n {
		for x := range m.n {
			if m.fn[y][x] {
				continue
			}
			var inv bool
			switch mask {
			case 0:
				inv = (x+y)%2 == 0
			case 1:
				inv = y%2 == 0
			case 2:
				inv = x%3 == 0
			case 3:
				inv = (x+y)%3 == 0
			case 4:
				inv = (x/3+y/2)%2 == 0
			case 5:
				inv = x*y%2+x*y%3 == 0
			case 6:
				inv = (x*y%2+x*y%3)%2 == 0
			case 7:
				inv = ((x+y)%2+x*y%3)%2 == 0
			}
			if inv {
				m.dark[y][x] = !m.dark[y][x]
			}
		}
	}
}

// penalty scores the matrix by the four rules of the standard (lower is
// better).
func (m *matrix) penalty() int {
	n, score, dark := m.n, 0, 0
	at := func(x, y int, col bool) bool {
		if col {
			return m.dark[x][y]
		}
		return m.dark[y][x]
	}
	finderLike := []bool{true, false, true, true, true, false, true}
	for _, col := range []bool{false, true} {
		for y := range n {
			run := 1
			for x := 1; x <= n; x++ {
				if x < n && at(x, y, col) == at(x-1, y, col) {
					run++
					continue
				}
				if run >= 5 {
					score += 3 + run - 5
				}
				run = 1
			}
			// 1:1:3:1:1 with four light modules on one side.
			for x := 0; x+7 <= n; x++ {
				match := true
				for k, d := range finderLike {
					if at(x+k, y, col) != d {
						match = false
						break
					}
				}
				if !match {
					continue
				}
				if light(at, x-4, x, y, col, n) || light(at, x+7, x+11, y, col, n) {
					score += 40
				}
			}
		}
	}
	for y := range n {
		for x := range n {
			if m.dark[y][x] {
				dark++
			}
			if x+1 < n && y+1 < n {
				d := m.dark[y][x]
				if m.dark[y][x+1] == d && m.dark[y+1][x] == d && m.dark[y+1][x+1] == d {
					score += 3
				}
			}
		}
	}
	total := n * n
	k := (abs(dark*20-total*10)+total-1)/total - 1
	return score + max(k, 0)*10
}

// light reports whether the modules from a to b (exclusive) are light,
// those outside the symbol counting as light.
func light(at func(x, y int, col bool) bool, a, b, y int, col bool, n int) bool {
	for x := a; x < b; x++ {
		if x >= 0 && x < n && at(x, y, col) {
			return false
		}
	}
	return true
}

// Reed-Solomon over GF(256) with the polynomial 0x11D.
func mul(a, b byte) byte {
	var z byte
	for i := 7; i >= 0; i-- {
		z = z<<1 ^ (z>>7)*0x1D
		if b>>i&1 == 1 {
			z ^= a
		}
	}
	return z
}

func generator(degree int) []byte {
	g := make([]byte, degree)
	g[degree-1] = 1
	root := byte(1)
	for range degree {
		for j := range degree {
			g[j] = mul(g[j], root)
			if j+1 < degree {
				g[j] ^= g[j+1]
			}
		}
		root = mul(root, 2)
	}
	return g
}

func remainder(data, gen []byte) []byte {
	r := make([]byte, len(gen))
	for _, d := range data {
		f := d ^ r[0]
		copy(r, r[1:])
		r[len(r)-1] = 0
		for i := range r {
			r[i] ^= mul(gen[i], f)
		}
	}
	return r
}

func abs(x int) int {
	if x < 0 {
		return -x
	}
	return x
}

// SVG draws the code with a quiet zone of four modules, scaled by the
// viewer (a viewBox in modules), black on white whatever the page's
// colours, as scanners want. title labels it for screen readers.
func (c *Code) SVG(title string) string {
	n := c.Size + 8
	var b strings.Builder
	fmt.Fprintf(&b, `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 %d %d" role="img" shape-rendering="crispEdges">`, n, n)
	b.WriteString("<title>" + escape(title) + "</title>")
	fmt.Fprintf(&b, `<rect width="%d" height="%d" fill="#fff"/><path fill="#000" d="`, n, n)
	for y := range c.Size {
		for x := range c.Size {
			if c.modules[y][x] {
				fmt.Fprintf(&b, "M%d %dh1v1h-1z", x+4, y+4)
			}
		}
	}
	b.WriteString(`"/></svg>`)
	return b.String()
}

func escape(s string) string {
	return strings.NewReplacer("&", "&amp;", "<", "&lt;", ">", "&gt;", `"`, "&quot;").Replace(s)
}
