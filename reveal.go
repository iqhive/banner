// Copyright 2026 IQ Hive Limited
// SPDX-License-Identifier: Apache-2.0

package banner

// Reveal selects how the opening brings the wordmark on. Every reveal fills
// the same 22 frames with the same holds, so choosing one never moves a later
// frame. Its zero value selects the sweep.
type Reveal string

const (
	// RevealSweep settles hexadecimal noise from left to right (default).
	RevealSweep Reveal = "sweep"
	// RevealStroke draws every letter at once along its strokes, one pen a
	// letter. A pen is a solid block in its letter's colour and leaves the
	// settled digits behind it as ink. There is no noise.
	RevealStroke Reveal = "stroke"
)

const (
	// The largest letter takes at most strokeSteps steps, which leaves the
	// reveal's last two frames to the settled wordmark.
	strokeSteps = 20
	// The tagline's words arrive over taglineSteps steps whatever the name, so
	// a theme that changes the glyphs cannot move them.
	taglineSteps = 18
)

// A markPixel holds the cells one lit glyph pixel covers, one for a half pixel
// and otherwise two. A pen draws whole pixels, so the walk and the frames work
// on pixels and not on cells.
type markPixel struct {
	col, row int
	cells    []MarkCell
}

// strokes returns each letter's pixels in the order its pen draws them. The
// order comes from the glyph's shape alone, so a custom font needs no stroke
// table.
func strokes(layout Wordmark) [][]markPixel {
	var letters [][]markPixel
	for _, c := range layout.Cells {
		for len(letters) <= c.Letter {
			letters = append(letters, nil)
		}
		// Glyphs are whole pixels wide, so both cells of a pixel halve to the
		// same column. LayoutWordmark lists a letter's cells in reading order,
		// which keeps the cells of one pixel together.
		col, row := (c.X-layout.Left-c.Letter*layout.Gap)/2, c.Y-markTop
		pix := letters[c.Letter]
		if n := len(pix); n == 0 || pix[n-1].col != col || pix[n-1].row != row {
			pix = append(pix, markPixel{col: col, row: row})
		}
		pix[len(pix)-1].cells = append(pix[len(pix)-1].cells, c)
		letters[c.Letter] = pix
	}
	for i, pix := range letters {
		letters[i] = penOrder(pix)
	}
	return letters
}

// penOrder puts one letter's pixels, given in reading order, in drawing order.
// A stroke starts on the first undrawn run of pixels in reading order, at the
// end with fewer undrawn neighbours. The pen goes straight on when it can.
// When it cannot, or when a diagonal run passes an undrawn pixel on the pen's
// row or column, it takes the neighbour with the fewest undrawn neighbours of
// its own, preferring straight on, then down, right, up, left and the
// diagonals. It lifts when no undrawn pixel touches it. Starting at the top
// and preferring down draws stems downwards. Taking the neighbour closest to
// being cut off keeps pen lifts few. A diagonal run chooses again because a
// diagonal step is often a rounded corner and not a stroke: the bowl of R
// would otherwise run on into its leg.
func penOrder(pix []markPixel) []markPixel {
	drawn := make([]bool, len(pix))
	undrawnAround := func(i int) int {
		n := 0
		for j := range pix {
			if j != i && !drawn[j] && touching(pix[i], pix[j]) {
				n++
			}
		}
		return n
	}
	order := make([]markPixel, 0, len(pix))
	for len(order) < len(pix) {
		first := 0
		for drawn[first] {
			first++
		}
		end := first
		for end+1 < len(pix) && !drawn[end+1] && pix[end+1].row == pix[end].row && touching(pix[end], pix[end+1]) {
			end++
		}
		at := first
		if undrawnAround(end) < undrawnAround(first) {
			at = end
		}
		var last [2]int
		for at >= 0 {
			drawn[at] = true
			order = append(order, pix[at])
			next, fewest, turn := -1, 0, 0
			ahead, beside := -1, false
			var move [2]int
			for j := range pix {
				if drawn[j] || !touching(pix[at], pix[j]) {
					continue
				}
				step := [2]int{pix[j].col - pix[at].col, pix[j].row - pix[at].row}
				n, t := undrawnAround(j), penTurn(step)
				if step == last {
					ahead, t = j, -1
				}
				beside = beside || step[0] == 0 || step[1] == 0
				if next < 0 || n < fewest || n == fewest && t < turn {
					next, fewest, turn, move = j, n, t, step
				}
			}
			if diagonal := last[0] != 0 && last[1] != 0; ahead >= 0 && !(diagonal && beside) {
				next, move = ahead, last
			}
			at, last = next, move
		}
	}
	return order
}

// touching reports whether a pen can step between two pixels. A cell of one
// must be within a column of a cell of the other, so half-pixel stems a blank
// column apart stay separate strokes.
func touching(a, b markPixel) bool {
	if a.row-b.row > 1 || b.row-a.row > 1 {
		return false
	}
	for _, p := range a.cells {
		for _, q := range b.cells {
			if d := p.X - q.X; -1 <= d && d <= 1 {
				return true
			}
		}
	}
	return false
}

// penTurn ranks a move for a pen that has to choose: down, right, up, left,
// then the diagonals. Down comes first so that stems are drawn downwards.
func penTurn(move [2]int) int {
	turns := [...][2]int{{0, 1}, {1, 0}, {0, -1}, {-1, 0}, {1, 1}, {-1, 1}, {1, -1}, {-1, -1}}
	for rank, turn := range turns {
		if move == turn {
			return rank
		}
	}
	return len(turns)
}

// strokeFrame draws the wordmark rows of one stroke frame. Every pen moves at
// the same speed, so short letters finish first and no pen waits on a pixel.
// Ink is the settled card's cell from the moment it appears. A pen takes the
// style of its pixel's left cell so that it stays one block inside a prefix
// gradient.
func strokeFrame(f *Frame, step int, letters [][]markPixel, style func(MarkCell) Style) {
	longest := 0
	for _, pix := range letters {
		longest = max(longest, len(pix))
	}
	speed := (longest + strokeSteps - 1) / strokeSteps
	for _, pix := range letters {
		inked := min(step*speed, len(pix))
		for k, p := range pix[:min(inked+speed, len(pix))] {
			for _, c := range p.cells {
				cell := Cell{Rune: c.Digit, Style: style(c)}
				if k >= inked {
					cell = Cell{Rune: Full, Style: style(p.cells[0])}
				}
				f.Cells[c.Y][c.X] = cell
			}
		}
	}
}

// strokeTagline draws the header row of one stroke frame. With the reveal it
// shows whole words at their final columns: a pen draws strokes, so a word
// cut off between two letters would read as typing.
func strokeTagline(f *Frame, step int, tagline string, mode TaglineReveal) {
	if mode == TaglineAfter {
		return
	}
	runes := []rune(tagline)
	wordEnds := []int{0}
	for i, r := range runes {
		if !isBlank(r) && (i+1 == len(runes) || isBlank(runes[i+1])) {
			wordEnds = append(wordEnds, i+1)
		}
	}
	words := len(wordEnds) - 1
	shown := len(runes)
	if arrived := words * (step + 1) / taglineSteps; mode == TaglineWithReveal && arrived < words {
		shown = wordEnds[arrived]
	}
	f.Text((Cols-len(runes))/2, 13, string(runes[:shown]), Plain)
}
