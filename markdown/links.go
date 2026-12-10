package markdown

import (
	"bytes"
	"io"
	"path"

	"github.com/dkotik/mdsend/media"
	"github.com/yuin/goldmark/v2/ast"
	"github.com/yuin/goldmark/v2/parser"
	"github.com/yuin/goldmark/v2/util"
)

var attachmentsSniffer = parser.New(
	parser.WithDefaultParsers(false),
	parser.WithBlockParsers(
		// util.Prioritized(parser.NewSetextHeadingParser(), 100),
		// util.Prioritized(parser.NewThematicBreakParser(), 200),
		util.Prioritized[parser.BlockParser](parser.NewListParser(), 300),
		util.Prioritized[parser.BlockParser](parser.NewListItemParser(), 400),
		util.Prioritized[parser.BlockParser](parser.NewCodeBlockParser(), 500),
		// util.Prioritized(parser.NewATXHeadingParser(), 600),
		util.Prioritized[parser.BlockParser](parser.NewFencedCodeBlockParser(), 700),
		// util.Prioritized(parser.NewBlockquoteParser(), 800),
		// util.Prioritized(parser.NewHTMLBlockParser(), 900),
		util.Prioritized[parser.BlockParser](parser.NewParagraphParser(), 1000),
	),
	parser.WithInlineParsers(
		util.Prioritized[parser.InlineParser](parser.NewCodeSpanParser(), 100),
		util.Prioritized[parser.InlineParser](parser.NewLinkParser(), 200),
		util.Prioritized[parser.InlineParser](parser.NewAutoLinkParser(), 300),
		util.Prioritized[parser.InlineParser](parser.NewRawHTMLParser(), 400),
		// util.Prioritized(parser.NewEmphasisParser(), 500),
	),
	parser.WithParagraphTransformers(
		// seems to be essential
		util.Prioritized[parser.ParagraphTransformer](parser.LinkReferenceParagraphTransformer, 100),
	),
)

type Link struct {
	Name        string
	Destination string
	// Position    int
}

// TODO: deprecate and remove - all inlining algorythm
func collectLinks(source []byte) (result []Link) {
	pc := parser.NewContext()
	ast.Walk(
		attachmentsSniffer.Parse(
			source,
			parser.WithContext(pc),
		),
		ast.Walker(func(n ast.Node, entering bool) (ast.WalkStatus, error) {
			if entering {
				switch n := n.(type) {
				// case *ast.Link:
				// 	if n.Reference != nil {
				// 		return ast.WalkContinue, nil
				// 	}
				// 	// index := n.Pos() + 3
				// 	// if n.FirstChild() != nil {
				// 	// 	index += len(n.FirstChild().(*ast.Text).Value(source))
				// 	// }
				// 	result = append(result, Link{
				// 		Name:        string(n.Title),
				// 		Destination: string(n.Destination),
				// 		// Position:    index,
				// 	})
				// 	// if n.NextSibling() != nil {
				// 	// 	result[len(result)-1].Position = n.NextSibling().Pos() + 1
				// 	// }
				case *ast.Image:
					link := Link{
						Name:        string(bytes.TrimSpace(n.Title.Bytes(source))),
						Destination: n.Destination.Value(source),
						// Position:    index,
					}
					// if n.Reference != nil {
					// 	link := Link{
					// 		Name:        string(bytes.TrimSpace(n.Reference.Value)),
					// 		Destination: string(n.Destination),
					// 		// Position:    index,
					// 	}
					// 	if link.Name == "" {
					// 		link.Name = string(bytes.TrimSpace(n.Title))
					// 	}
					// 	result = append(result, link)
					// 	return ast.WalkContinue, nil
					// }
					// index := n.Pos() + 4
					// if n.FirstChild() != nil {
					// 	index += len(n.FirstChild().(*ast.Text).Value(source))
					// }

					if link.Name == "" {
						link.Name = string(bytes.TrimSpace(n.Title.Bytes(source)))
					}
					if link.Name == "" {
						text, ok := n.FirstChild().(*ast.Text)
						if ok {
							link.Name = string(bytes.TrimSpace(text.Value.Bytes(source)))
						}
					}
					result = append(result, link)
					// case *ast.LinkReferenceDefinition:
					// 	// index := n.Pos() + 3
					// 	// if n.FirstChild() != nil {
					// 	// 	index += len(n.FirstChild().(*ast.Text).Value(source))
					// 	// }
					// 	result = append(result, Link{
					// 		Name:        string(n.Title),
					// 		Destination: string(n.Destination),
					// 		// Position:    n.Pos() + 3 + len(n.Label),
					// 	})
				}
			}
			return ast.WalkContinue, nil
		}),
	)
	return result
}

func CopyWithRelativePathPrefix(
	w io.Writer,
	source []byte,
	relativePathPrefix string,
) (err error) {
	written := 0
	err = ast.Walk(
		attachmentsSniffer.Parse(
			source,
		),
		ast.Walker(func(n ast.Node, entering bool) (_ ast.WalkStatus, err error) {
			if entering {
				switch n := n.(type) {
				case *ast.Link:
					if n.Reference != nil {
						return ast.WalkContinue, nil
					}
					p := bytes.TrimSpace(n.Destination.Bytes(source))
					if !media.IsPathLocalBytes(p) {
						return ast.WalkContinue, nil
					}
					index := n.Destination.Index().Start
					if _, err = w.Write(source[written:index]); err != nil {
						return ast.WalkStop, err
					}
					if _, err = w.Write([]byte(path.Join(
						relativePathPrefix,
						string(p),
					))); err != nil {
						return ast.WalkStop, err
					}
					written = n.Destination.Index().Stop
				case *ast.Image:
					if n.Reference != nil {
						return ast.WalkContinue, nil
					}
					p := bytes.TrimSpace(n.Destination.Bytes(source))
					if !media.IsPathLocalBytes(p) {
						return ast.WalkContinue, nil
					}
					index := n.Destination.Index().Start
					if _, err = w.Write(source[written:index]); err != nil {
						return ast.WalkStop, err
					}
					if _, err = w.Write([]byte(path.Join(
						relativePathPrefix,
						string(p),
					))); err != nil {
						return ast.WalkStop, err
					}
					written = n.Destination.Index().Stop
				case *ast.LinkReferenceDefinition:
					p := bytes.TrimSpace(n.Destination.Bytes(source))
					if !media.IsPathLocalBytes(p) {
						return ast.WalkContinue, nil
					}
					index := n.Destination.Index().Start
					if _, err = w.Write(source[written:index]); err != nil {
						return ast.WalkStop, err
					}
					if _, err = w.Write([]byte(path.Join(
						relativePathPrefix,
						string(p),
					))); err != nil {
						return ast.WalkStop, err
					}
					written = n.Destination.Index().Stop
				}
			}
			return ast.WalkContinue, nil
		}),
	)
	if err != nil {
		return err
	}
	_, err = w.Write(source[written:])
	return err
}
