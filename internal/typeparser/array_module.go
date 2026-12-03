package typeparser

import (
	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/microsoft/TypeScript/tsc/shim/checker"
)

var effectArrayModuleDescriptor = newPackageSourceFileDescriptor(moduleDescriptorArray,
	"effect",
	func(_ *TypeParser, c *checker.Checker, sf *ast.SourceFile) bool {
		if c == nil || sf == nil {
			return false
		}
		module := checker.Checker_getSymbolOfDeclaration(c, sf.AsNode())
		// These exports identify the public Array module in both Effect v3 and v4: Chunk shares the collection helpers but not isArray.
		return module != nil &&
			c.TryGetMemberInModuleExportsAndProperties("isArray", module) != nil &&
			c.TryGetMemberInModuleExportsAndProperties("reduce", module) != nil &&
			c.TryGetMemberInModuleExportsAndProperties("sort", module) != nil &&
			c.TryGetMemberInModuleExportsAndProperties("makeBy", module) != nil
	},
)

// IsNodeReferenceToEffectArrayModuleApi reports whether node resolves to a
// member exported by Effect's Array module.
func (tp *TypeParser) IsNodeReferenceToEffectArrayModuleApi(node *ast.Node, memberName string) bool {
	return tp.IsNodeReferenceToModuleExport(node, effectArrayModuleDescriptor, memberName)
}

// IsExpressionEffectArrayModule reports whether node references Effect's Array module namespace.
func (tp *TypeParser) IsExpressionEffectArrayModule(node *ast.Node) bool {
	return tp.IsNodeReferenceToModule(node, effectArrayModuleDescriptor)
}
