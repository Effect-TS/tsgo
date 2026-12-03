package typeparser

import (
	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/microsoft/TypeScript/tsc/shim/checker"
)

var effectOrderModuleDescriptor = newPackageSourceFileDescriptor(moduleDescriptorOrder,
	"effect",
	func(_ *TypeParser, c *checker.Checker, sf *ast.SourceFile) bool {
		if c == nil || sf == nil {
			return false
		}
		module := checker.Checker_getSymbolOfDeclaration(c, sf.AsNode())
		// These exports identify the public Order module in both Effect v3 and v4: Equivalence shares make, mapInput and combine but not clamp.
		return module != nil &&
			c.TryGetMemberInModuleExportsAndProperties("make", module) != nil &&
			c.TryGetMemberInModuleExportsAndProperties("mapInput", module) != nil &&
			c.TryGetMemberInModuleExportsAndProperties("combine", module) != nil &&
			c.TryGetMemberInModuleExportsAndProperties("clamp", module) != nil
	},
)

// IsNodeReferenceToEffectOrderModuleApi reports whether node resolves to a
// member exported by Effect's Order module.
func (tp *TypeParser) IsNodeReferenceToEffectOrderModuleApi(node *ast.Node, memberName string) bool {
	return tp.IsNodeReferenceToModuleExport(node, effectOrderModuleDescriptor, memberName)
}

// IsExpressionEffectOrderModule reports whether node references Effect's Order module namespace.
func (tp *TypeParser) IsExpressionEffectOrderModule(node *ast.Node) bool {
	return tp.IsNodeReferenceToModule(node, effectOrderModuleDescriptor)
}
