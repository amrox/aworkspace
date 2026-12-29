package cmd

import (
	"fmt"
	"io"
	"os"
	"strconv"
	"strings"
	"unicode"

	"github.com/rivo/uniseg"
	"golang.org/x/term"
)

const (
	showDefaultWidth = 88
	showHeading      = "1;36"
	showBold         = "1"
	showMuted        = "2"
	showRef          = "35"
	showClean        = "32"
	showDirty        = "33"
	showOrphan       = "1;31"
)

type showTextOptions struct {
	width int
	color bool
}

func showTerminalOptions(out io.Writer, color string) showTextOptions {
	options := showTextOptions{
		width: showDefaultWidth,
		color: color == "always",
	}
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
type showSpan struct {
	text string
	ansi string
}

type showCell []showSpan

func (cell showCell) width() int {
	width := 0
	for _, span := range cell {
		width += uniseg.StringWidth(span.text)
	}
	return width
}

func (cell showCell) write(out *strings.Builder, color bool) {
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

type showRow [4]showCell

func writeShowText(out io.Writer, report showReport, options showTextOptions) error {
	var text strings.Builder
	name := showLiteral(report.Workspace.Name)
	if options.color {
		name = "│ " + name
	}
	showCell{{name, showHeading}}.write(&text, options.color)
	text.WriteByte('\n')
	showCell{{showLiteral(report.Workspace.Path), showMuted}}.write(&text, options.color)
	text.WriteByte('\n')

	if len(report.Repos) == 0 {
		text.WriteString("\nNo repositories configured.\n")
	} else {
		rows, counts := makeShowRows(report.Repos, options.color)
		counts.write(&text, options)
		text.WriteByte('\n')
		if !writeShowTable(&text, rows, options) {
			writeShowStacked(&text, rows, options)
		}
	}
	_, err := io.WriteString(out, text.String())
	return err
}

type showCounts struct {
	repos, worktrees, dirty, orphaned, withoutWorktrees int
}

func makeShowRows(repos []showRepo, color bool) ([]showRow, showCounts) {
	rows := make([]showRow, 0, len(repos))
	counts := showCounts{repos: len(repos)}
	for _, repo := range repos {
		name := showCell{{showLiteral(repo.Name), showBold}}
		if len(repo.Worktrees) == 0 {
			counts.withoutWorktrees++
			rows = append(rows, showRow{name, nil, nil, {{"no registered worktree", showMuted}}})
			continue
		}
		for _, wt := range repo.Worktrees {
			counts.worktrees++
			if wt.Dirty {
				counts.dirty++
			}
			if wt.OrphanCommits > 0 {
				counts.orphaned++
			}
			ref := "no branch"
			if wt.Branch != nil {
				ref = showLiteral(*wt.Branch)
			} else if wt.Head != "" {
				ref = wt.Head[:min(len(wt.Head), 7)] + " (no branch)"
			}
			rows = append(rows, showRow{
				name,
				{{text: showLiteral(wt.Path)}},
				{{ref, showRef}},
				showWorktreeState(wt, color),
			})
			name = nil // Further worktrees are listed under the same repo.
		}
	}
	return rows, counts
}

func showWorktreeState(wt showWorktree, color bool) showCell {
	var state showCell
	if wt.Dirty {
		label := "dirty"
		if color {
			label = "! " + label
		}
		state = append(state, showSpan{label, showDirty})
	}
	if wt.OrphanCommits > 0 {
		if wt.Dirty {
			separator := ", "
			if color {
				separator = " · "
			}
			state = append(state, showSpan{separator, showMuted})
		}
		state = append(state, showSpan{showCount(wt.OrphanCommits, "orphan commit"), showOrphan})
	}
	if len(state) == 0 {
		label := "clean"
		if color {
			label = "✓ " + label
		}
		state = showCell{{label, showClean}}
	}
	return state
}

func (counts showCounts) write(out *strings.Builder, options showTextOptions) {
	facts := showCell{
		{showCount(counts.repos, "repo"), showMuted},
		{showCount(counts.worktrees, "worktree"), showMuted},
	}
	if counts.dirty > 0 {
		facts = append(facts, showSpan{fmt.Sprintf("%d dirty", counts.dirty), showDirty})
	}
	if counts.orphaned > 0 {
		facts = append(facts, showSpan{fmt.Sprintf("%d with orphan commits", counts.orphaned), showOrphan})
	}
	if counts.withoutWorktrees > 0 {
		facts = append(facts, showSpan{fmt.Sprintf("%d without worktrees", counts.withoutWorktrees), showMuted})
	}

	separator := "  |  "
	if options.color {
		separator = "  ·  "
	}
	separatorWidth := uniseg.StringWidth(separator)
	width := 0
	for _, fact := range facts {
		factWidth := uniseg.StringWidth(fact.text)
		if width > 0 {
			if width+separatorWidth+factWidth > options.width {
				out.WriteByte('\n')
				width = 0
			} else {
				showCell{{separator, showMuted}}.write(out, options.color)
				width += separatorWidth
			}
		}
		showCell{fact}.write(out, options.color)
		width += factWidth
	}
	out.WriteByte('\n')
}

func writeShowTable(out *strings.Builder, rows []showRow, options showTextOptions) bool {
	header := showRow{{{"REPO", showMuted}}, {{"WORKTREE", showMuted}}, {{"REF", showMuted}}, {{"STATUS", showMuted}}}
	widths := [4]int{header[0].width(), header[1].width(), header[2].width(), header[3].width()}
	for _, row := range rows {
		for i, cell := range row {
			widths[i] = max(widths[i], cell.width())
		}
	}
	width := widths[0] + widths[1] + widths[2] + widths[3] + 6 // Two spaces between columns.
	if width > options.width {
		return false
	}

	writeShowRow(out, header, widths, options.color)
	rule := "-"
	dash := "-"
	if options.color {
		rule = "─"
		dash = "—"
	}
	showCell{{strings.Repeat(rule, width), showMuted}}.write(out, options.color)
	out.WriteByte('\n')
	for _, row := range rows {
		if len(row[1]) == 0 {
			row[1] = showCell{{dash, showMuted}}
			row[2] = row[1]
		}
		writeShowRow(out, row, widths, options.color)
	}
	return true
}

func writeShowRow(out *strings.Builder, row showRow, widths [4]int, color bool) {
	for i, cell := range row {
		cell.write(out, color)
		if i < len(row)-1 {
			out.WriteString(strings.Repeat(" ", widths[i]-cell.width()+2))
		}
	}
	out.WriteByte('\n')
}

func writeShowStacked(out *strings.Builder, rows []showRow, options showTextOptions) {
	separator := "  |  "
	if options.color {
		separator = "  ·  "
	}
	for i, row := range rows {
		if len(row[0]) > 0 {
			if i > 0 {
				out.WriteByte('\n')
			}
			row[0].write(out, options.color)
			out.WriteByte('\n')
		}
		if len(row[1]) == 0 {
			out.WriteString("  ")
			row[3].write(out, options.color)
			out.WriteByte('\n')
			continue
		}
		out.WriteString("  ")
		row[1].write(out, options.color)
		out.WriteString("\n    ")
		row[2].write(out, options.color)
		if 4+row[2].width()+uniseg.StringWidth(separator)+row[3].width() > options.width {
			out.WriteString("\n    ")
		} else {
			showCell{{separator, showMuted}}.write(out, options.color)
		}
		row[3].write(out, options.color)
		out.WriteByte('\n')
	}
}

func showCount(count int, unit string) string {
	if count != 1 {
		unit += "s"
	}
	return fmt.Sprintf("%d %s", count, unit)
}

func showLiteral(value string) string {
	if strings.IndexFunc(value, unicode.IsControl) != -1 {
		return strconv.QuoteToGraphic(value)
	}
	return value
}
