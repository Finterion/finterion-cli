package cli

import (
	"bytes"
	"regexp"
	"strings"
	"testing"
	"unicode/utf8"
)

func TestHelpBanner(t *testing.T) {
	for _, tc := range []struct {
		name   string
		args   []string
		banner bool
		text   string
	}{
		{name: "long flag", args: []string{"--help"}, banner: true, text: "Available Commands:"},
		{name: "short flag", args: []string{"-h"}, banner: true, text: "Available Commands:"},
		{name: "help command", args: []string{"help"}, banner: true, text: "Available Commands:"},
		{name: "no arguments", banner: true, text: "Available Commands:"},
		{name: "no color", args: []string{"--no-color", "--help"}, banner: true, text: "Available Commands:"},
		{name: "subcommand", args: []string{"backtest", "--help"}, text: "finterion backtest [command]"},
		{name: "subcommand help", args: []string{"help", "backtest"}, text: "finterion backtest [command]"},
		{name: "version", args: []string{"--version"}, text: "finterion version test"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			root := NewRootCommand(BuildInfo{Version: "test"})
			description := root.Long
			var out bytes.Buffer
			root.SetOut(&out)
			root.SetErr(&out)
			root.SetArgs(tc.args)
			if err := root.Execute(); err != nil {
				t.Fatal(err)
			}
			got := out.String()
			if strings.Contains(got, helpBannerForWidth(false, 0)) != tc.banner {
				t.Fatalf("unexpected banner visibility:\n%s", got)
			}
			if !strings.Contains(got, tc.text) {
				t.Fatalf("missing %q:\n%s", tc.text, got)
			}
			if strings.Contains(got, "\x1b[") {
				t.Fatal("redirected help must not contain ANSI escapes")
			}
			if root.Long != description {
				t.Fatal("help changed the command description")
			}
		})
	}
}

func TestHelpBannerRendering(t *testing.T) {
	plain := helpBanner(false)
	colored := helpBanner(true)
	for _, color := range []string{"80;174;204", "185;185;192", "225;225;230", "0;135;255", "247;181;0"} {
		if !strings.Contains(colored, "\x1b[38;2;"+color+"m") {
			t.Fatalf("banner is missing supplied color %s", color)
		}
	}
	if strings.Contains(plain, "\x1b[") {
		t.Fatal("plain banner contains ANSI escapes")
	}
	lines := strings.Split(plain, "\n")
	if len(lines) != 22 {
		t.Fatalf("banner has %d lines, want 20 framed lines plus outer newlines", len(lines))
	}
	for _, line := range lines[1 : len(lines)-1] {
		if utf8.RuneCountInString(line) != 148 {
			t.Fatalf("banner line does not match the supplied 148-column layout: %q", line)
		}
	}
	if !strings.HasPrefix(lines[1], "  ┌──") || !strings.HasSuffix(lines[20], "──┘  ") {
		t.Fatal("banner must retain the supplied corner frame")
	}
	if !strings.HasPrefix(lines[6], strings.Repeat(" ", 9)+"Welcome to Finterion") {
		t.Fatal("welcome label is not at the supplied position")
	}
	if !strings.HasPrefix(lines[15], strings.Repeat(" ", 87)+"Command-line interface") {
		t.Fatal("subtitle is not aligned beneath the lettering")
	}
	if !strings.Contains(plain, "░") {
		t.Fatal("banner must retain the offset shadow")
	}
	// Colored solid cells use an upper block with a matching lower background.
	solid := regexp.MustCompile(`\x1b\[48;2;(0;135;255|247;181;0)m▀`).ReplaceAllString(colored, "█")
	stripped := regexp.MustCompile(`\x1b\[[0-9;]*m`).ReplaceAllString(solid, "")
	if stripped != plain {
		t.Fatal("colored banner must preserve the monochrome geometry")
	}
	for _, line := range strings.Split(colored, "\n")[1:21] {
		if !strings.HasPrefix(line, helpBackground) || !strings.HasSuffix(line, helpReset) {
			t.Fatal("each banner line must set the dark background and reset styling")
		}
	}
}

func TestHelpBannerForWidth(t *testing.T) {
	ansi := regexp.MustCompile(`\x1b\[[0-9;]*m`)
	for _, width := range []int{-1, 0, 1, 8, 9, 13, 14, 23, 24, 39, 40, 50, 51, 56, 57, 73, 74, 75, 78, 79, 80, 81, 84, 85, 97, 101, 102, 107, 108, 120, 129, 130, 135, 136, 147, 148, 149, 200} {
		for _, color := range []bool{false, true} {
			got := helpBannerForWidth(color, width)
			plain := ansi.ReplaceAllString(got, "")
			limit := width
			if limit <= 0 {
				limit = 80
			}
			for _, line := range strings.Split(plain, "\n") {
				if utf8.RuneCountInString(line) > limit {
					t.Fatalf("width %d, color %v: banner overflows with %q", width, color, line)
				}
			}
			if !color && got != plain {
				t.Fatalf("width %d: monochrome banner contains ANSI escapes", width)
			}
			if limit >= 148 {
				if got != helpBanner(color) {
					t.Fatalf("width %d: full artwork changed", width)
				}
			}
			if limit >= 51 {
				scale := 1
				if limit >= 102 {
					scale = 2
				}
				lines := strings.Split(plain, "\n")
				welcomeRow := -1
				for i, line := range lines {
					if strings.Contains(line, "Welcome to Finterion") {
						welcomeRow = i
						break
					}
				}
				if welcomeRow < 0 || welcomeRow+7 >= len(lines) {
					t.Fatalf("width %d: missing block-letter banner", width)
				}
				if !strings.HasPrefix(strings.TrimSpace(lines[welcomeRow+1]), strings.Repeat("█", 5*scale)) {
					t.Fatalf("width %d: wrong lettering scale", width)
				}
				for _, line := range lines[welcomeRow+1 : welcomeRow+8] {
					if !strings.Contains(line, "█") {
						t.Fatalf("width %d: lost one of the seven lettering rows", width)
					}
				}
				shadow := "░"
				if scale == 1 {
					shadow = "▏"
				}
				if !strings.Contains(plain, shadow) || !strings.Contains(plain, "Command-line interface") {
					t.Fatalf("width %d: block banner lost its shadow or subtitle", width)
				}
			} else if limit >= 9 {
				if !strings.Contains(plain, "Finterion") {
					t.Fatalf("width %d: compact banner lost the title", width)
				}
			} else if strings.ReplaceAll(plain, "\n", "") != "Finterion" {
				t.Fatalf("width %d: narrow title was truncated", width)
			}
			withEmblem := limit >= 130 || (limit >= 74 && limit < 102) || (limit >= 14 && limit < 51)
			if color {
				for _, key := range []byte{'F', 'Y'} {
					if strings.Contains(got, helpColors[key]) != withEmblem {
						t.Fatalf("width %d: unexpected emblem visibility for color %c", width, key)
					}
				}
			}
		}
	}
}

func TestStandardBannerPreservesDetails(t *testing.T) {
	standard := strings.Split(helpBannerForWidth(false, 80), "\n")
	wide := strings.Split(helpBanner(false), "\n")
	if len(standard) != len(wide) || !strings.Contains(standard[1], "┌──") {
		t.Fatal("80-column banner must retain the frame and full emblem height")
	}
	if strings.Contains(strings.Join(standard, "\n"), "░") {
		t.Fatal("narrow shadows must not fill the letter gaps")
	}
	for y := 0; y < 14; y++ {
		got := []rune(standard[4+y])
		want := []rune(wide[4+y])
		if string(got[55:77]) != string(want[115:137]) {
			t.Fatalf("emblem row %d lost detail at 80 columns", y)
		}
		if strings.TrimSpace(string(want[137:139])) != "" {
			t.Fatalf("cropped emblem columns are not empty at row %d", y)
		}
	}
	x := 3
	for _, letter := range []byte("FINTERION") {
		glyph := helpFont[letter]
		for y, pixels := range glyph {
			row := []rune(standard[7+y])
			for gx := range pixels {
				if (row[x+gx] == '█') != (pixels[gx] == '1') {
					t.Fatalf("letter %c lost a foreground pixel at (%d, %d)", letter, gx, y)
				}
			}
		}
		x += len(glyph[0]) + 1
	}
}

func TestHelpEmblemPixel(t *testing.T) {
	for _, tc := range []struct {
		x, y float64
		want byte
	}{
		{x: 0.5, y: 0.5, want: ' '},
		{x: 0.5, y: 6.5, want: 'F'},
		{x: 21.5, y: 1.5, want: 'F'},
		{x: 22.5, y: 1.5, want: ' '},
		{x: 0.5, y: 12.5, want: ' '},
		{x: 0.5, y: 14.5, want: 'F'},
		{x: 19.5, y: 10.5, want: 'F'},
		{x: 20.5, y: 10.5, want: ' '},
		{x: 5.5, y: 20.5, want: 'Y'},
		{x: 9.5, y: 22.5, want: 'Y'},
		{x: 10.5, y: 22.5, want: ' '},
		{x: 5.5, y: 23.5, want: ' '},
	} {
		if got := helpEmblemPixel(tc.x, tc.y); got != tc.want {
			t.Errorf("pixel(%g, %g) = %q, want %q", tc.x, tc.y, got, tc.want)
		}
	}
}
