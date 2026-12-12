package main

import (
	_ "embed"
	"fmt"
	"math"
	"os"
	"regexp"
	"sort"
	"strconv"
	"strings"
)

// markSVG is docs/assets/mark-color.svg. The banner is drawn from its bars, so the terminal seed is the
// real mark, bar for bar. A test keeps the two copies identical.
//
//go:embed mark.svg
var markSVG string

// The mark's row grid (brand-guide.md, Mark grid): bars are 10 tall on a 14.25 pitch. One terminal line
// is one row, and a cell is about half as wide as it is tall, so one column is half a pitch.
const (
	rowPitch = 14.25
	colWidth = rowPitch / 2
	barGlyph = "▆" // lower three quarters: 10 of 14.25 is 70%, so the gap between rows shows
)

// Seed gradient stops from brand-guide.md, at 0%, 45%, and 100% of the mark's height.
var (
	gradientLight = [3][3]uint8{{0x5F, 0xD8, 0x5A}, {0xED, 0xB5, 0x2B}, {0xF2, 0x6B, 0x5E}}
	gradientDark  = [3][3]uint8{{0x9C, 0xF2, 0x7A}, {0xFF, 0xE2, 0x7A}, {0xFF, 0x9E, 0x8A}}
)

var rectRE = regexp.MustCompile(`<rect x="([\d.]+)" y="([\d.]+)" width="([\d.]+)" height="([\d.]+)"`)

type bar struct{ x, y, w float64 }

// markRows lays the mark's bars out as terminal cells: each row is a string of barGlyph and spaces.
// It also returns each row's vertical position from 0 at the top bar to 1 at the bottom, for the gradient.
func markRows() ([]string, []float64) {
	var bars []bar
	minX, minY, maxY := math.Inf(1), math.Inf(1), math.Inf(-1)
	for _, m := range rectRE.FindAllStringSubmatch(markSVG, -1) {
		x, _ := strconv.ParseFloat(m[1], 64)
		y, _ := strconv.ParseFloat(m[2], 64)
		w, _ := strconv.ParseFloat(m[3], 64)
		h, _ := strconv.ParseFloat(m[4], 64)
		bars = append(bars, bar{x, y, w})
		minX, minY, maxY = math.Min(minX, x), math.Min(minY, y), math.Max(maxY, y+h)
	}
	byRow := map[int][]bar{}
	last := 0
	for _, b := range bars {
		r := int(math.Round((b.y - minY) / rowPitch))
		byRow[r] = append(byRow[r], b)
		last = max(last, r)
	}
	rows := make([]string, last+1)
	pos := make([]float64, last+1)
	for r := 0; r <= last; r++ {
		row := byRow[r]
		sort.Slice(row, func(i, j int) bool { return row[i].x < row[j].x })
		var cells []bool
		for _, b := range row {
			// Round each bar's width and center, not its two edges, so bars of equal width stay equal.
			n := max(1, int(math.Round(b.w/colWidth)))
			start := max(0, int(math.Round((b.x+b.w/2-minX)/colWidth-float64(n)/2)))
			// Bars in one row never touch in the mark, so keep at least one empty cell between them.
			if len(cells) > 0 && start <= len(cells) {
				start = len(cells) + 1
			}
			end := start + n
			for len(cells) < end {
				cells = append(cells, false)
			}
			for c := start; c < end; c++ {
				cells[c] = true
			}
		}
		var sb strings.Builder
		for _, on := range cells {
			if on {
				sb.WriteString(barGlyph)
			} else {
				sb.WriteByte(' ')
			}
		}
		rows[r] = sb.String()
		center := minY + float64(r)*rowPitch + 5
		pos[r] = (center - minY) / (maxY - minY)
	}
	return rows, pos
}

// gradientAt interpolates the seed gradient at t from 0 to 1.
func gradientAt(stops [3][3]uint8, t float64) [3]uint8 {
	a, b, f := stops[0], stops[1], t/0.45
	if t > 0.45 {
		a, b, f = stops[1], stops[2], (t-0.45)/0.55
	}
	var out [3]uint8
	for i := range out {
		out[i] = uint8(math.Round(float64(a[i]) + (float64(b[i])-float64(a[i]))*f))
	}
	return out
}

// colorize wraps text in a 24-bit foreground color and a reset.
func colorize(text string, c [3]uint8) string {
	return fmt.Sprintf("\x1b[38;2;%d;%d;%dm%s\x1b[0m", c[0], c[1], c[2], text)
}

// useColor reports whether stdout is a terminal that wants color: not redirected, NO_COLOR unset
// (no-color.org), and TERM not dumb.
func useColor() bool {
	if os.Getenv("NO_COLOR") != "" || os.Getenv("TERM") == "dumb" {
		return false
	}
	fi, err := os.Stdout.Stat()
	return err == nil && fi.Mode()&os.ModeCharDevice != 0
}

// lightBackground reads COLORFGBG ("fg;bg"), which many terminals set; light backgrounds are 7 and 15.
// Without it, the terminal is taken as dark and gets the brighter set brand-guide.md gives for dark grounds.
func lightBackground() bool {
	v := os.Getenv("COLORFGBG")
	bg := v[strings.LastIndex(v, ";")+1:]
	return bg == "7" || bg == "15"
}
