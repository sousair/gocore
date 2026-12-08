package telegram

import (
	"strconv"
	"strings"

	"github.com/yuin/goldmark"
	"github.com/yuin/goldmark/ast"
	extast "github.com/yuin/goldmark/extension"
	extastnode "github.com/yuin/goldmark/extension/ast"
	"github.com/yuin/goldmark/text"
)

// newMarkdown builds a parser per call; construction costs microseconds, so
// nothing is cached.
func newMarkdown() goldmark.Markdown {
	return goldmark.New(goldmark.WithExtensions(extast.Strikethrough, extast.Table))
}

// attrEscaper escapes the characters unsafe inside a double-quoted HTML
// attribute value: Escape's three plus the quote that would otherwise close it.
var attrEscaper = strings.NewReplacer("&", "&amp;", "<", "&lt;", ">", "&gt;", `"`, "&quot;")

// escapeAttr makes dynamic text safe to interpolate into a double-quoted HTML
// attribute (e.g. href). Unlike Escape, it also escapes '"'.
func escapeAttr(s string) string { return attrEscaper.Replace(s) }

// HTML converts LLM/markdown prose into Telegram-safe HTML. It emits only the
// tags Telegram's HTML parser accepts and escapes every text node; unsupported
// blocks degrade to text (headings→bold, bullets→"• ", ordered lists keep their
// number, images are dropped). Nested list items sit on their own line, indented
// two spaces per level. A table becomes one line per body row, "<b>first</b> · cell
// · cell" (header dropped, empty cells skipped; a header-only table keeps its
// header cells). Top-level blocks are separated by exactly one blank line.
func HTML(src string) string {
	source := []byte(src)
	root := newMarkdown().Parser().Parse(text.NewReader(source))
	var b strings.Builder
	renderDocument(&b, root, source)
	return b.String()
}

// renderDocument renders each top-level block on its own and joins the
// non-empty results with one blank line.
func renderDocument(b *strings.Builder, doc ast.Node, src []byte) {
	var blocks []string
	for c := doc.FirstChild(); c != nil; c = c.NextSibling() {
		var block strings.Builder
		renderNode(&block, c, src, listCtx{})
		if rendered := strings.TrimRight(block.String(), "\n"); rendered != "" {
			blocks = append(blocks, rendered)
		}
	}
	b.WriteString(strings.Join(blocks, "\n\n"))
}

// listCtx threads the enclosing list's ordering into item rendering.
type listCtx struct {
	ordered bool
	index   int
	depth   int
}

func renderChildren(b *strings.Builder, n ast.Node, src []byte, lc listCtx) {
	for c := n.FirstChild(); c != nil; c = c.NextSibling() {
		renderNode(b, c, src, lc)
	}
}

func renderNode(b *strings.Builder, n ast.Node, src []byte, lc listCtx) {
	switch node := n.(type) {
	case *extastnode.Table:
		renderTable(b, node, src)
	case *ast.Paragraph:
		renderChildren(b, n, src, lc)
		b.WriteString("\n")
	case *ast.TextBlock:
		renderChildren(b, n, src, lc)
	case *ast.Heading:
		b.WriteString("<b>")
		renderChildren(b, n, src, lc)
		b.WriteString("</b>\n")
	case *ast.Text:
		b.WriteString(Escape(string(node.Segment.Value(src))))
		if node.SoftLineBreak() || node.HardLineBreak() {
			b.WriteString("\n")
		}
	case *ast.String:
		b.WriteString(Escape(string(node.Value)))
	case *ast.Emphasis:
		renderEmphasis(b, node, n, src, lc)
	case *extastnode.Strikethrough:
		b.WriteString("<s>")
		renderChildren(b, n, src, lc)
		b.WriteString("</s>")
	case *ast.CodeSpan:
		b.WriteString("<code>")
		b.WriteString(Escape(inlineText(n, src)))
		b.WriteString("</code>")
	case *ast.FencedCodeBlock, *ast.CodeBlock:
		b.WriteString("<pre>")
		writeLines(b, node.Lines(), src)
		b.WriteString("</pre>\n")
	case *ast.Link:
		renderLink(b, node, src, lc)
	case *ast.AutoLink:
		renderAutoLink(b, node, src)
	case *ast.Image:
		renderChildren(b, n, src, lc)
	case *ast.List:
		renderList(b, node, src, lc.depth)
	case *ast.ListItem:
		renderListItem(b, n, src, lc)
	case *ast.Blockquote:
		b.WriteString("<blockquote>")
		renderChildren(b, n, src, lc)
		trimTrailingNewline(b)
		b.WriteString("</blockquote>\n")
	case *ast.ThematicBreak:
		b.WriteString("\n")
	case *ast.RawHTML:
		writeLines(b, node.Segments, src)
	case *ast.HTMLBlock:
		renderHTMLBlock(b, node, src)
	default:
		renderChildren(b, n, src, lc)
	}
}

// inlineText collects the literal text content of n's children, escaping
// nothing itself — callers escape the result. Unlike relying on *ast.Text
// alone, it recurses through any child kind so no inline content (e.g. a
// *ast.String, or nested inlines) is silently dropped.
func inlineText(n ast.Node, src []byte) string {
	var b strings.Builder
	for c := n.FirstChild(); c != nil; c = c.NextSibling() {
		switch t := c.(type) {
		case *ast.Text:
			b.WriteString(string(t.Segment.Value(src)))
		case *ast.String:
			b.WriteString(string(t.Value))
		default:
			b.WriteString(inlineText(c, src))
		}
	}
	return b.String()
}

func renderLink(b *strings.Builder, node *ast.Link, src []byte, lc listCtx) {
	b.WriteString(`<a href="`)
	b.WriteString(escapeAttr(string(node.Destination)))
	b.WriteString(`">`)
	renderChildren(b, node, src, lc)
	b.WriteString("</a>")
}

func renderAutoLink(b *strings.Builder, node *ast.AutoLink, src []byte) {
	url := string(node.URL(src))
	b.WriteString(`<a href="`)
	b.WriteString(escapeAttr(url))
	b.WriteString(`">`)
	b.WriteString(Escape(url))
	b.WriteString("</a>")
}

func renderHTMLBlock(b *strings.Builder, node *ast.HTMLBlock, src []byte) {
	writeLines(b, node.Lines(), src)
	if node.HasClosure() {
		b.WriteString(Escape(string(node.ClosureLine.Value(src))))
	}
	b.WriteString("\n")
}

func renderEmphasis(b *strings.Builder, node *ast.Emphasis, n ast.Node, src []byte, lc listCtx) {
	tag := "i"
	if node.Level == 2 {
		tag = "b"
	}
	b.WriteString("<" + tag + ">")
	renderChildren(b, n, src, lc)
	b.WriteString("</" + tag + ">")
}

func renderList(b *strings.Builder, node *ast.List, src []byte, depth int) {
	i := node.Start
	for c := node.FirstChild(); c != nil; c = c.NextSibling() {
		renderNode(b, c, src, listCtx{ordered: node.IsOrdered(), index: i, depth: depth})
		i++
	}
}

// renderListItem writes the marker, then each child block. The first block
// continues the marker line; every later block starts on its own line. Blocks
// other than nested lists (which indent themselves) are indented one level
// deeper than the item so they align under its text.
func renderListItem(b *strings.Builder, n ast.Node, src []byte, lc listCtx) {
	b.WriteString(strings.Repeat("  ", lc.depth))
	if lc.ordered {
		b.WriteString(strconv.Itoa(lc.index))
		b.WriteString(".")
	} else {
		b.WriteString("•")
	}
	childIndent := strings.Repeat("  ", lc.depth+1)
	for child := n.FirstChild(); child != nil; child = child.NextSibling() {
		_, nested := child.(*ast.List)
		var rendered strings.Builder
		if nested {
			renderNode(&rendered, child, src, listCtx{depth: lc.depth + 1})
		} else {
			renderNode(&rendered, child, src, lc)
		}
		block := strings.TrimRight(rendered.String(), "\n")
		switch {
		case child == n.FirstChild() && !nested:
			b.WriteString(" ")
			b.WriteString(block)
		case nested:
			b.WriteString("\n")
			b.WriteString(block)
		default:
			b.WriteString("\n")
			b.WriteString(indentLines(block, childIndent))
		}
	}
	endLine(b)
}

// indentLines prefixes every non-empty line of block with indent.
func indentLines(block, indent string) string {
	lines := strings.Split(block, "\n")
	for i, line := range lines {
		if line != "" {
			lines[i] = indent + line
		}
	}
	return strings.Join(lines, "\n")
}

// endLine terminates the current line unless it is already terminated.
func endLine(b *strings.Builder) {
	if s := b.String(); s == "" || s[len(s)-1] != '\n' {
		b.WriteString("\n")
	}
}

func writeLines(b *strings.Builder, lines *text.Segments, src []byte) {
	for i := 0; i < lines.Len(); i++ {
		seg := lines.At(i)
		b.WriteString(Escape(string(seg.Value(src))))
	}
}

func trimTrailingNewline(b *strings.Builder) {
	s := b.String()
	if strings.HasSuffix(s, "\n") {
		b.Reset()
		b.WriteString(s[:len(s)-1])
	}
}
