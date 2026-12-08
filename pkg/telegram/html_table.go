package telegram

import (
	"strings"

	"github.com/yuin/goldmark/ast"
	extastnode "github.com/yuin/goldmark/extension/ast"
)

const tableCellSeparator = " · "

// renderTable drops the header and writes one line per body row: first cell
// bold, then the non-empty remaining cells. A header-only table writes its
// header cells as a single plain line so nothing is lost.
func renderTable(b *strings.Builder, table *extastnode.Table, src []byte) {
	var header ast.Node
	wroteBody := false
	for c := table.FirstChild(); c != nil; c = c.NextSibling() {
		if _, isHeader := c.(*extastnode.TableHeader); isHeader {
			header = c
			continue
		}
		if writeTableLine(b, boldFirstCell(renderCells(c, src))) {
			wroteBody = true
		}
	}
	if !wroteBody && header != nil {
		writeTableLine(b, renderCells(header, src))
	}
}

// renderCells renders each cell of a row to inline HTML, in order.
func renderCells(row ast.Node, src []byte) []string {
	var cells []string
	for c := row.FirstChild(); c != nil; c = c.NextSibling() {
		var cell strings.Builder
		renderChildren(&cell, c, src, listCtx{})
		cells = append(cells, strings.TrimSpace(cell.String()))
	}
	return cells
}

// boldFirstCell wraps a non-empty first cell in <b>.
func boldFirstCell(cells []string) []string {
	if len(cells) > 0 && cells[0] != "" {
		cells[0] = "<b>" + cells[0] + "</b>"
	}
	return cells
}

// writeTableLine joins the non-empty cells into one line and reports whether
// it wrote anything.
func writeTableLine(b *strings.Builder, cells []string) bool {
	var parts []string
	for _, cell := range cells {
		if cell != "" {
			parts = append(parts, cell)
		}
	}
	if len(parts) == 0 {
		return false
	}
	b.WriteString(strings.Join(parts, tableCellSeparator))
	b.WriteString("\n")
	return true
}
