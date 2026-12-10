package markdown

import (
	"iter"

	"github.com/yuin/goldmark/v2/ast"
	"github.com/yuin/goldmark/v2/parser"
)

type InlineImage struct {
	Title string
	Alt   string
	// Reference     string
	Location    string
	LocationAt  int
	LocationEnd int
}

// IndexImages finds all inline images and references
// that might point to an inline image in the source content.
func IndexImages(parser parser.Parser, source []byte) iter.Seq[InlineImage] {
	return func(yield func(InlineImage) bool) {
		tree := parser.Parse(source)
		references := []*ast.LinkReferenceDefinition{}
		images := []*ast.Image{}
		ast.Walk(tree, func(node ast.Node, entering bool) (ast.WalkStatus, error) {
			if !entering {
				return ast.WalkContinue, nil
			}
			if image, ok := node.(*ast.Image); ok {
				images = append(images, image)
			}
			if reference, ok := node.(*ast.LinkReferenceDefinition); ok {
				references = append(references, reference)
			}
			return ast.WalkContinue, nil
		})

		for _, image := range images {
			if image.Reference != nil {
				for _, reference := range references {
					if reference.Label.Value(source) == image.Reference.Value.Value(source) {
						destination := reference.Destination.Index()
						if !yield(InlineImage{
							Title:       reference.Title.Value(source),
							Alt:         getImageAltText(source, image),
							Location:    reference.Destination.Value(source),
							LocationAt:  destination.Start,
							LocationEnd: destination.Stop,
						}) {
							return
						}
						break
					}
				}
				continue
			}
			destination := image.Destination.Index()
			if !yield(InlineImage{
				Title:       image.Title.Value(source),
				Alt:         getImageAltText(source, image),
				Location:    image.Destination.Value(source),
				LocationAt:  destination.Start,
				LocationEnd: destination.Stop,
			}) {
				return
			}
		}
	}
}
