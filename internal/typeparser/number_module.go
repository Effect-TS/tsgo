package typeparser

import (
	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/microsoft/TypeScript/tsc/shim/checker"
)

var effectNumberModuleDescriptor = newPackageSourceFileDescriptor(moduleDescriptorNumber,
	"effect",
	func(_ *TypeParser, c *checker.Checker, sf *ast.SourceFile) bool {
		if c == nil || sf == nil {
			return false
		}
		module := checker.Checker_getSymbolOfDeclaration(c, sf.AsNode())
		// These exports identify the public Number module in both Effect v3 and v4: BigInt shares the math helpers, Predicate shares isNumber.
		return module != nil &&
			c.TryGetMemberInModuleExportsAndProperties("isNumber", module) != nil &&
			c.TryGetMemberInModuleExportsAndProperties("sumAll", module) != nil &&
			c.TryGetMemberInModuleExportsAndProperties("clamp", module) != nil &&
			c.TryGetMemberInModuleExportsAndProperties("increment", module) != nil
	},
)

// IsNodeReferenceToEffectNumberModuleApi reports whether node resolves to a
// member exported by Effect's Number module.
func (tp *TypeParser) IsNodeReferenceToEffectNumberModuleApi(node *ast.Node, memberName string) bool {
	return tp.IsNodeReferenceToModuleExport(node, effectNumberModuleDescriptor, memberName)
}

// IsExpressionEffectNumberModule reports whether node references Effect's Number module namespace.
func (tp *TypeParser) IsExpressionEffectNumberModule(node *ast.Node) bool {
	return tp.IsNodeReferenceToModule(node, effectNumberModuleDescriptor)
}
