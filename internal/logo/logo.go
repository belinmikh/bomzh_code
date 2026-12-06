// Package logo renders the "бомж" pixel-art mark.
package logo

import (
	"fmt"
	"strings"
)

// pixels is the art, 40x30. Keys: '.'=empty, H=beanie, D=beanie band,
// F=skin, E=eye, B=beard, C=coat, S=scarf, W=button/label, G=bottle,
// K=bottle neck. Keep all rows the same width.
var pixels = []string{
	"............HHHHHHHHHHHHHH..............",
	"...........HHHHHHHHHHHHHHHH.............",
	"..........HHHHHHHHHHHHHHHHHH............",
	".........HHHHHHHHHHHHHHHHHHHH...........",
	".........HHHHHHHHHHHHHHHHHHHH...........",
	".........HHHHHHHHHHHHHHHHHHHH...........",
	".........DDDDDDDDDDDDDDDDDDDD...........",
	".........DDDDDDDDDDDDDDDDDDDD...........",
	".........FFFFFFFFFFFFFFFFFFFF...........",
	".........FFFFFFFFFFFFFFFFFFFF....KK.....",
	".........FFFEEFFFFFFFFFFEEFFF....KK.....",
	".........FFFFFFFFFFFFFFFFFFFF....KK.....",
	".........FFFFBBBBBBBBBBBBFFFF....KK.....",
	".........FFBBBBBBBBBBBBBBBBBBFF.GGGG....",
	".........FBBBBBBBBBBBBBBBBBBBBF.GGGG....",
	".........BBBBBBBBBBBBBBBBBBBB...GGGG....",
	".........BBBBBBBBBBBBBBBBBBBB...WWWW....",
	"..........BBBBBBBBBBBBBBBBBB....GGGG....",
	"...........BBBBBBBBBBBBBBBB.....GGGG....",
	"............BBBBBBBBBBBBBB......GGGG....",
	"..........CCCCSSSSSSSSSSSSCCCC..........",
	".........CCCCCSSSSSSSSSSSSCCCCC.........",
	"........CCCCCCCCCCCCCCCCCCCCCCCC........",
	"........CCCCCCCCCCCCCCCCCCCCCCCC........",
	".......CCCCCCCCCCCCWWCCCCCCCCCCCC.......",
	".......CCCCCCCCCCCCCCCCCCCCCCCCCC.......",
	"......CCCCCCCCCCCCCCCCCCCCCCCCCCCC......",
	"......CCCCCCCCCCCCCCWWCCCCCCCCCCCC......",
	"......CCCCCCCCCCCCCCCCCCCCCCCCCCCC......",
	"......CCCCCCCCCCCCCCCCCCCCCCCCCCCC......",
}

// palette maps a pixel key to 24-bit RGB.
var palette = map[byte][3]uint8{
	'H': {0x5A, 0x46, 0x36}, // beanie
	'D': {0x3F, 0x30, 0x26}, // beanie band
	'F': {0xE0, 0xA8, 0x76}, // skin
	'E': {0x2E, 0x34, 0x40}, // eyes
	'B': {0x8A, 0x7A, 0x66}, // beard
	'C': {0x6B, 0x5B, 0x3E}, // coat
	'S': {0x9B, 0x3A, 0x3A}, // scarf
	'W': {0xD8, 0xD0, 0xB8}, // buttons, bottle label
	'G': {0x4F, 0x7A, 0x5B}, // bottle
	'K': {0x7B, 0xAE, 0x86}, // bottle neck
}

// Render returns the logo as ANSI truecolor. Two pixel rows are packed into
// one terminal row with half blocks, so the art is 40 columns wide and 15 rows
// tall — the same footprint as a 20x15 art at double resolution.
func Render() string {
	var sb strings.Builder
	for y := 0; y < len(pixels); y += 2 {
		top := pixels[y]
		bottom := ""
		if y+1 < len(pixels) {
			bottom = pixels[y+1]
		}
		for x := 0; x < len(top); x++ {
			t, tok := colorAt(top, x)
			b, bok := colorAt(bottom, x)
			switch {
			case tok && bok:
				fmt.Fprintf(&sb, "\x1b[38;2;%d;%d;%dm\x1b[48;2;%d;%d;%dm▀",
					t[0], t[1], t[2], b[0], b[1], b[2])
			case tok:
				fmt.Fprintf(&sb, "\x1b[38;2;%d;%d;%dm\x1b[49m▀", t[0], t[1], t[2])
			case bok:
				fmt.Fprintf(&sb, "\x1b[38;2;%d;%d;%dm\x1b[49m▄", b[0], b[1], b[2])
			default:
				sb.WriteString("\x1b[0m ")
			}
		}
		sb.WriteString("\x1b[0m\n")
	}
	return sb.String()
}

func colorAt(row string, x int) ([3]uint8, bool) {
	if x >= len(row) {
		return [3]uint8{}, false
	}
	c, ok := palette[row[x]]
	return c, ok
}
