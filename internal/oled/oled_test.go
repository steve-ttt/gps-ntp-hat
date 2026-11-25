package oled

import (
	"bytes"
	"strings"
	"testing"
)

func TestSetGetPageLayout(t *testing.T) {
	var f FB
	f.Set(0, 0, true)
	f.Set(5, 9, true)
	f.Set(127, 31, true)
	f.Set(128, 0, true) // clipped
	f.Set(-1, 3, true)  // clipped
	if f[0] != 0x01 || f[Width+5] != 0x02 || f[3*Width+127] != 0x80 {
		t.Fatalf("unexpected page bytes: %02x %02x %02x", f[0], f[Width+5], f[3*Width+127])
	}
	if !f.Get(5, 9) || f.Get(5, 8) {
		t.Fatal("Get mismatch")
	}
	f.Set(5, 9, false)
	if f.Get(5, 9) {
		t.Fatal("clear failed")
	}
}

// render returns the area as ASCII art ('#' on, '.' off).
func render(f *FB, w, h int) string {
	var b strings.Builder
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			if f.Get(x, y) {
				b.WriteByte('#')
			} else {
				b.WriteByte('.')
			}
		}
		b.WriteByte('\n')
	}
	return b.String()
}

func TestGlyphs(t *testing.T) {
	cases := map[string]string{
		"1": "..#..\n.##..\n..#..\n..#..\n..#..\n..#..\n.###.\n",
		"0": ".###.\n#...#\n#..##\n#.#.#\n##..#\n#...#\n.###.\n",
		":": ".....\n.##..\n.##..\n.....\n.##..\n.##..\n.....\n",
		"P": "####.\n#...#\n#...#\n####.\n#....\n#....\n#....\n",
		"S": ".####\n#....\n#....\n.###.\n....#\n....#\n####.\n",
	}
	for s, want := range cases {
		var f FB
		f.Text(0, 0, s, 1)
		if got := render(&f, 5, 7); got != want {
			t.Errorf("glyph %q:\n%s\nwant:\n%s", s, got, want)
		}
	}
}

func TestTextScaleAndClip(t *testing.T) {
	var f FB
	f.Text(0, 0, "1", 2)
	// '1' top pixel is column 2, row 0 -> scaled block x 4..5, y 0..1
	for _, p := range [][2]int{{4, 0}, {5, 0}, {4, 1}, {5, 1}} {
		if !f.Get(p[0], p[1]) {
			t.Fatalf("pixel %v not set", p)
		}
	}
	if f.Get(3, 0) || f.Get(6, 0) {
		t.Fatal("scaled glyph too wide")
	}
	if TextWidth("12:34:56", 2) != 94 || TextWidth("", 1) != 0 {
		t.Fatal("TextWidth")
	}
	f.Clear()
	f.Text(120, 28, "WWW\x01", 1) // must not panic; non-ASCII -> '?'
}

type rec struct{ w [][]byte }

func (r *rec) Write(p []byte) (int, error) {
	r.w = append(r.w, append([]byte(nil), p...))
	return len(p), nil
}

func TestInitAndShowTransactions(t *testing.T) {
	r := &rec{}
	d := &Dev{W: r}
	if err := d.Init(false); err != nil {
		t.Fatal(err)
	}
	// init cmds, then 4 x (page addr + data), then display on
	if len(r.w) != 1+Pages*2+1 {
		t.Fatalf("got %d transactions", len(r.w))
	}
	if r.w[0][0] != 0x00 || !bytes.Equal(r.w[0][1:], InitSeq) {
		t.Fatalf("init = % x", r.w[0])
	}
	for p := 0; p < Pages; p++ {
		a, data := r.w[1+2*p], r.w[2+2*p]
		if !bytes.Equal(a, []byte{0x00, 0xB0 | byte(p), 0x00, 0x10}) {
			t.Fatalf("page %d addr % x", p, a)
		}
		if len(data) != 129 || data[0] != 0x40 {
			t.Fatalf("page %d data len %d ctrl %02x", p, len(data), data[0])
		}
	}
	if !bytes.Equal(r.w[len(r.w)-1], []byte{0x00, 0xAF}) {
		t.Fatalf("last = % x", r.w[len(r.w)-1])
	}

	r2 := &rec{}
	if err := (&Dev{W: r2}).Init(true); err != nil {
		t.Fatal(err)
	}
	if r2.w[0][1+idxSegRemap] != 0xA0 || r2.w[0][1+idxComScan] != 0xC0 {
		t.Fatal("rotate180 not applied")
	}
	if InitSeq[idxSegRemap] != 0xA1 || InitSeq[idxComScan] != 0xC8 {
		t.Fatal("InitSeq mutated or indexes wrong")
	}
}

func TestShowPageData(t *testing.T) {
	r := &rec{}
	var f FB
	f.Set(3, 17, true) // page 2, col 3, bit 1
	if err := (&Dev{W: r}).Show(&f); err != nil {
		t.Fatal(err)
	}
	if r.w[5][1+3] != 0x02 {
		t.Fatalf("page 2 col 3 = %02x", r.w[5][1+3])
	}
}
