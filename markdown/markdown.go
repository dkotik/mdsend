package markdown

import (
	"bytes"
	"io"
	"strings"

	"github.com/yuin/goldmark/v2/ast"
	"github.com/yuin/goldmark/v2/extension"
	"github.com/yuin/goldmark/v2/parser"
	"github.com/yuin/goldmark/v2/renderer"
	"github.com/yuin/goldmark/v2/renderer/html"
	"github.com/yuin/goldmark/v2/text"
)

func NewRendererHTML() renderer.Renderer[io.Writer] {
	return html.New(
		html.WithExtensions(
			extension.NewTaskListItemHTMLRenderer(),
			extension.NewTableHTMLRenderer(),
			extension.NewDefinitionListHTMLRenderer(),
		),
		html.WithNodeRenderer(KindActionButton, html.NodeRendererFunc((&ActionButtonInjector{}).renderActioButtonNodeHTML)),
		html.WithNodeRendererDecorator(ast.KindText, preserveTypographicEntities),
	)
}

// V1 emitted the typographer's generated entities verbatim, not as Unicode.
// Only allow its known, owned substitutions through the raw HTML writer.
func preserveTypographicEntities(next html.NodeRenderer) html.NodeRenderer {
	return html.NodeRendererFunc(func(w io.Writer, source []byte, node ast.Node, entering bool, rc renderer.Context) (ast.WalkStatus, error) {
		n := node.(*ast.Text)
		if n.Value.IsOwned() && !n.SoftLineBreak() && !n.HardLineBreak() {
			switch raw := n.Value.Str(source); raw {
			case "&lsquo;", "&rsquo;", "&ldquo;", "&rdquo;", "&ndash;", "&mdash;", "&hellip;", "&laquo;", "&raquo;":
				if entering {
					_, err := io.WriteString(html.ContextHTMLWriter(rc), raw)
					return ast.WalkContinue, err
				}
				return ast.WalkContinue, nil
			}
		}
		return next.Render(w, source, node, entering, rc)
	})
}

func GetFirstHeadingText(source []byte) (result string) {
	_ = ast.Walk(
		parser.New().Parse(source),
		ast.Walker(func(n ast.Node, entering bool) (ast.WalkStatus, error) {
			if entering && n.Kind() == ast.KindHeading {
				result = string(bytes.TrimSpace(
					text.NewLines(n.(ast.BlockNode).Source()).Bytes(source),
				))
				return ast.WalkStop, nil
			}
			return ast.WalkContinue, nil
		}),
	)
	return result
}

func moveAllChildrenTo(target, source ast.Node) {
	// 1. Collect all children
	var children []ast.Node
	for child := source.FirstChild(); child != nil; child = child.NextSibling() {
		children = append(children, child)
	}

	// 2. Remove from source
	source.RemoveChildren()

	// 3. Append to target and update parent
	for _, child := range children {
		child.SetParent(target)
		target.AppendChild(child)
	}
}

func moveAllSiblingsTo(target, source ast.Node) {
	// 1. Collect all siblings in a slice so we can safely modify them
	var siblings []ast.Node
	for current := source.NextSibling(); current != nil; current = current.NextSibling() {
		siblings = append(siblings, current)
	}

	// 2. Remove each sibling from its current parent and add it to the new target
	for _, sibling := range siblings {
		sibling.Parent().RemoveChild(sibling)
		target.AppendChild(sibling)
	}
}

func getListDepth(n ast.Node) int {
	depth := 0
	for p := n.Parent(); p != nil; p = p.Parent() {
		if p.Kind() == ast.KindList {
			depth++
		}
	}
	return depth - 1
}

var escaper = strings.NewReplacer(
	`\`, `\\`,
	`*`, `\*`,
	`_`, `\_`,
	`#`, `\#`,
	`[`, `\[`,
	`]`, `\]`,
	`(`, `\(`,
	`)`, `\)`,
	"`", `\`+"`"+``, // Escapes backticks safely
)

func Escape(input string) string {
	// Define the characters that need escaping in Markdown syntax
	return escaper.Replace(input)
}
