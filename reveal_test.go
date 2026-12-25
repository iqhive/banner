// Copyright 2026 IQ Hive Limited
// SPDX-License-Identifier: Apache-2.0

package banner

import (
	"bytes"
	"fmt"
	"maps"
	"os"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"
)

func TestRevealSelection(t *testing.T) {
	spec := Card{Word: "banner", Tagline: "A tagline.", Supporting: "A supporting line.", Install: "go get example.com/banner", Wordmark: WordmarkOptions{Seed: 7}}
	frames, card, err := Opening(spec)
	if err != nil {
		t.Fatal(err)
	}
	spec.Reveal = RevealSweep
	named, namedCard, err := Opening(spec)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(frames, named) || !reflect.DeepEqual(card, namedCard) {
		t.Fatal("zero value differs from the sweep")
	}
	spec.Reveal = RevealStroke
	stroke, _, err := Opening(spec)
	if err != nil {
		t.Fatal(err)
	}
	if stroke[0].Cells == frames[0].Cells {
		t.Fatal("stroke does not change the reveal")
	}
	spec.Reveal = "typed"
	if _, _, err := Opening(spec); err == nil {
		t.Fatal("invalid reveal accepted")
	}
}

func TestStrokeFrames(t *testing.T) {
	for _, word := range []string{"a", "x", "iqkvs", "banner", "iqlink", "my_app", "a-b", "prefixlookup"} {
		for _, theme := range []Theme{DefaultTheme(), BlueGreenTheme(), LightTheme(), IQCapsTheme()} {
			// A seed changes only the digits, so one seed is enough. It is not
			// zero, so a stroke that dropped the seed would show.
			spec := Card{Word: word, Tagline: "Reusable terminal banners for Go.", Supporting: "A supporting line.", Install: "go get example.com/project", Wordmark: WordmarkOptions{Seed: 7}, Theme: theme}
			// The sweep's tail and card do not depend on the tagline
			// mode, so one sweep serves all three.
			sweep, sweepCard, err := Opening(spec)
			if err != nil {
				t.Fatal(err)
			}
			for _, mode := range []TaglineReveal{TaglineBefore, TaglineWithReveal, TaglineAfter} {
				spec.TaglineReveal = mode
				t.Run(fmt.Sprintf("%s/%s/%s", word, theme.Name, mode), func(t *testing.T) { checkStroke(t, spec, sweep, &sweepCard, 1) })
			}
		}
	}
}

// A letter of 21 pixels is 1 more than a pen finishes in 20 steps at 1 pixel
// a step, so every pen takes 2 pixels a step. It stands between two
// three-pixel letters, so the speed cannot come from the first or the last
// letter. Each of those ends on a pen of one pixel.
func TestStrokeSpeedFollowsLargestLetter(t *testing.T) {
	font := map[rune]Glyph{'a': {"###", "###", "###", "###", "###", "###", "###"}, 'b': {"#", "<", ">"}}
	spec := Card{Word: "bab", Tagline: "Tagline", Install: "go get example.com/bab", Points: []string{"first", "second"}, Wordmark: WordmarkOptions{Font: font}}
	sweep, sweepCard, err := Opening(spec)
	if err != nil {
		t.Fatal(err)
	}
	checkStroke(t, spec, sweep, &sweepCard, 2)
}

// The line is centred by its characters, not its bytes, and a run of blanks is
// not a word.
func TestStrokeTaglineText(t *testing.T) {
	for _, tagline := range []string{"naïve café · déjà vu", "two  blanks  between  words", " a blank at each end "} {
		spec := Card{Word: "x", Tagline: tagline, Install: "go get example.com/x"}
		sweep, sweepCard, err := Opening(spec)
		if err != nil {
			t.Fatal(err)
		}
		t.Run(tagline, func(t *testing.T) { checkStroke(t, spec, sweep, &sweepCard, 1) })
	}
}

// checkStroke builds spec with the stroke and checks that it keeps the
// pacing, tail and card of the sweep of the same card, then what its 22
// reveal frames hold. speed is the number of pixels every pen draws in a step.
func checkStroke(t *testing.T, spec Card, sweep []Frame, sweepCard *Frame, speed int) {
	t.Helper()
	spec.Reveal = RevealStroke
	frames, card, err := Opening(spec)
	if err != nil {
		t.Fatal(err)
	}
	if len(frames) != len(sweep) || card.Cells != sweepCard.Cells || card.Hold != sweepCard.Hold {
		t.Fatal("stroke changes the frame count or the settled card")
	}
	for i := range frames {
		if frames[i].Hold != sweep[i].Hold {
			t.Fatalf("frame %d holds %v, the sweep's %v", i, frames[i].Hold, sweep[i].Hold)
		}
		if i >= 22 && frames[i].Cells != sweep[i].Cells {
			t.Fatalf("frame %d differs from the sweep's", i)
		}
	}
	for i := range 22 {
		for y, row := range frames[i].Cells {
			if (y < sweepTop || y >= sweepBottom) && y != 13 && row != sweep[i].Cells[y] {
				t.Fatalf("frame %d row %d differs from the sweep's", i, y)
			}
		}
	}
	word, opts := spec.Word, spec.Wordmark
	if spec.Theme.UppercaseWordmark {
		word = strings.ToUpper(word)
	}
	opts.SansSerifI = opts.SansSerifI || spec.Theme.SansSerifI
	layout, err := LayoutWordmark(word, opts)
	if err != nil {
		t.Fatal(err)
	}
	checkStrokeMark(t, frames[:22], &card, layout, speed)
	checkStrokeTagline(t, frames[:22], &card, spec.TaglineReveal)
}

// checkStrokeMark checks rows 1 to 11 of the reveal frames: only glyph pixels
// are drawn, each whole and as ink or pen, ink stays, and every letter's pen
// keeps the same speed until its letter is done.
func checkStrokeMark(t *testing.T, frames []Frame, card *Frame, layout Wordmark, speed int) {
	t.Helper()
	type pixel struct {
		letter int
		cells  []MarkCell
	}
	var pixels []pixel
	index := map[[3]int]int{}
	inMark := map[[2]int]bool{}
	var size []int
	for _, c := range layout.Cells {
		key := [3]int{c.Letter, (c.X - layout.Left - c.Letter*layout.Gap) / 2, c.Y - markTop}
		k, ok := index[key]
		if !ok {
			k = len(pixels)
			index[key] = k
			pixels = append(pixels, pixel{letter: c.Letter})
			for len(size) <= c.Letter {
				size = append(size, 0)
			}
			size[c.Letter]++
		}
		pixels[k].cells = append(pixels[k].cells, c)
		inMark[[2]int{c.X, c.Y}] = true
	}
	for i := range frames {
		f := &frames[i]
		for y := sweepTop; y < sweepBottom; y++ {
			for x, cell := range f.Cells[y] {
				if cell != (Cell{}) && !inMark[[2]int{x, y}] {
					t.Fatalf("frame %d draws outside the wordmark at column %d of row %d", i, x, y)
				}
			}
		}
		ink, pens := make([]int, len(size)), make([]int, len(size))
		for _, p := range pixels {
			left := slices.MinFunc(p.cells, func(a, b MarkCell) int { return a.X - b.X })
			pen := Cell{Rune: Full, Style: card.Cells[left.Y][left.X].Style}
			var blank, penned, inked int
			for _, c := range p.cells {
				got, settled := f.Cells[c.Y][c.X], card.Cells[c.Y][c.X]
				switch got {
				case Cell{}:
					blank++
				case pen:
					penned++
				case settled:
					inked++
				default:
					t.Fatalf("frame %d holds %q in style %d at column %d of row %d, want blank, ink or pen", i, got.Rune, got.Style, c.X, c.Y)
				}
				if i > 0 && frames[i-1].Cells[c.Y][c.X] == settled && got != settled {
					t.Fatalf("frame %d changes the ink at column %d of row %d", i, c.X, c.Y)
				}
			}
			switch len(p.cells) {
			case blank:
			case penned:
				pens[p.letter]++
			case inked:
				ink[p.letter]++
			default:
				t.Fatalf("frame %d draws part of a pixel of letter %d", i, p.letter)
			}
		}
		// At step 0 that is no ink and one pen a letter.
		for letter, n := range size {
			if wantInk := min(i*speed, n); ink[letter] != wantInk || pens[letter] != min(speed, n-wantInk) {
				t.Fatalf("frame %d letter %d has %d ink and %d pen pixels of %d, want %d and %d", i, letter, ink[letter], pens[letter], n, wantInk, min(speed, n-wantInk))
			}
		}
	}
	for y := sweepTop; y < sweepBottom; y++ {
		if frames[len(frames)-1].Cells[y] != card.Cells[y] {
			t.Fatalf("row %d of the last reveal frame is not the settled wordmark", y)
		}
	}
}

// checkStrokeTagline checks row 13 of the reveal frames. Before and after
// behave as under the sweep: the whole line or nothing. With the reveal the
// line gains whole words in reading order at a pace that depends on nothing
// but the step.
func checkStrokeTagline(t *testing.T, frames []Frame, card *Frame, mode TaglineReveal) {
	t.Helper()
	final := card.Cells[13]
	var words [][2]int
	for x := 0; x < Cols; x++ {
		start := x
		for x < Cols && !isBlank(final[x].Rune) {
			x++
		}
		if x > start {
			words = append(words, [2]int{start, x})
		}
	}
	for i := range frames {
		row := frames[i].Cells[13]
		switch mode {
		case TaglineBefore:
			if row != final {
				t.Fatalf("frame %d does not show the whole tagline", i)
			}
			continue
		case TaglineAfter:
			if row != ([Cols]Cell{}) {
				t.Fatalf("frame %d shows the tagline early", i)
			}
			continue
		}
		shown := 0
		for k, w := range words {
			whole, none := true, true
			for x := w[0]; x < w[1]; x++ {
				whole = whole && row[x] == final[x]
				none = none && isBlank(row[x].Rune)
			}
			if !whole && !none {
				t.Fatalf("frame %d shows part of tagline word %d", i, k)
			}
			if whole && shown != k {
				t.Fatalf("frame %d shows tagline word %d before word %d", i, k, shown)
			}
			if whole {
				shown++
			}
		}
		if want := min(len(words), len(words)*(i+1)/18); shown != want {
			t.Fatalf("frame %d shows %d tagline words, want %d", i, shown, want)
		}
		for x, cell := range row {
			if isBlank(final[x].Rune) && !isBlank(cell.Rune) {
				t.Fatalf("frame %d writes beside the tagline at column %d", i, x)
			}
		}
	}
}

// The drawing order comes from glyph shapes alone: a seed changes the digits
// and nothing else.
func TestStrokeOrderIgnoresSeed(t *testing.T) {
	pens := func(word string, seed uint64) (out [22][Rows][Cols]bool) {
		frames, _, err := Opening(Card{Word: word, Wordmark: WordmarkOptions{Seed: seed}, Reveal: RevealStroke})
		if err != nil {
			t.Fatal(err)
		}
		for i := range out {
			for y, row := range frames[i].Cells {
				for x, cell := range row {
					out[i][y][x] = cell.Rune == Full
				}
			}
		}
		return out
	}
	for _, word := range []string{"banner", "iqlink", "my_app", "prefixlookup"} {
		want := pens(word, 0)
		for seed := uint64(1); seed < 16; seed++ {
			if pens(word, seed) != want {
				t.Fatalf("seed %d changes the drawing order of %s", seed, word)
			}
		}
	}
}

// A letter is drawn as its glyph is drawn alone, wherever it stands in a word.
// LayoutWordmark lists a glyph's cells in the same order in both layouts, so
// the pens are compared cell by cell.
func TestStrokeOrderIgnoresPlace(t *testing.T) {
	draw := func(word string, font map[rune]Glyph) ([]MarkCell, []Frame) {
		opts := WordmarkOptions{Font: font}
		layout, err := LayoutWordmark(word, opts)
		if err != nil {
			t.Fatal(err)
		}
		frames, _, err := Opening(Card{Word: word, Wordmark: opts, Reveal: RevealStroke})
		if err != nil {
			t.Fatal(err)
		}
		return layout.Cells, frames
	}
	for _, tc := range []struct {
		word string
		font map[rune]Glyph
	}{{"banner", DefaultFont()}, {"my_app", DefaultFont()}, {"prefixlookup", CompactFont()}} {
		cells, frames := draw(tc.word, tc.font)
		for i, letter := range []rune(tc.word) {
			alone, aloneFrames := draw(string(letter), tc.font)
			for j, a := range alone {
				c := cells[j]
				for k := range 22 {
					if (frames[k].Cells[c.Y][c.X].Rune == Full) != (aloneFrames[k].Cells[a.Y][a.X].Rune == Full) {
						t.Fatalf("frame %d draws letter %d of %s unlike %q alone", k, i, tc.word, letter)
					}
				}
			}
			cells = cells[len(alone):]
		}
	}
}

// Two pixels touch when a cell of one is within a column of a cell of the
// other and their rows differ by at most one. A step between pixels that do
// not touch is a lift. Every built-in glyph starts on its top row and takes at
// most two lifts. A run along a row or column goes straight on while it can.
// A diagonal run does too, unless an undrawn pixel touches the pen on its row
// or column.
//
// testdata/strokes.txt holds how each of them is drawn: the glyph's nine rows
// with every pixel replaced by the step that draws it, in base 36. A change to
// the walk or to a glyph changes the heroes that projects generate, so it has
// to change that file too, where a reviewer sees which letters it reaches.
func TestStrokeWalk(t *testing.T) {
	sheet, err := os.ReadFile("testdata/strokes.txt")
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]string{}
	for _, line := range strings.Split(string(sheet), "\n") {
		if name, picture, ok := strings.Cut(strings.TrimSpace(line), ": "); ok {
			want[name] = picture
		}
	}
	type pixel struct {
		col, row int
		xs       []int
	}
	touching := func(a, b pixel) bool {
		if d := a.row - b.row; d < -1 || d > 1 {
			return false
		}
		for _, p := range a.xs {
			for _, q := range b.xs {
				if d := p - q; -1 <= d && d <= 1 {
					return true
				}
			}
		}
		return false
	}
	type glyph struct {
		letter rune
		opts   WordmarkOptions
	}
	fonts := []struct {
		name   string
		glyphs map[rune]Glyph
	}{{"default", DefaultFont()}, {"compact", CompactFont()}}
	count := 0
	for _, font := range fonts {
		glyphs := []glyph{{'I', WordmarkOptions{Font: font.glyphs, SansSerifI: true}}}
		for _, letter := range slices.Sorted(maps.Keys(font.glyphs)) {
			glyphs = append(glyphs, glyph{letter, WordmarkOptions{Font: font.glyphs}})
		}
		count += len(glyphs)
		for _, g := range glyphs {
			name := fmt.Sprintf("%s %q", font.name, g.letter)
			if g.opts.SansSerifI {
				name += " sans-serif"
			}
			layout, err := LayoutWordmark(string(g.letter), g.opts)
			if err != nil {
				t.Fatal(err)
			}
			frames, _, err := Opening(Card{Word: string(g.letter), Wordmark: g.opts, Reveal: RevealStroke})
			if err != nil {
				t.Fatal(err)
			}
			// No built-in glyph has more than 20 pixels, so the pen of
			// frame k is the pixel drawn at step k.
			var order []pixel
			for i := range 22 {
				var pen pixel
				for y := sweepTop; y < sweepBottom; y++ {
					for x, cell := range frames[i].Cells[y] {
						if cell.Rune == Full {
							pen = pixel{(x - layout.Left) / 2, y, append(pen.xs, x)}
						}
					}
				}
				if pen.xs != nil {
					order = append(order, pen)
				}
			}
			if len(order) == 0 {
				t.Errorf("%s has no pen", name)
				continue
			}
			width := layout.Width/2 + 1
			picture := bytes.Repeat([]byte(strings.Repeat(".", width-1)+"/"), len(Glyph{}))
			for k, p := range order {
				if at := (p.row-markTop)*width + p.col; 0 <= at && at < len(picture) {
					picture[at] = "0123456789abcdefghijkl"[k]
				}
			}
			if got := string(picture[:len(picture)-1]); got != want[name] {
				t.Errorf("%s is drawn %s, testdata/strokes.txt has %s", name, got, want[name])
			}
			if order[0].row != layout.Cells[0].Y {
				t.Errorf("%s starts below its top row", name)
			}
			lifts := 0
			for k := 1; k < len(order); k++ {
				at := order[k-1]
				if !touching(at, order[k]) {
					lifts++
					continue
				}
				if k < 2 || !touching(order[k-2], at) {
					continue
				}
				run := [2]int{at.col - order[k-2].col, at.row - order[k-2].row}
				beside := slices.ContainsFunc(order[k:], func(p pixel) bool {
					return touching(at, p) && (p.col == at.col || p.row == at.row)
				})
				if run[0] != 0 && run[1] != 0 && beside {
					continue
				}
				for _, later := range order[k+1:] {
					if later.col == at.col+run[0] && later.row == at.row+run[1] && touching(at, later) {
						t.Errorf("%s turns at step %d with an undrawn pixel straight ahead", name, k)
					}
				}
			}
			if lifts > 2 {
				t.Errorf("%s takes %d pen lifts, want at most 2", name, lifts)
			}
		}
	}
	if count != len(want) {
		t.Errorf("the fonts have %d glyphs, testdata/strokes.txt has %d", count, len(want))
	}
}

// No built-in glyph makes a pen choose between some pairs of turns, so
// testdata/strokes.txt cannot hold their order. A custom font's hero depends
// on it all the same. In each glyph here the pen meets one such pair with
// nothing else to choose by. The picture gives the step that draws each pixel.
func TestStrokeTurnOrder(t *testing.T) {
	for _, tc := range []struct{ name, glyph, want string }{
		{"right before up", "..#/##./##.", "..0/41./23."},
		{"up before left", "#../.##/.##", "0../.13/.42"},
		{"left before down-right", "..#/##./.##", "..0/21./.34"},
		{"down-left before up-right", "#.#/.##/##.", "0.5/.14/23."},
		{"up-right before up-left", ".#./.#./###/.#.", ".0./.1./524/.3."},
	} {
		var glyph Glyph
		copy(glyph[:], strings.Split(tc.glyph, "/"))
		layout, err := LayoutWordmark("x", WordmarkOptions{Font: map[rune]Glyph{'x': glyph}})
		if err != nil {
			t.Fatal(err)
		}
		picture := []byte(tc.glyph)
		width := strings.Index(tc.glyph, "/") + 1
		for k, p := range strokes(layout)[0] {
			picture[p.row*width+p.col] = byte('0' + k)
		}
		if got := string(picture); got != tc.want {
			t.Errorf("%s: drawn %s, want %s", tc.name, got, tc.want)
		}
	}
}

func strokeFixture(theme Theme) (Animation, error) {
	frames, card, err := Opening(Card{Word: "iqlink", Tagline: "Reusable terminal banners.", Supporting: "Deterministic frames and themes.", Install: "go get example.com/iqlink", Theme: theme, Reveal: RevealStroke})
	if err != nil {
		return Animation{}, err
	}
	card.Hold = time.Second
	frames = append(frames, card)
	return Animation{Frames: frames, StaticFrame: len(frames) - 1, Title: "iqlink", Description: "A stroke opening and static project card.", Command: "go run ./examples/stroke"}, nil
}

func TestStrokeThemeOverride(t *testing.T) {
	a, err := strokeFixture(Theme{})
	if err != nil {
		t.Fatal(err)
	}
	direct, err := strokeFixture(IQCapsTheme())
	if err != nil {
		t.Fatal(err)
	}
	converted, err := a.WithTheme(IQCapsTheme())
	if err != nil {
		t.Fatal(err)
	}
	back, err := converted.WithTheme(DefaultTheme())
	if err != nil {
		t.Fatal(err)
	}
	for i := range a.Frames {
		if converted.Frames[i].Cells != direct.Frames[i].Cells || converted.Frames[i].Hold != direct.Frames[i].Hold {
			t.Fatalf("converted frame %d differs from a direct iqcaps build", i)
		}
		if back.Frames[i].Cells != a.Frames[i].Cells || back.Frames[i].Hold != a.Frames[i].Hold {
			t.Fatalf("roundtrip changed frame %d", i)
		}
	}
}

func TestStrokeOutput(t *testing.T) {
	a, err := strokeFixture(Theme{})
	if err != nil {
		t.Fatal(err)
	}
	again, err := strokeFixture(Theme{})
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(a, again) {
		t.Fatal("stroke opening is not reproducible")
	}
	if err := a.Validate(); err != nil {
		t.Fatal(err)
	}
	var first, second bytes.Buffer
	if err := WriteSVG(&first, a); err != nil {
		t.Fatal(err)
	}
	if err := WriteSVG(&second, again); err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(first.Bytes(), second.Bytes()) {
		t.Fatal("stroke SVG is not reproducible")
	}
	for i := range a.Frames {
		a.Frames[i].Hold = time.Microsecond
	}
	var played bytes.Buffer
	if err := Play(&played, a, PlaybackOptions{Colors: NoColor}); err != nil {
		t.Fatal(err)
	}
	if s := played.String(); strings.Contains(s, "\x1b[0;") || !strings.Contains(s, string(Full)) {
		t.Fatal("playback without colour must keep the pen as an uncoloured block")
	}
}
