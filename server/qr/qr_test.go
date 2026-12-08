package qr

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// The example of "HELLO WORLD" at 1-M: its 16 data codewords give these
// 10 error correction codewords.
func TestReedSolomon(t *testing.T) {
	data := []byte{32, 91, 11, 120, 209, 114, 220, 77, 67, 64, 236, 17, 236, 17, 236, 17}
	want := []byte{196, 35, 39, 119, 235, 215, 231, 226, 93, 23}
	if got := remainder(data, generator(10)); !bytes.Equal(got, want) {
		t.Fatalf("EC = %v, want %v", got, want)
	}
}

func text(n int) string { return strings.Repeat("otpauth://totp/x?y=Z", 20)[:n] }

// Each length gets the smallest version at M, then L, and the codewords
// read back from the symbol are the text with its error correction.
func TestVersionsRoundTrip(t *testing.T) {
	for _, c := range []struct {
		n       int
		version int
		level   byte
	}{{1, 1, 'M'}, {14, 1, 'M'}, {15, 2, 'M'}, {106, 6, 'M'}, {107, 7, 'M'}, {122, 7, 'M'}, {180, 9, 'M'}, {213, 10, 'M'}, {214, 9, 'L'}, {230, 9, 'L'}, {231, 10, 'L'}, {271, 10, 'L'}} {
		for mask := range 8 {
			forceMask = mask
			code, err := Encode(text(c.n))
			forceMask = -1
			if err != nil {
				t.Fatal(c.n, err)
			}
			if code.Version != c.version || code.Level != c.level || code.Mask != mask || code.Size != 17+4*c.version {
				t.Fatalf("%d bytes: version %d%c mask %d, want %d%c", c.n, code.Version, code.Level, code.Mask, c.version, c.level)
			}
			if got := readBack(t, code); got != text(c.n) {
				t.Fatalf("%d bytes, mask %d: read back %q", c.n, mask, got)
			}
		}
	}
	if _, err := Encode(text(272)); err != ErrTooLong {
		t.Fatalf("272 bytes: %v", err)
	}
}

// readBack undoes the mask, reads the codewords in placement order,
// checks the error correction of each block and decodes the byte mode
// segment.
func readBack(t *testing.T, c *Code) string {
	t.Helper()
	m := newMatrix(c.Size)
	m.functionPatterns(c.Version)
	for y := range c.Size {
		for x := range c.Size {
			if !m.fn[y][x] {
				m.dark[y][x] = c.Dark(x, y)
			}
		}
	}
	m.applyMask(c.Mask)
	// The format information, both copies, names level and mask.
	f := newMatrix(c.Size)
	lb := map[byte]int{'M': 0, 'L': 1}[c.Level]
	f.format(lb, c.Mask)
	for y := range c.Size {
		for x := range c.Size {
			if f.fn[y][x] && f.dark[y][x] != c.Dark(x, y) {
				t.Fatalf("format module (%d,%d) differs", x, y)
			}
		}
	}
	b := tableM[c.Version]
	if c.Level == 'L' {
		b = tableL[c.Version]
	}
	total := b.dataCodewords() + (b.short+b.long)*b.ec
	words := make([]byte, total)
	n, i := c.Size, 0
	for right := n - 1; right >= 1; right -= 2 {
		if right == 6 {
			right = 5
		}
		for vert := range n {
			for j := range 2 {
				x, y := right-j, vert
				if (right+1)&2 == 0 {
					y = n - 1 - vert
				}
				if !m.fn[y][x] && i < total*8 {
					if m.dark[y][x] {
						words[i>>3] |= 0x80 >> (i & 7)
					}
					i++
				}
			}
		}
	}
	if i != total*8 {
		t.Fatalf("version %d: %d data modules, want %d", c.Version, i, total*8)
	}
	nb := b.short + b.long
	blocksData := make([][]byte, nb)
	k := 0
	for col := 0; col <= b.data; col++ {
		for bi := range nb {
			if col < b.data || bi >= b.short {
				blocksData[bi] = append(blocksData[bi], words[k])
				k++
			}
		}
	}
	var data []byte
	for bi := range nb {
		ec := make([]byte, b.ec)
		for e := range b.ec {
			ec[e] = words[k+e*nb+bi]
		}
		if !bytes.Equal(remainder(blocksData[bi], generator(b.ec)), ec) {
			t.Fatalf("version %d%c block %d: error correction wrong", c.Version, c.Level, bi)
		}
		data = append(data, blocksData[bi]...)
	}
	if data[0]>>4 != 4 {
		t.Fatalf("mode %d", data[0]>>4)
	}
	var count, start int
	if c.Version < 10 {
		count, start = int(data[0]&15)<<4|int(data[1]>>4), 1
	} else {
		count, start = int(data[0]&15)<<12|int(data[1])<<4|int(data[2]>>4), 2
	}
	out := make([]byte, count)
	for j := range out {
		out[j] = data[start+j]<<4 | data[start+j+1]>>4
	}
	return string(out)
}

const golden = "otpauth://totp/invocheck%20acme:anna@example.com?algorithm=SHA1&digits=6&issuer=invocheck+acme&period=30&secret=JBSWY3DPEHPK3PXPJBSWY3DPEHPK3PXP"

// A fixed symbol, decoded with zbar when it was written: any change of
// the drawing shows here.
func TestGolden(t *testing.T) {
	c, err := Encode(golden)
	if err != nil {
		t.Fatal(err)
	}
	var b strings.Builder
	for y := range c.Size {
		for x := range c.Size {
			b.WriteByte(map[bool]byte{true: '1', false: '0'}[c.Dark(x, y)])
		}
	}
	sum := sha256.Sum256([]byte(b.String()))
	got := fmt.Sprintf("%d%c mask %d %s", c.Version, c.Level, c.Mask, hex.EncodeToString(sum[:8]))
	if want := "8M mask 2 7334118312c2b847"; got != want {
		t.Fatalf("symbol %s, want %s", got, want)
	}
}

func TestSVG(t *testing.T) {
	c, _ := Encode("a")
	s := c.SVG(`<x> & "y"`)
	if !strings.HasPrefix(s, `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 29 29"`) || !strings.Contains(s, "<title>&lt;x&gt; &amp; &quot;y&quot;</title>") || !strings.Contains(s, "M4 4h1v1h-1z") {
		t.Fatal(s)
	}
}

// With zbarimg installed, symbols of every version and mask are scanned.
func TestZbar(t *testing.T) {
	if _, err := exec.LookPath("zbarimg"); err != nil {
		t.Skip("zbarimg not installed")
	}
	dir := t.TempDir()
	for i, n := range []int{1, 30, 60, 100, 110, 150, 170, 200, 213, 230, 271, 0} {
		want := text(n)
		if n == 0 {
			want = golden // with the mask it chooses
		} else {
			forceMask = i % 8
		}
		c, err := Encode(want)
		forceMask = -1
		if err != nil {
			t.Fatal(err)
		}
		const sc = 6
		img := image.NewGray(image.Rect(0, 0, (c.Size+8)*sc, (c.Size+8)*sc))
		for y := range img.Bounds().Dy() {
			for x := range img.Bounds().Dx() {
				mx, my := x/sc-4, y/sc-4
				v := uint8(255)
				if mx >= 0 && my >= 0 && mx < c.Size && my < c.Size && c.Dark(mx, my) {
					v = 0
				}
				img.SetGray(x, y, color.Gray{v})
			}
		}
		p := filepath.Join(dir, fmt.Sprintf("%d.png", n))
		var buf bytes.Buffer
		if err := png.Encode(&buf, img); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, buf.Bytes(), 0o600); err != nil {
			t.Fatal(err)
		}
		out, err := exec.Command("zbarimg", "-q", "--raw", p).Output()
		if got := strings.TrimSuffix(string(out), "\n"); err != nil || got != want {
			t.Fatalf("%d bytes (%d%c mask %d): zbar %v %q", n, c.Version, c.Level, c.Mask, err, got)
		}
	}
}
