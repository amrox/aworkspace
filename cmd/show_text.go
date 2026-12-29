package cmd

import (
	"fmt"
	"io"
	"strings"

	"github.com/rivo/uniseg"
)

const (
	showRef    = "35"
	showClean  = "32"
	showDirty  = "33"
	showOrphan = "1;31"
)

func writeShowText(out io.Writer, report showReport, options textOptions) error {
	var text strings.Builder
	name := textLiteral(report.Workspace.Name)
	if options.color {
		name = "│ " + name
	}
	textCell{{name, textHeading}}.write(&text, options.color)
	text.WriteByte('\n')
	textCell{{textLiteral(report.Workspace.Path), textMuted}}.write(&text, options.color)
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

func makeShowRows(repos []showRepo, color bool) ([]textRow, showCounts) {
	rows := make([]textRow, 0, len(repos))
	counts := showCounts{repos: len(repos)}
	for _, repo := range repos {
		name := textCell{{textLiteral(repo.Name), textBold}}
		if len(repo.Worktrees) == 0 {
			counts.withoutWorktrees++
			rows = append(rows, textRow{name, nil, nil, {{"no registered worktree", textMuted}}})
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
				ref = textLiteral(*wt.Branch)
			} else if wt.Head != "" {
				ref = wt.Head[:min(len(wt.Head), 7)] + " (no branch)"
			}
			rows = append(rows, textRow{
				name,
				{{text: textLiteral(wt.Path)}},
				{{ref, showRef}},
				showWorktreeState(wt, color),
			})
			name = nil // Further worktrees are listed under the same repo.
		}
	}
	return rows, counts
}

func showWorktreeState(wt showWorktree, color bool) textCell {
	var state textCell
	if wt.Dirty {
		label := "dirty"
		if color {
			label = "! " + label
		}
		state = append(state, textSpan{label, showDirty})
	}
	if wt.OrphanCommits > 0 {
		if wt.Dirty {
			separator := ", "
			if color {
				separator = " · "
			}
			state = append(state, textSpan{separator, textMuted})
		}
		state = append(state, textSpan{textCount(wt.OrphanCommits, "orphan commit"), showOrphan})
	}
	if len(state) == 0 {
		label := "clean"
		if color {
			label = "✓ " + label
		}
		state = textCell{{label, showClean}}
	}
	return state
}

func (counts showCounts) write(out *strings.Builder, options textOptions) {
	facts := textCell{
		{textCount(counts.repos, "repo"), textMuted},
		{textCount(counts.worktrees, "worktree"), textMuted},
	}
	if counts.dirty > 0 {
		facts = append(facts, textSpan{fmt.Sprintf("%d dirty", counts.dirty), showDirty})
	}
	if counts.orphaned > 0 {
		facts = append(facts, textSpan{fmt.Sprintf("%d with orphan commits", counts.orphaned), showOrphan})
	}
	if counts.withoutWorktrees > 0 {
		facts = append(facts, textSpan{fmt.Sprintf("%d without worktrees", counts.withoutWorktrees), textMuted})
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
				textCell{{separator, textMuted}}.write(out, options.color)
				width += separatorWidth
			}
		}
		textCell{fact}.write(out, options.color)
		width += factWidth
	}
	out.WriteByte('\n')
}

func writeShowTable(out *strings.Builder, rows []textRow, options textOptions) bool {
	header := textRow{{{"REPO", textMuted}}, {{"WORKTREE", textMuted}}, {{"REF", textMuted}}, {{"STATUS", textMuted}}}
	dash := "-"
	if options.color {
		dash = "—"
	}
	placeholder := textCell{{dash, textMuted}}
	// Keep the missing-worktree rows intact for the stacked layout.
	tableRows := make([]textRow, len(rows))
	for i, row := range rows {
		if len(row[1]) == 0 {
			row = textRow{row[0], placeholder, placeholder, row[3]}
		}
		tableRows[i] = row
	}
	return writeTextTable(out, header, tableRows, options)
}

func writeShowStacked(out *strings.Builder, rows []textRow, options textOptions) {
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
			textCell{{separator, textMuted}}.write(out, options.color)
		}
		row[3].write(out, options.color)
		out.WriteByte('\n')
	}
}
