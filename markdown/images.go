package markdown

import (
	"io"
	"strings"

	"github.com/yuin/goldmark/v2/ast"
	"github.com/yuin/goldmark/v2/renderer"
	"github.com/yuin/goldmark/v2/renderer/html"
	"github.com/yuin/goldmark/v2/util"
)

func getImageAltText(source []byte, img *ast.Image) string {
	b := strings.Builder{}
	for c := img.FirstChild(); c != nil; c = c.NextSibling() {
		if textNode, ok := c.(*ast.Text); ok {
			_, _ = b.Write(textNode.Value.Bytes(source))
		}
	}
	return b.String()
}

type imageRenderer struct {
	attachmentProvider func(source string) (contentID string, err error)
}

func (i *imageRenderer) renderImage(writer io.Writer, source []byte, node ast.Node, entering bool, rc renderer.Context) (ast.WalkStatus, error) {
	if !entering {
		return ast.WalkContinue, nil
	}
	w := html.ContextHTMLWriter(rc)
	n := node.(*ast.Image)
	_, _ = w.WriteString("<img src=\"cid:")

	contentID, err := i.attachmentProvider(n.Destination.Value(source))
	if err != nil {
		return ast.WalkSkipChildren, err
	}
	_, _ = w.WriteString(contentID)

	// TODO: use getImageAltText instead of this
	if n.FirstChild() != nil {
		fc, ok := n.FirstChild().(*ast.Text)
		if ok {
			_, _ = w.WriteString(`" alt="`)
			_, _ = w.Write(util.EscapeHTML(fc.Value.Bytes(source)))
		}
	}
	_ = w.WriteByte('"')

	if !n.Title.IsEmpty() {
		_, _ = w.WriteString(` title="`)
		_, _ = w.Write(util.EscapeHTML(n.Title.Bytes(source)))
		// r.Writer.Write(w, n.Title)
		_ = w.WriteByte('"')
	}
	if n.Attributes() != nil {
		html.RenderAttributes(w, source, n, html.ImageAttributeFilter, rc)
	}
	_, _ = w.WriteString(" />")
	return ast.WalkSkipChildren, nil
}
