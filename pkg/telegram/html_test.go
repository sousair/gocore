package telegram

import (
	"strings"
	"testing"

	"github.com/yuin/goldmark/ast"
)

func TestHTML(t *testing.T) {
	cases := []struct{ name, in, want string }{
		{"bold", "**hi**", "<b>hi</b>"},
		{"italic underscore", "_hi_", "<i>hi</i>"},
		{"italic star", "*hi*", "<i>hi</i>"},
		{"strike", "~~hi~~", "<s>hi</s>"},
		{"inline code", "`x`", "<code>x</code>"},
		{"link", "[t](http://e.com)", `<a href="http://e.com">t</a>`},
		{"heading to bold", "# Title", "<b>Title</b>"},
		{"unordered bullet", "- item", "• item"},
		{"ordered keeps number", "1. first\n2. second", "1. first\n2. second"},
		{"escape stray angle", "keep EC < 1.2", "keep EC &lt; 1.2"},
		{"escape ampersand", "AT&T", "AT&amp;T"},
		{"code with angle escaped", "`a<b>`", "<code>a&lt;b&gt;</code>"},
		{"bold inside item keeps number", "1. **Watering:** dry out", "1. <b>Watering:</b> dry out"},
		{"plain paragraph", "just text", "just text"},
		{"autolink", "<http://e.com>", `<a href="http://e.com">http://e.com</a>`},
		{"autolink href attr-escaped, text plain-escaped",
			`<http://e.com/x?a=1&b="y>`,
			`<a href="http://e.com/x?a=1&amp;b=&quot;y">http://e.com/x?a=1&amp;b="y</a>`},
		{"literal html in prose escaped, not emitted", "<div>hi</div>", "&lt;div&gt;hi&lt;/div&gt;"},
		{"fenced code block escaped", "```\na<b>&c\n```\n", "<pre>a&lt;b&gt;&amp;c\n</pre>"},
		{"blockquote", "> quote text\n", "<blockquote>quote text</blockquote>"},
		{"image dropped keeps alt", "![alt](http://img.example/x.png)", "alt"},
		{"link destination quote escaped", `[t](<http://e.com/"y>)`, `<a href="http://e.com/&quot;y">t</a>`},
		{"inline raw html escaped", "before <span>inline</span> after", "before &lt;span&gt;inline&lt;/span&gt; after"},
		{"html block with closure line escaped", "<script>\nvar x = 1;\n</script>\nafter\n",
			"&lt;script&gt;\nvar x = 1;\n&lt;/script&gt;\n\nafter"},
	}
	for _, c := range cases {
		if got := HTML(c.in); got != c.want {
			t.Errorf("%s: HTML(%q) = %q, want %q", c.name, c.in, got, c.want)
		}
	}
}

func TestHTMLTablesListsAndSpacing(t *testing.T) {
	cases := []struct{ name, in, want string }{
		{"table drops header, bolds first cell",
			"| Classe | Valor | % |\n|---|---:|---:|\n| Ações | R$ 4.000,00 | 40% |\n| FIIs | R$ 3.500,00 | 35% |\n",
			"<b>Ações</b> · R$ 4.000,00 · 40%\n<b>FIIs</b> · R$ 3.500,00 · 35%"},
		{"table empty cells skipped, empty first not bolded",
			"| A | B | C |\n|---|---|---|\n| x |  | z |\n|  | y | w |\n",
			"<b>x</b> · z\ny · w"},
		{"table inline rendering and escaping",
			"| A | B |\n|---|---|\n| **k** | `a<b` & [l](http://e.com) |\n",
			`<b><b>k</b></b> · <code>a&lt;b</code> &amp; <a href="http://e.com">l</a>`},
		{"table header only keeps header cells",
			"| A | B |\n|---|---|\n", "A · B"},
		{"nested bullet on own line", "- parent\n  - sub item", "• parent\n  • sub item"},
		{"nested two levels", "- a\n  - b\n    - c", "• a\n  • b\n    • c"},
		{"nested ordered keeps numbers", "1. a\n   1. x\n   2. y\n2. b", "1. a\n  1. x\n  2. y\n2. b"},
		{"loose list with nesting", "- a\n\n  - b\n\n- c", "• a\n  • b\n• c"},
		{"paragraph after nested list", "- a\n  - b\n\nafter", "• a\n  • b\n\nafter"},
		{"blank line between blocks", "# T\n\npara\n\n- i\n- j\n\n```\nc\n```\n\n> q",
			"<b>T</b>\n\npara\n\n• i\n• j\n\n<pre>c\n</pre>\n\n<blockquote>q</blockquote>"},
		{"blank line around table", "para\n\n| A | B |\n|---|---|\n| x | y |\n\nend", "para\n\n<b>x</b> · y\n\nend"},
		{"table inside list item", "- item\n\n  | A | B |\n  |---|---|\n  | x | y |\n  | z | w |\n- next",
			"• item\n  <b>x</b> · y\n  <b>z</b> · w\n• next"},
		{"code block inside list item", "- item\n\n  ```\n  code\n  ```\n- next",
			"• item\n  <pre>code\n  </pre>\n• next"},
		{"continuation blocks indented by depth", "- a\n\n  second para\n\n  - n\n\n  third\n- b",
			"• a\n  second para\n  • n\n  third\n• b"},
		{"item starting with a list has no trailing space", "- - b", "•\n  • b"},
		{"table with only empty body rows falls back to header", "| A | B |\n|---|---|\n|  |  |\n", "A · B"},
		{"table inside blockquote", "> | A | B |\n> |---|---|\n> | x | y |\n", "<blockquote><b>x</b> · y</blockquote>"},
		{"table ragged row", "| A | B | C |\n|---|---|---|\n| x | y |\n", "<b>x</b> · y"},
		{"table cell plain angle escaped", "| A | B |\n|---|---|\n| x | 1 < 2 |\n", "<b>x</b> · 1 &lt; 2"},
		{"never more than one blank line", "a\n\n\n\n---\n\n\nb", "a\n\nb"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := HTML(c.in); got != c.want {
				t.Errorf("HTML(%q) = %q, want %q", c.in, got, c.want)
			}
		})
	}
}

// TestCodeSpanRendersNonTextChildren guards against the CodeSpan renderer
// only handling *ast.Text children. Built directly against the AST since
// goldmark's default parser never itself produces a non-Text CodeSpan child;
// the risk is a future extension (or a manually built tree) doing so.
func TestCodeSpanRendersNonTextChildren(t *testing.T) {
	span := ast.NewCodeSpan()
	span.AppendChild(span, ast.NewString([]byte("a")))
	span.AppendChild(span, ast.NewString([]byte("<b>")))
	var b strings.Builder
	renderNode(&b, span, nil, listCtx{})
	if got, want := b.String(), "<code>a&lt;b&gt;</code>"; got != want {
		t.Fatalf("renderNode(CodeSpan) = %q, want %q", got, want)
	}
}

func TestHTMLBalancedOnScreenshotFixture(t *testing.T) {
	in := "**Before you reset, ensure you address the core issues:**\n\n" +
		"1. **Watering:** Allow the top inch to dry out.\n" +
		"2. **Drainage:** Ensure pots have drainage holes.\n"
	got := HTML(in)
	if want := "<b>Before you reset, ensure you address the core issues:</b>"; !strings.Contains(got, want) {
		t.Errorf("bold header missing:\n%s", got)
	}
	if strings.Contains(got, "**") {
		t.Errorf("literal ** survived:\n%s", got)
	}
	if !strings.Contains(got, "1. <b>Watering:</b>") || !strings.Contains(got, "2. <b>Drainage:</b>") {
		t.Errorf("ordered numbers/bold not preserved:\n%s", got)
	}
}
