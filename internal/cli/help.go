package cli

import "strings"

const (
	helpBackground = "\x1b[48;2;24;24;27m"
	helpReset      = "\x1b[0m"
)

// Glyphs and palette from the supplied PowerShell banner.
var helpFont = map[byte][7]string{
	'F': {"11111", "11000", "11000", "11110", "11000", "11000", "11000"},
	'I': {"11", "11", "11", "11", "11", "11", "11"},
	'N': {"110011", "111011", "111011", "110111", "110111", "110011", "110011"},
	'T': {"111111", "001100", "001100", "001100", "001100", "001100", "001100"},
	'E': {"11111", "11000", "11000", "11110", "11000", "11000", "11111"},
	'R': {"11110", "11011", "11011", "11110", "11100", "11010", "11011"},
	'O': {"01110", "11011", "11011", "11011", "11011", "11011", "01110"},
}

var helpColors = map[byte]string{
	'B': "\x1b[38;2;80;174;204m",
	'S': "\x1b[38;2;185;185;192m",
	'W': "\x1b[38;2;225;225;230m",
	'F': "\x1b[38;2;0;135;255m",
	'Y': "\x1b[38;2;247;181;0m",
}

func helpEmblemPixel(x, y float64) byte {
	switch {
	case x < 22 && y >= 6-x/4 && y < 12-x/4:
		return 'F'
	case x < 20 && y >= 14-x/4 && y < 20-x/4:
		return 'F'
	case x >= 1 && x < 10 && y >= 20-x/3 && y < 20+x/3:
		return 'Y'
	default:
		return ' '
	}
}

func helpEmblemCell(top, bottom byte, color bool) string {
	if top == ' ' && bottom == ' ' {
		return " "
	}
	pixel, mark := top, "▀"
	if top == ' ' {
		pixel, mark = bottom, "▄"
	}
	if !color {
		if top != ' ' && bottom != ' ' {
			return "█"
		}
		return mark
	}
	background := ""
	if top != ' ' && bottom != ' ' {
		background = strings.Replace(helpColors[bottom], "[38;", "[48;", 1)
	}
	return helpColors[pixel] + background + mark + helpBackground
}

func helpBannerForWidth(color bool, width int) string {
	// Use a conventional terminal width when output has no measurable size.
	if width <= 0 {
		width = 80
	}
	if width >= 51 {
		return helpBlockBanner(color, width)
	}
	var out strings.Builder
	line := func(text string) {
		if color {
			out.WriteString(helpBackground + helpColors['W'])
		}
		out.WriteString(text)
		if color {
			out.WriteString(helpReset)
		}
		out.WriteByte('\n')
	}
	title := "Finterion"
	if width < 14 {
		for len(title) > width {
			line(title[:width])
			title = title[width:]
		}
		line(title)
		return out.String()
	}
	if color {
		title = helpColors['B'] + title + helpColors['W']
	}
	for y := 0; y < 6; y++ {
		var row strings.Builder
		row.WriteString("  ")
		for x := 0; x < 12; x++ {
			px, py := float64(x*2)+1, float64(y*4)+1
			row.WriteString(helpEmblemCell(helpEmblemPixel(px, py), helpEmblemPixel(px, py+2), color))
		}
		if width >= 40 {
			label := strings.Repeat(" ", 22)
			switch y {
			case 1:
				label = title + strings.Repeat(" ", 13)
			case 2:
				label = "Command-line interface"
			}
			if color {
				row.WriteString(helpColors['W'])
			}
			row.WriteString("  " + label + "  ")
		}
		line(row.String())
	}
	if width < 40 {
		line("  " + title)
		if width >= 24 {
			line("  Command-line interface")
		}
	}
	return out.String()
}

func helpBanner(color bool) string {
	return helpBlockBanner(color, 148)
}

func helpBlockBanner(color bool, availableWidth int) string {
	const title = "FINTERION"
	const emblemHeight = 12
	scale := 2
	if availableWidth < 102 {
		scale = 1
	}
	textWidth := 0
	for i := range title {
		textWidth += (len(helpFont[title[i]][0]) + 1) * scale
	}
	emblemGap, emblemWidth := 4, 24
	if scale == 1 {
		// The last two emblem columns are empty; cropping them preserves every pixel.
		emblemGap, emblemWidth = 1, 22
	}
	emblemX := textWidth + emblemGap
	showEmblem := availableWidth >= emblemX+emblemWidth
	width, height := textWidth, 12
	if showEmblem {
		width, height = emblemX+emblemWidth, emblemHeight+2
	}
	margin := (availableWidth - width) / 2
	if margin > 9 {
		margin = 9
	}
	framed := margin >= 3
	innerWidth := width + margin*2 - 6
	grid := make([][]byte, height)
	for y := range grid {
		grid[y] = make([]byte, width)
	}

	// Paint the entire offset shadow first, then overlay the lettering.
	for _, layer := range []byte{'S', 'B'} {
		offset := 0
		if layer == 'S' {
			offset = 1
		}
		x := 0
		for i := range title {
			glyph := helpFont[title[i]]
			for y, row := range glyph {
				for gx := range row {
					if row[gx] == '1' {
						for dx := 0; dx < scale; dx++ {
							grid[3+y+offset][x+gx*scale+dx+offset] = layer
						}
					}
				}
			}
			x += (len(glyph[0]) + 1) * scale
		}
	}

	var out strings.Builder
	style := func(code string) {
		if color {
			out.WriteString(code)
		}
	}
	frameLine := func(text string) {
		style(helpBackground + helpColors['W'])
		out.WriteString("  " + text + "  ")
		style(helpReset)
		out.WriteByte('\n')
	}
	paddingLine := "│" + strings.Repeat(" ", innerWidth) + "│"
	out.WriteByte('\n')
	if framed {
		frameLine("┌──" + strings.Repeat(" ", innerWidth-4) + "──┐")
		for i := 0; i < 2; i++ {
			frameLine(paddingLine)
		}
	}
	for y, row := range grid {
		label, labelX := "", 0
		switch y {
		case 2:
			label = "Welcome to Finterion"
		case 11:
			label = "Command-line interface"
			labelX = textWidth - scale - len(label)
		}
		style(helpBackground + helpColors['W'])
		out.WriteString(strings.Repeat(" ", margin))
		var previous byte
		for x, cell := range row {
			if showEmblem && x >= emblemX && y >= 1 && y <= emblemHeight {
				px, py := float64(x-emblemX)+0.5, float64((y-1)*2)+0.5
				top, bottom := helpEmblemPixel(px, py), helpEmblemPixel(px, py+1)
				out.WriteString(helpEmblemCell(top, bottom, color))
				previous = 0
				continue
			}
			if x >= labelX && x < labelX+len(label) {
				if previous != 'W' {
					style(helpColors['W'])
					previous = 'W'
				}
				out.WriteByte(label[x-labelX])
			} else if cell == 0 {
				out.WriteByte(' ')
			} else {
				if previous != cell {
					style(helpColors[cell])
					previous = cell
				}
				if cell == 'S' {
					shadow := '░'
					if scale == 1 {
						// Thin edges leave the one-column letter gaps visually open.
						switch {
						case x > 0 && row[x-1] == 'B':
							shadow = '▏'
						case y > 0 && grid[y-1][x] == 'B':
							shadow = '▔'
						default:
							shadow = '▘'
						}
					}
					out.WriteRune(shadow)
				} else {
					out.WriteRune('█')
				}
			}
		}
		style(helpColors['W'])
		out.WriteString(strings.Repeat(" ", margin))
		style(helpReset)
		out.WriteByte('\n')
	}
	if framed {
		for i := 0; i < 2; i++ {
			frameLine(paddingLine)
		}
		frameLine("└──" + strings.Repeat(" ", innerWidth-4) + "──┘")
	}
	return out.String()
}
