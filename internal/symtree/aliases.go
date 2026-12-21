package symtree

import "github.com/matvievsky/symtree/internal/extractor"

// Contract types live in internal/extractor, the language-neutral home.
// These aliases keep the historical symtree API source-compatible;
// DefSpec aliases the contract Definition, whose fields and JSON tags
// match the former local declaration field-for-field.
type (
	Source  = extractor.Source
	Options = extractor.Options
	Tree    = extractor.Tree
	Package = extractor.Package
	Symbol  = extractor.Symbol
	Warning = extractor.Warning
	DefSpec = extractor.Definition
)
