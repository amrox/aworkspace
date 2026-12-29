package cmd

import (
	"encoding/json"
	"fmt"
	"io"
	"os"
	"strconv"
	"strings"
	"unicode"

	"github.com/rivo/uniseg"
	"github.com/spf13/cobra"
	"golang.org/x/term"
)

type outputFlags struct {
	format string
	color  string
}

func (flags *outputFlags) register(cmd *cobra.Command) {
	cmd.Flags().StringVarP(&flags.format, "output", "o", "text", "output format (text or json)")
	cmd.Flags().StringVar(&flags.color, "color", "auto", "color output (auto, always or never)")
}

func (flags outputFlags) validate() error {
	if flags.format != "text" && flags.format != "json" {
		return fmt.Errorf("invalid output format %q (want text or json)", flags.format)
	}
	switch flags.color {
	case "auto", "always", "never":
		return nil
	default:
		return fmt.Errorf("invalid color mode %q (want auto, always or never)", flags.color)
	}
}

func writeJSON(out io.Writer, value any) error {
	encoder := json.NewEncoder(out)
	encoder.SetIndent("", "  ")
	return encoder.Encode(value)
}

const (
	defaultTextWidth = 88
	textHeading      = "1;36"
	textBold         = "1"
	textMuted        = "2"
)

type textOptions struct {
	width int
	color bool
}

func terminalOptions(out io.Writer, color string) textOptions {
	options := textOptions{width: defaultTextWidth, color: color == "always"}
	file, ok := out.(interface{ Fd() uintptr })
	if !ok || !term.IsTerminal(int(file.Fd())) {
		return options
	}
	if width, _, err := term.GetSize(int(file.Fd())); err == nil && width > 0 {
		options.width = width
	}
	if color == "auto" && os.Getenv("NO_COLOR") == "" && os.Getenv("TERM") != "dumb" {
		options.color = true
	}
	return options
}

// A cell can contain several colors. Its width only counts visible text.
type textSpan struct {
	text string
	ansi string
}

type textCell []textSpan

func (cell textCell) width() int {
	width := 0
	for _, span := range cell {
		width += uniseg.StringWidth(span.text)
	}
	return width
}

func (cell textCell) write(out *strings.Builder, color bool) {
	for _, span := range cell {
		if color && span.ansi != "" {
			out.WriteString("\x1b[" + span.ansi + "m")
			out.WriteString(span.text)
			out.WriteString("\x1b[0m")
		} else {
			out.WriteString(span.text)
		}
	}
}

type textRow []textCell

// writeTextTable leaves the buffer untouched when the rows need a wider terminal.
func writeTextTable(out *strings.Builder, header textRow, rows []textRow, options textOptions) bool {
	const columnGap = 2
	widths := make([]int, len(header))
	width := (len(header) - 1) * columnGap
	for i, cell := range header {
		widths[i] = cell.width()
		for _, row := range rows {
			widths[i] = max(widths[i], row[i].width())
		}
		width += widths[i]
	}
	if width > options.width {
		return false
	}

	writeRow := func(row textRow) {
		for i, cell := range row {
			cell.write(out, options.color)
			if i < len(row)-1 {
				out.WriteString(strings.Repeat(" ", widths[i]-cell.width()+columnGap))
			}
		}
		out.WriteByte('\n')
	}
	writeRow(header)
	rule := "-"
	if options.color {
		rule = "─"
	}
	textCell{{strings.Repeat(rule, width), textMuted}}.write(out, options.color)
	out.WriteByte('\n')
	for _, row := range rows {
		writeRow(row)
	}
	return true
}

func textCount(count int, unit string) string {
	if count != 1 {
		unit += "s"
	}
	return fmt.Sprintf("%d %s", count, unit)
}

func textLiteral(value string) string {
	if strings.IndexFunc(value, unicode.IsControl) != -1 {
		return strconv.QuoteToGraphic(value)
	}
	return value
}
