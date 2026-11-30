package typeparser

import (
	"slices"
	"strings"

	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/microsoft/TypeScript/tsc/shim/checker"
)

// IsPipeableType returns true if the type has a callable "pipe" property,
// indicating it supports the pipeable pattern (e.g., value.pipe(f1, f2, ...)).
func (tp *TypeParser) IsPipeableType(t *checker.Type) bool {
	if tp == nil || tp.checker == nil || t == nil {
		return false
	}
	return Cached(&tp.links.IsPipeableType, t, func() bool {
		return len(tp.pipeCallSignatures(t)) > 0
	})
}

// pipeCallSignatures returns the call signatures of the type's "pipe"
// property, or nil when it has no "pipe" property.
func (tp *TypeParser) pipeCallSignatures(t *checker.Type) []*checker.Signature {
	pipeType := tp.GetTypeOfPropertyByName(t, "pipe")
	if pipeType == nil {
		return nil
	}
	return tp.checker.GetSignaturesOfType(pipeType, checker.SignatureKindCall)
}

type pipeAcceptsFunctionsKey struct {
	t     *checker.Type
	count int
}

// PipeAcceptsFunctions returns true if the type's "pipe" property has a call
// signature that takes at least count arguments (a rest parameter takes any
// number) and whose first count parameter types all have call signatures. A
// type parameter is read through its constraint. Whether given functions are
// assignable to those parameters is not checked. Node's Readable, whose pipe
// takes a destination stream, is a callable "pipe" that does not qualify.
func (tp *TypeParser) PipeAcceptsFunctions(t *checker.Type, count int) bool {
	if tp == nil || tp.checker == nil || t == nil {
		return false
	}
	c := tp.checker
	return Cached(&tp.links.PipeAcceptsFunctions, pipeAcceptsFunctionsKey{t: t, count: count}, func() bool {
		return slices.ContainsFunc(tp.pipeCallSignatures(t), func(signature *checker.Signature) bool {
			if !signature.HasRestParameter() && len(signature.Parameters()) < count {
				return false
			}
			for i := range count {
				parameterType := c.GetTypeAtPosition(signature, i)
				if parameterType != nil && parameterType.Flags()&checker.TypeFlagsInstantiable != 0 {
					parameterType = c.GetBaseConstraintOfType(parameterType)
				}
				if parameterType == nil || len(c.GetSignaturesOfType(parameterType, checker.SignatureKindCall)) == 0 {
					return false
				}
			}
			return true
		})
	})
}

// An object literal's type has only its own properties plus those of the global
// Object interface. An array literal's type is an array or tuple whose members
// come from Array or ReadonlyArray and Object. The global interfaces are read
// through their declared types so members inherited from augmented base
// interfaces count.
func (tp *TypeParser) LiteralCannotBePipeable(node *ast.Node) bool {
	if tp == nil || tp.checker == nil || node == nil {
		return false
	}
	node = ast.SkipParentheses(node)
	switch node.Kind {
	case ast.KindObjectLiteralExpression:
		for _, member := range node.AsObjectLiteralExpression().Properties.Nodes {
			name := member.Name()
			if member.Kind == ast.KindSpreadAssignment || name == nil || name.Kind == ast.KindComputedPropertyName || ast.GetTextOfPropertyName(name) == "pipe" {
				return false
			}
		}
		return !tp.globalInterfaceHasPipe("Object")
	case ast.KindArrayLiteralExpression:
		return !tp.globalInterfaceHasPipe("Object") && !tp.globalInterfaceHasPipe("Array") && !tp.globalInterfaceHasPipe("ReadonlyArray")
	}
	return false
}

func (tp *TypeParser) globalInterfaceHasPipe(name string) bool {
	return Cached(&tp.links.GlobalInterfaceHasPipe, name, func() bool {
		symbol := tp.checker.GetGlobalSymbol(name, ast.SymbolFlagsType, nil)
		if symbol == nil {
			return false
		}
		declared := tp.checker.GetDeclaredTypeOfSymbol(symbol)
		return declared != nil && tp.checker.GetPropertyOfType(declared, "pipe") != nil
	})
}

// IsSafelyPipeableCallee returns true if a callee expression can be safely
// extracted into a pipe argument without losing `this` context.
// This is used by the missedPipeableOpportunity rule to determine which
// call expressions can be converted to pipe style.
func (tp *TypeParser) IsSafelyPipeableCallee(callee *ast.Node) bool {
	if callee == nil {
		return false
	}

	// React hooks must be called directly: `atom.pipe(useAtomValue)` passes
	// the hook as a value, which the Rules of Hooks forbid. Only programs that
	// reference React can call hooks.
	if isReactHookName(referenceNodeName(callee)) && tp.ReferencesReact() {
		return false
	}

	// Call expressions are safe - they return a value
	if ast.IsCallExpression(callee) {
		return true
	}

	// Arrow functions are safe - no `this` binding
	if callee.Kind == ast.KindArrowFunction {
		return true
	}

	// Function expressions are safe
	if callee.Kind == ast.KindFunctionExpression {
		return true
	}

	// Parenthesized expressions - check inner
	if callee.Kind == ast.KindParenthesizedExpression {
		return tp.IsSafelyPipeableCallee(callee.AsParenthesizedExpression().Expression)
	}

	// Simple identifiers - check if it's a module/namespace or standalone function
	if ast.IsIdentifier(callee) {
		sym := tp.GetSymbolAtLocation(callee)
		if sym == nil {
			return false
		}

		// Module/namespace imports are safe
		if ast.TSGetSymbolFlags(sym)&(ast.SymbolFlagsModule|ast.SymbolFlagsNamespace|ast.SymbolFlagsValueModule) != 0 {
			return true
		}

		// Check if the symbol's declaration is a function, variable, or import (not a method)
		if len(ast.TSGetSymbolDeclarations(sym)) > 0 {
			decl := ast.TSGetSymbolDeclarations(sym)[0]
			switch decl.Kind {
			case ast.KindFunctionDeclaration,
				ast.KindVariableDeclaration,
				ast.KindImportSpecifier,
				ast.KindImportClause,
				ast.KindNamespaceImport:
				return true
			}
		}

		return false
	}

	// Property access - check if subject is a module/namespace
	if ast.IsPropertyAccessExpression(callee) {
		propAccess := callee.AsPropertyAccessExpression()
		subject := propAccess.Expression
		// Named imports such as `import { Effect } from "effect"` are aliases
		// of the module re-exported by the barrel.
		sym := tp.resolveAliasedSymbol(tp.GetSymbolAtLocation(subject))
		if sym == nil {
			return false
		}

		// Check if subject is a module/namespace
		if ast.TSGetSymbolFlags(sym)&(ast.SymbolFlagsModule|ast.SymbolFlagsNamespace|ast.SymbolFlagsValueModule) != 0 {
			return true
		}

		// Check if the symbol's declaration indicates it's a module import
		if len(ast.TSGetSymbolDeclarations(sym)) > 0 {
			decl := ast.TSGetSymbolDeclarations(sym)[0]
			switch decl.Kind {
			case ast.KindNamespaceImport,
				ast.KindSourceFile,
				ast.KindModuleDeclaration:
				return true
			}
		}

		return false
	}

	return false
}

// isReactHookName reports whether name follows the React hook naming
// convention used by eslint-plugin-react-hooks: `use` followed by an
// uppercase letter or a digit. The bare `use` is excluded, since Effect
// exports `Scope.use`, `Pool.use` and `Context.use`.
func isReactHookName(name string) bool {
	rest, ok := strings.CutPrefix(name, "use")
	if !ok || rest == "" {
		return false
	}
	return 'A' <= rest[0] && rest[0] <= 'Z' || '0' <= rest[0] && rest[0] <= '9'
}
