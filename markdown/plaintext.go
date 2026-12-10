package markdown

import (
	"bytes"
	"io"

	"github.com/yuin/goldmark/v2/ast"
	"github.com/yuin/goldmark/v2/renderer"
	"github.com/yuin/goldmark/v2/renderer/html"
	"github.com/yuin/goldmark/v2/util"
)

// plaintextRenderer renders markdown nodes to plain text without any HTML or HTML comments.
type plaintextRenderer struct {
	renderer.Renderer[io.Writer]
}

func (p *plaintextRenderer) Render(w io.Writer, source []byte, node ast.Node, opts ...renderer.RenderOption) error {
	buffer := util.NewErrorBufWriter(w)
	if err := p.Renderer.Render(buffer, source, node, opts...); err != nil {
		return err
	}
	return buffer.Flush()
}

func (p *plaintextRenderer) RenderStringSource(w io.Writer, source string, node ast.Node, opts ...renderer.RenderOption) error {
	return p.Render(w, []byte(source), node, opts...)
}

func (p *plaintextRenderer) renderDocument(w io.Writer, source []byte, node ast.Node, entering bool, rc renderer.Context) (ast.WalkStatus, error) {
	// For documents, we just continue traversing children
	return ast.WalkContinue, nil
}

func (p *plaintextRenderer) renderBlockquote(w io.Writer, source []byte, node ast.Node, entering bool, rc renderer.Context) (ast.WalkStatus, error) {
	if entering {
		// Blockquotes are rendered with indentation
		_, _ = io.WriteString(w, "> ")
	}
	return ast.WalkContinue, nil
}

func (p *plaintextRenderer) renderHeading(w io.Writer, source []byte, node ast.Node, entering bool, rc renderer.Context) (ast.WalkStatus, error) {
	h := node.(*ast.Heading)
	if entering {
		// Add newline before heading if not at start
		_, _ = w.Write([]byte{'\n'})
		// Render heading level with # symbols
		switch h.Level {
		case 1, 2:
		default:
			for i := 0; i < h.Level; i++ {
				_, _ = w.Write([]byte{'#'})
			}
			_, _ = io.WriteString(w, " ")
		}
	} else {
		switch h.Level {
		case 1:
			_, _ = io.WriteString(w, "\n")
			lineLength := 40
			_ = ast.Walk(node.FirstChild(), func(n ast.Node, entering bool) (ast.WalkStatus, error) {
				text, ok := n.(*ast.Text)
				if ok {
					lineLength = max(len(text.Value.Bytes(source)), 5)
					return ast.WalkStop, nil
				}
				return ast.WalkContinue, nil
			})
			for i := 0; i < lineLength; i++ {
				_, _ = w.Write([]byte{'='})
			}
		case 2:
			_, _ = io.WriteString(w, "\n")
			lineLength := 40
			_ = ast.Walk(node.FirstChild(), func(n ast.Node, entering bool) (ast.WalkStatus, error) {
				text, ok := n.(*ast.Text)
				if ok {
					lineLength = max(len(text.Value.Bytes(source)), 5)
					return ast.WalkStop, nil
				}
				return ast.WalkContinue, nil
			})
			for i := 0; i < lineLength; i++ {
				_, _ = w.Write([]byte{'-'})
			}
		}
		_, _ = io.WriteString(w, "\n\n")
	}
	return ast.WalkContinue, nil
}

func (p *plaintextRenderer) renderList(w io.Writer, source []byte, node ast.Node, entering bool, rc renderer.Context) (ast.WalkStatus, error) {
	if entering {
		_, _ = w.Write([]byte{'\n'})
	} else {
		_, _ = w.Write([]byte{'\n'})
	}
	return ast.WalkContinue, nil
}

func (p *plaintextRenderer) renderListItem(w io.Writer, source []byte, node ast.Node, entering bool, rc renderer.Context) (ast.WalkStatus, error) {
	if entering {
		// Determine if this is part of an ordered or unordered list
		parent := node.Parent()
		if l, ok := parent.(*ast.List); ok {
			if l.IsOrdered() {
				// Simple numbering (doesn't track actual list number, just uses index)
				var index int
				for child := parent.FirstChild(); child != nil; child = child.NextSibling() {
					index++
					if child == node {
						break
					}
				}
				// Calculate indentation based on the list's nesting level
				depth := getListDepth(node)
				indentation := bytes.Repeat([]byte("   "), depth)

				// Write the indentation and a plain text marker
				w.Write(indentation)
				_, _ = io.WriteString(w, itoa(index))
				_, _ = io.WriteString(w, ". ")
			} else {
				_, _ = io.WriteString(w, "- ")
			}
		}
	} else {
		_, _ = w.Write([]byte{'\n'})
	}
	return ast.WalkContinue, nil
}

func (p *plaintextRenderer) renderParagraph(w io.Writer, source []byte, node ast.Node, entering bool, rc renderer.Context) (ast.WalkStatus, error) {
	if !entering {
		if html.IsInTightBlock(node) {
			if node.NextSibling() != nil && node.FirstChild() != nil {
				_, _ = io.WriteString(w, "\n")
			}
		} else {
			_, _ = io.WriteString(w, "\n\n")
		}
	}
	return ast.WalkContinue, nil
}

func (p *plaintextRenderer) renderText(w io.Writer, source []byte, node ast.Node, entering bool, rc renderer.Context) (ast.WalkStatus, error) {
	if entering {
		t := node.(*ast.Text)
		// V1 represented typographic substitutions as String nodes, which
		// this renderer omitted. Keep that plain-text behavior unchanged.
		if t.Value.IsOwned() {
			switch t.Value.Str(source) {
			case "&lsquo;", "&rsquo;", "&ldquo;", "&rdquo;", "&ndash;", "&mdash;", "&hellip;", "&laquo;", "&raquo;":
				return ast.WalkContinue, nil
			}
		}
		_, _ = w.Write(t.Value.Bytes(source))
	}
	return ast.WalkContinue, nil
}

func (p *plaintextRenderer) renderCodeBlock(w io.Writer, source []byte, node ast.Node, entering bool, rc renderer.Context) (ast.WalkStatus, error) {
	if entering {
		_, _ = io.WriteString(w, "\n")
		_, _ = node.(*ast.CodeBlock).Value.WriteTo(w, source)
		_, _ = io.WriteString(w, "\n")
	}
	return ast.WalkSkipChildren, nil
}

func (p *plaintextRenderer) renderCodeSpan(w io.Writer, source []byte, node ast.Node, entering bool, rc renderer.Context) (ast.WalkStatus, error) {
	if entering {
		cs := node.(*ast.CodeSpan)
		_, _ = w.Write([]byte{'`'})
		_, _ = cs.Value.WriteTo(w, source)
		_, _ = w.Write([]byte{'`'})
	}
	return ast.WalkSkipChildren, nil
}

func (p *plaintextRenderer) renderEmphasis(w io.Writer, source []byte, node ast.Node, entering bool, rc renderer.Context) (ast.WalkStatus, error) {
	strong := node.Kind() == ast.KindStrong
	if entering {
		if !strong {
			_, _ = w.Write([]byte{'*'})
		} else if strong {
			_, _ = io.WriteString(w, "**")
		}
	} else {
		if !strong {
			_, _ = w.Write([]byte{'*'})
		} else if strong {
			_, _ = io.WriteString(w, "**")
		}
	}
	return ast.WalkContinue, nil
}

func (p *plaintextRenderer) renderLink(w io.Writer, source []byte, node ast.Node, entering bool, rc renderer.Context) (ast.WalkStatus, error) {
	if entering {
		_, _ = io.WriteString(w, "🔗 ")
	} else {
		l := node.(*ast.Link)
		_, _ = io.WriteString(w, "<")
		_, _ = l.Destination.WriteTo(w, source)
		_, _ = w.Write([]byte{'>'})
		if !l.Title.IsEmpty() {
			_, _ = w.Write([]byte{' '})
			_, _ = w.Write([]byte{'('})
			_, _ = l.Title.WriteTo(w, source)
			_, _ = w.Write([]byte{')'})
		}
	}
	return ast.WalkContinue, nil
}

func (p *plaintextRenderer) renderAction(w io.Writer, source []byte, node ast.Node, entering bool, rc renderer.Context) (ast.WalkStatus, error) {
	if entering {
		_, _ = io.WriteString(w, " 👉 ")
	} else {
		l := node.(*ActionButtonNode)
		_, _ = io.WriteString(w, ": <")
		_, _ = l.Link.Destination.WriteTo(w, source)
		_, _ = w.Write([]byte{'>'})
		if !l.Link.Title.IsEmpty() {
			_, _ = w.Write([]byte{' '})
			_, _ = w.Write([]byte{'('})
			_, _ = l.Link.Title.WriteTo(w, source)
			_, _ = w.Write([]byte{')'})
		}
		_, _ = io.WriteString(w, "\n")
	}
	return ast.WalkContinue, nil
}

func (p *plaintextRenderer) renderImage(w io.Writer, source []byte, node ast.Node, entering bool, rc renderer.Context) (ast.WalkStatus, error) {
	if entering {
		_, _ = io.WriteString(w, "🖼 ")
	} else {
		l := node.(*ast.Image)
		_, _ = io.WriteString(w, ": <")
		_, _ = l.Destination.WriteTo(w, source)
		_, _ = w.Write([]byte{'>'})
		if !l.Title.IsEmpty() {
			_, _ = w.Write([]byte{' '})
			_, _ = w.Write([]byte{'('})
			_, _ = l.Title.WriteTo(w, source)
			_, _ = w.Write([]byte{')'})
		}
		_, _ = io.WriteString(w, "\n")
	}
	return ast.WalkContinue, nil
}

func (p *plaintextRenderer) renderAutoLink(w io.Writer, source []byte, node ast.Node, entering bool, rc renderer.Context) (ast.WalkStatus, error) {
	if entering {
		al := node.(*ast.AutoLink)
		_, _ = al.Destination.WriteTo(w, source)
	}
	return ast.WalkContinue, nil
}

func (p *plaintextRenderer) renderThematicBreak(w io.Writer, source []byte, node ast.Node, entering bool, rc renderer.Context) (ast.WalkStatus, error) {
	if entering {
		_, _ = io.WriteString(w, "\n---\n")
	}
	return ast.WalkSkipChildren, nil
}

func (p *plaintextRenderer) renderHTMLBlock(w io.Writer, source []byte, node ast.Node, entering bool, rc renderer.Context) (ast.WalkStatus, error) {
	// Skip HTML blocks entirely
	return ast.WalkSkipChildren, nil
}

func (p *plaintextRenderer) renderRawHTML(w io.Writer, source []byte, node ast.Node, entering bool, rc renderer.Context) (ast.WalkStatus, error) {
	// Skip raw HTML entirely
	return ast.WalkSkipChildren, nil
}

// itoa converts an integer to a string.
func itoa(n int) string {
	if n < 10 {
		return string(rune('0' + n))
	}
	var result []byte
	for n > 0 {
		result = append([]byte{byte('0' + n%10)}, result...)
		n /= 10
	}
	return string(result)
}

// NewPlaintextRenderer creates and returns a new PlaintextRenderer instance.
func NewPlaintextRenderer() renderer.Renderer[io.Writer] {
	p := &plaintextRenderer{}
	var builder renderer.HelperBuilder[io.Writer, plaintextRendererConfig]
	p.Renderer = builder.Options(
		renderer.WithNodeRenderers[io.Writer, plaintextRendererConfig](map[ast.NodeKind]renderer.NodeRenderer[io.Writer]{
			ast.KindDocument:      renderer.NodeRendererFunc(p.renderDocument),
			ast.KindBlockquote:    renderer.NodeRendererFunc(p.renderBlockquote),
			ast.KindHeading:       renderer.NodeRendererFunc(p.renderHeading),
			ast.KindList:          renderer.NodeRendererFunc(p.renderList),
			ast.KindListItem:      renderer.NodeRendererFunc(p.renderListItem),
			ast.KindParagraph:     renderer.NodeRendererFunc(p.renderParagraph),
			ast.KindText:          renderer.NodeRendererFunc(p.renderText),
			ast.KindCodeBlock:     renderer.NodeRendererFunc(p.renderCodeBlock),
			ast.KindCodeSpan:      renderer.NodeRendererFunc(p.renderCodeSpan),
			ast.KindEmphasis:      renderer.NodeRendererFunc(p.renderEmphasis),
			ast.KindLink:          renderer.NodeRendererFunc(p.renderLink),
			ast.KindImage:         renderer.NodeRendererFunc(p.renderImage),
			ast.KindAutoLink:      renderer.NodeRendererFunc(p.renderAutoLink),
			KindActionButton:      renderer.NodeRendererFunc(p.renderAction),
			ast.KindThematicBreak: renderer.NodeRendererFunc(p.renderThematicBreak),
			ast.KindHTMLBlock:     renderer.NodeRendererFunc(p.renderHTMLBlock),
			ast.KindRawHTML:       renderer.NodeRendererFunc(p.renderRawHTML),
			ast.KindStrong:        renderer.NodeRendererFunc(p.renderEmphasis),
		}),
	).Build()
	return p
}

type plaintextRendererConfig struct {
	renderer.Config[io.Writer, plaintextRendererConfig]
}
