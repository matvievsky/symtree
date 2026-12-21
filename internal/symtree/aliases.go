package symtree

import "github.com/matvievsky/symtree/internal/extractor"

// Contract types live in internal/extractor, the language-neutral home.
// These aliases keep the historical symtree API source-compatible.
// (DefSpec is not aliased: internal/symtree/def.go declares its own
// DefSpec type, which is out of scope for this move.)
type (
	Source  = extractor.Source
	Options = extractor.Options
	Tree    = extractor.Tree
	Package = extractor.Package
	Symbol  = extractor.Symbol
	Warning = extractor.Warning
)
