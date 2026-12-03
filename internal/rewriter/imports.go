package rewriter

import (
	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/microsoft/TypeScript/tsc/shim/scanner"
)

type NamespaceImport struct {
	Alias     string
	Specifier string
}

// InsertNamespaceImports adds one namespace import declaration per entry
// before the file's first statement after its directive prologue ("use
// strict", "use client"), after the comments that lead that statement, in the
// given order. A directive only counts while it starts the file, so nothing is
// inserted above it.
func (t *Tracker) InsertNamespaceImports(sourceFile *ast.SourceFile, imports []NamespaceImport) {
	if t == nil || sourceFile == nil || len(imports) == 0 {
		return
	}
	statements := make([]*ast.Statement, 0, len(imports))
	for _, namespaceImport := range imports {
		statements = append(statements, t.NewImportDeclaration(
			nil,
			t.NewImportClause(ast.KindUnknown, nil, t.NewNamespaceImport(t.NewIdentifier(namespaceImport.Alias))),
			t.NewStringLiteral(namespaceImport.Specifier, ast.TokenFlagsNone),
			nil,
		))
	}
	var first *ast.Node
	if sourceFile.Statements != nil {
		for _, statement := range sourceFile.Statements.Nodes {
			if !ast.IsPrologueDirective(statement) {
				first = statement
				break
			}
		}
	}
	if first == nil {
		// No statement follows the prologue: InsertAtTopOfFile places the
		// imports after the directives.
		t.InsertAtTopOfFile(sourceFile, statements, false)
		return
	}
	for _, statement := range statements {
		t.InsertNodeBefore(sourceFile, first, statement, false, LeadingTriviaOptionExclude)
	}
}

// HasCommentsWithin reports whether a comment appears inside node, between
// its first token and its end.
func HasCommentsWithin(sourceFile *ast.SourceFile, node *ast.Node) bool {
	if sourceFile == nil || node == nil {
		return false
	}
	return len(sourceComments(sourceFile, scanner.SkipTrivia(sourceFile.Text(), node.Pos()), node.End())) > 0
}
