package markdown

import (
	"github.com/yuin/goldmark/v2/extension"
	"github.com/yuin/goldmark/v2/parser"
	"github.com/yuin/goldmark/v2/util"
)

func NewParser(theme Theme) parser.Parser {
	return parser.New(
		parser.WithExtensions(
			// The v1 configuration did not enable definition-list or footnote
			// block parsers, and its checkbox parser ran after the link parser.
			// Leave those syntaxes as text rather than enabling new behavior.
			extension.NewLinkifyParser(),
			extension.NewTypographerParser(),
			extension.NewTableParser(),
		),
		parser.WithASTTransformers(
			util.Prioritized[parser.ASTTransformer](&ActionButtonInjector{}, 100),
			util.Prioritized[parser.ASTTransformer](theme, 1000),
		),
	)
}
