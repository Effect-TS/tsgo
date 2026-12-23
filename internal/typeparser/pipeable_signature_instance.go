package typeparser

import (
	"slices"

	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/microsoft/TypeScript/tsc/shim/checker"
)

// pipeableSignatureInstantiatesToDataFirst reports whether some choice of the
// pipeable overload's type arguments turns it into the data-first overload with
// the subject moved out. Effect v4 writes many pipeable overloads over the
// containers (`(n: number) => <S extends Iterable<any>>(self: S) =>
// ReadonlyArray.With<S, ReadonlyArray.Infer<S>>`) and the data-first ones over
// the elements (`<A>(self: Iterable<A>, n: number) => Array<A>`), so their
// binders cannot be zipped.
//
// The checker's inference only proposes the type arguments, from the data-first
// parameter types. The proof is that every parameter and the result,
// instantiated with them, match the data-first ones under signatureTypeMatcher
// with no binder left to pair.
func pipeableSignatureInstantiatesToDataFirst(tp *TypeParser, dataFirst *checker.Signature, candidate *checker.Signature, subjectIndex int) bool {
	c := tp.checker
	leftParameters, rightParameters := dataFirst.Parameters(), candidate.Parameters()
	if subjectIndex < 0 || subjectIndex >= len(leftParameters) || len(rightParameters) != len(leftParameters)-1 ||
		dataFirst.HasRestParameter() || candidate.HasRestParameter() || c.GetTypePredicateOfSignature(dataFirst) != nil {
		return false
	}
	candidateReturn := c.GetReturnTypeOfSignature(candidate)
	if candidateReturn == nil {
		return false
	}
	returnedSignatures := c.GetSignaturesOfType(candidateReturn, checker.SignatureKindCall)
	if len(returnedSignatures) != 1 || returnedSignatures[0].Target() != nil {
		return false
	}
	returned := returnedSignatures[0]
	if len(returned.Parameters()) != 1 || returned.HasRestParameter() || c.GetTypePredicateOfSignature(returned) != nil {
		return false
	}
	// Types alone cannot tell the subject of a symmetric operation such as
	// Array.union from its argument, so the declared names have to.
	if !isLikelySelfParameter(leftParameters[subjectIndex]) || !isLikelySelfParameter(returned.Parameters()[0]) {
		return false
	}
	binders := slices.Concat(candidate.TypeParameters(), returned.TypeParameters())
	// Inferring and instantiating is only worth it when the subject itself is a
	// constrained binder, the container the data-first overload spells out.
	if self := c.GetTypeOfSymbol(returned.Parameters()[0]); !slices.Contains(binders, self) || c.GetConstraintOfTypeParameter(self) == nil {
		return false
	}

	// The declared result may be a type that recurses forever once instantiated,
	// which the checker reports as an error of the user's program.
	if usesRecursiveTypeAlias(tp, candidate.Declaration()) {
		return false
	}

	pairedParameters := slices.Insert(slices.Clone(rightParameters), subjectIndex, returned.Parameters()[0])
	context := checker.Checker_newInferenceContext(c, binders, nil, checker.InferenceFlagsNone, nil)
	inferences := checker.InferenceContext_inferences(context)
	for i, left := range leftParameters {
		if symbolIsOptional(left) != symbolIsOptional(pairedParameters[i]) {
			return false
		}
		checker.Checker_inferTypes(c, inferences, c.GetTypeOfSymbol(left), c.GetTypeOfSymbol(pairedParameters[i]), checker.InferencePriorityNone, false /*contravariant*/)
	}
	mapper := checker.Checker_getMapperFromContext(c, context)
	if !substitutesContainerBinder(c, dataFirst.TypeParameters(), binders, mapper) {
		return false
	}
	work, unionSearch := 0, 0
	m := &signatureTypeMatcher{
		tp:           tp,
		leftToRight:  make(map[*checker.Type]*checker.Type),
		rightToLeft:  make(map[*checker.Type]*checker.Type),
		leftBinders:  make(map[*checker.Type]struct{}),
		rightBinders: make(map[*checker.Type]struct{}),
		active:       make(map[pipeableTypePair]struct{}),
		work:         &work,
		unionSearch:  &unionSearch,
		instantiated: true,
	}
	for i, left := range leftParameters {
		if !m.compareType(c.GetTypeOfSymbol(left), checker.Checker_instantiateType(c, c.GetTypeOfSymbol(pairedParameters[i]), mapper), 0) {
			return false
		}
	}
	return m.compareType(c.GetReturnTypeOfSignature(dataFirst), checker.Checker_instantiateType(c, c.GetReturnTypeOfSignature(returned), mapper), 0)
}

// usesRecursiveTypeAlias reports whether the types written in the signature
// declaration reach a type alias that refers back to itself. Only such an alias
// can make instantiating the signature endless: interfaces and classes resolve
// their members on demand. A declaration without a written return type counts as
// one, since its types cannot be read.
func usesRecursiveTypeAlias(tp *TypeParser, declaration *ast.Node) bool {
	if declaration == nil || declaration.Type() == nil {
		return true
	}
	// An alias maps to true while its own type is being visited.
	visiting := make(map[*ast.Symbol]bool)
	var visit func(node *ast.Node) bool
	visit = func(node *ast.Node) bool {
		if node.Kind != ast.KindIdentifier {
			//ets:ast-walk follows the type aliases named in type nodes, which are not flow steps
			return node.ForEachChild(visit)
		}
		symbol := tp.resolveAliasedSymbol(tp.GetSymbolAtLocation(node))
		if symbol == nil || ast.TSGetSymbolFlags(symbol)&ast.SymbolFlagsTypeAlias == 0 {
			return false
		}
		if active, visited := visiting[symbol]; visited {
			return active
		}
		visiting[symbol] = true
		for _, aliasDeclaration := range ast.TSGetSymbolDeclarations(symbol) {
			if aliasDeclaration.Kind == ast.KindTypeAliasDeclaration && aliasDeclaration.Type() != nil && visit(aliasDeclaration.Type()) {
				return true
			}
		}
		visiting[symbol] = false
		return false
	}
	if slices.ContainsFunc(declaration.TypeParameters(), visit) {
		return true
	}
	for _, parameter := range declaration.Parameters() {
		if parameter.Type() != nil && visit(parameter.Type()) {
			return true
		}
	}
	return visit(declaration.Type())
}

// substitutesContainerBinder reports whether mapper replaces at least one
// constrained binder with a type other than a data-first binder, without
// sending two binders to the same data-first binder. Overloads that differ only
// in how they name their binders belong to the exact comparison, which also
// checks constraints and defaults, and its answer stands.
func substitutesContainerBinder(c *checker.Checker, dataFirstBinders []*checker.Type, binders []*checker.Type, mapper *checker.TypeMapper) bool {
	container := false
	renamed := make(map[*checker.Type]struct{}, len(binders))
	for _, binder := range binders {
		target := checker.Checker_instantiateType(c, binder, mapper)
		if constraint := c.GetConstraintOfTypeParameter(binder); constraint != nil && slices.Contains(binders, constraint) &&
			target == checker.Checker_instantiateType(c, constraint, mapper) {
			// Array.sort's `A extends B` is only mentioned by another binder's
			// constraint, so inference falls back to B.
			continue
		}
		if !slices.Contains(dataFirstBinders, target) {
			container = container || c.GetConstraintOfTypeParameter(binder) != nil
			continue
		}
		if _, duplicate := renamed[target]; duplicate {
			return false
		}
		renamed[target] = struct{}{}
	}
	return container
}
