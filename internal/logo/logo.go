// Package logo renders the "бомж" pixel-art mark.
package logo

import (
	"fmt"
	"strings"
)

// pixels is the art. Keys: '.'=empty, H=beanie, F=skin, E=eye, B=beard,
// C=coat, G=bottle, K=bottle neck. Keep all rows the same width.
var pixels = []string{
	"......HHHHHHH.......",
	".....HHHHHHHHH......",
	"....HHHHHHHHHHH.....",
	"....HHHHHHHHHHH.....",
	"....FFFFFFFFFFF.....",
	"....FFEFFFFFEFF.....",
	"....FFFFFFFFFFF.....",
	"....FFBBBBBBBFF.KG..",
	"....BBBBBBBBBBBFGG..",
	"....BBBBBBBBBBBFGG..",
	"....BBBBBBBBBBBFGG..",
	"..CCCCCCCCCCCCCCCC..",
	"..CCCCCCCCCCCCCCCC..",
	"..CCCCCCCCCCCCCCCC..",
	"..CCCCCCCCCCCCCCCC..",
}

// palette maps a pixel key to 24-bit RGB.
var palette = map[byte][3]uint8{
	'H': {0x5A, 0x46, 0x36}, // beanie
	'F': {0xE0, 0xA8, 0x76}, // skin
	'E': {0x2E, 0x34, 0x40}, // eyes
	'B': {0x8A, 0x7A, 0x66}, // beard
	'C': {0x6B, 0x5B, 0x3E}, // coat
	'G': {0x4F, 0x7A, 0x5B}, // bottle
	'K': {0x7B, 0xAE, 0x86}, // bottle neck
}

// Render returns the logo as ANSI truecolor. Each pixel is two terminal
// cells wide so the pixels come out roughly square.
func Render() string {
	var sb strings.Builder
	for _, row := range pixels {
		for i := 0; i < len(row); i++ {
			rgb, ok := palette[row[i]]
			if !ok {
				sb.WriteString("\x1b[0m  ")
				continue
			}
			fmt.Fprintf(&sb, "\x1b[38;2;%d;%d;%dm██", rgb[0], rgb[1], rgb[2])
		}
		sb.WriteString("\x1b[0m\n")
	}
	return sb.String()
}
