package markdown

import (
	"io"

	"github.com/yuin/goldmark/v2/ast"
	"github.com/yuin/goldmark/v2/parser"
	"github.com/yuin/goldmark/v2/renderer"
	"github.com/yuin/goldmark/v2/renderer/html"
	"github.com/yuin/goldmark/v2/text"
)

var KindActionButton = ast.NewNodeKind("ActionButton")

type ActionButtonNode struct {
	ast.BaseBlock
	Link ast.Link
}

func (n *ActionButtonNode) Kind() ast.NodeKind {
	return KindActionButton
}

func (n *ActionButtonNode) Dump(source []byte) *ast.NodeDump {
	return ast.NewNodeDump(n, map[string]any{"value": "<nil>"})
}

type ActionButtonInjector struct{}

func (g *ActionButtonInjector) Transform(node *ast.Document, reader text.Reader, pc parser.Context) {
	type actionReplacement struct {
		Paragraph *ast.Paragraph
		Action    *ActionButtonNode
	}

	replacements := make([]actionReplacement, 0)
	for n := node.FirstChild(); n != nil; n = n.NextSibling() {
		p, ok := n.(*ast.Paragraph)
		if !ok || p.ChildCount() != 1 {
			continue
		}
		link, ok := p.FirstChild().(*ast.Link)
		if !ok || link == nil {
			continue
		}
		action := &ActionButtonNode{
			BaseBlock: ast.BaseBlock{},
			Link:      *link,
		}
		action.Init(action)
		action.SetPos(p.Pos())
		action.SetBlankPreviousLines(p.HasBlankPreviousLines())
		// moveAllSiblingsTo(action, p)
		moveAllChildrenTo(action, p)
		replacements = append(replacements, actionReplacement{
			Paragraph: p,
			Action:    action,
		})
	}

	for _, replacement := range replacements {
		parent := replacement.Paragraph.Parent()
		parent.ReplaceChild(
			replacement.Paragraph,
			replacement.Action,
		)
	}
	return
}

func (g *ActionButtonInjector) renderActioButtonNodeHTML(writer io.Writer, source []byte, node ast.Node, entering bool, rc renderer.Context) (ast.WalkStatus, error) {
	w := html.ContextHTMLWriter(rc)
	n := node.(*ActionButtonNode)
	if entering {
		_, _ = w.WriteString(`
		<table border="0" cellspacing="0" cellpadding="0">
			<tr>
        <td align="center">`)
		_, _ = w.WriteString(`
		<table border="0" cellspacing="0" cellpadding="0">
      <tr>
          <td align="center"`)
		if n.Attributes() != nil {
			html.RenderAttributes(w, source, n, html.LinkAttributeFilter, rc)
		}
		_, _ = w.WriteString(`>`)
	} else {
		_, _ = w.WriteString(`</td></tr></table></td></tr></table>`)
	}
	return ast.WalkContinue, nil
}
