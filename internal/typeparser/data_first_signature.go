package typeparser

import (
	"strings"

	"github.com/effect-ts/tsgo/internal/readonly"
	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/microsoft/TypeScript/tsc/shim/checker"
)

type ParsedDataFirstOrLastCall struct {
	node         *ast.CallExpression
	callee       *ast.Node
	subject      *ast.Node
	args         []*ast.Node
	subjectIndex int
}

func (r ParsedDataFirstOrLastCall) Node() *ast.CallExpression { return r.node }

func (r ParsedDataFirstOrLastCall) Callee() *ast.Node { return r.callee }

func (r ParsedDataFirstOrLastCall) Subject() *ast.Node { return r.subject }

func (r ParsedDataFirstOrLastCall) Args() readonly.Slice[*ast.Node] { return readonly.New(r.args) }

func (r ParsedDataFirstOrLastCall) SubjectIndex() int { return r.subjectIndex }

type PipeableSignatureWitness struct {
	ArgumentTypes []*checker.Type
	SubjectType   *checker.Type
}

func (tp *TypeParser) DataFirstOrLastCall(node *ast.Node) *ParsedDataFirstOrLastCall {
	if tp == nil || tp.checker == nil || node == nil || node.Kind != ast.KindCallExpression {
		return nil
	}
	call := node.AsCallExpression()
	if call == nil || call.Expression == nil || call.Arguments == nil || len(call.Arguments.Nodes) < 2 {
		return nil
	}

	for _, arg := range call.Arguments.Nodes {
		if arg == nil || arg.Kind == ast.KindSpreadElement {
			return nil
		}
	}

	return CachedNode(&tp.links.DataFirstOrLastCall, node, func() *ParsedDataFirstOrLastCall {
		return tp.parseDataFirstOrLastCall(node, call)
	})
}

func (tp *TypeParser) parseDataFirstOrLastCall(node *ast.Node, call *ast.CallExpression) *ParsedDataFirstOrLastCall {
	c := tp.checker
	resolved := c.GetResolvedSignature(node)
	if resolved == nil {
		return nil
	}
	if len(call.Arguments.Nodes) < resolved.MinArgumentCount() ||
		(len(call.Arguments.Nodes) > len(resolved.Parameters()) && !resolved.HasRestParameter()) {
		return nil
	}

	resolvedDeclaration := rawSignature(resolved).Declaration()
	var resolvedSymbol *ast.Symbol
	if resolvedDeclaration != nil {
		resolvedSymbol = checker.Checker_getSymbolOfDeclaration(c, resolvedDeclaration)
	}
	if resolvedDeclaration != nil && resolvedSymbol == nil {
		return nil
	}
	calleeType := tp.GetTypeAtLocation(call.Expression)
	if calleeType == nil {
		return nil
	}
	candidates := c.GetSignaturesOfType(calleeType, checker.SignatureKindCall)

	subjectIndexes := []int{0}
	if len(call.Arguments.Nodes) == 2 {
		last := len(call.Arguments.Nodes) - 1
		preferFirst := false
		if params := resolved.Parameters(); len(params) > 0 {
			preferFirst = isLikelySelfParameter(params[0])
		}
		if preferFirst {
			subjectIndexes = []int{0, last}
		} else {
			subjectIndexes = []int{last, 0}
		}
	}

	sameDual := func(candidate *checker.Signature) bool {
		if resolvedSymbol == nil {
			return true
		}
		candidateDeclaration := rawSignature(candidate).Declaration()
		if candidateDeclaration == nil {
			return false
		}
		candidateSymbol := checker.Checker_getSymbolOfDeclaration(c, candidateDeclaration)
		return candidateSymbol != nil && checker.Checker_getSymbolIfSameReference(c, resolvedSymbol, candidateSymbol) != nil ||
			isSiblingIntersectionConstituent(resolvedDeclaration, candidateDeclaration)
	}

	matchWith := func(dataFirst *checker.Signature) (*ParsedDataFirstOrLastCall, bool) {
		var matched *ParsedDataFirstOrLastCall
		for _, subjectIndex := range subjectIndexes {
			args := omitArgAt(call.Arguments.Nodes, subjectIndex)
			witness := newLazy(func() *PipeableSignatureWitness {
				subjectType := tp.GetTypeAtLocation(call.Arguments.Nodes[subjectIndex])
				if subjectType == nil {
					return nil
				}
				argumentTypes := make([]*checker.Type, 0, len(args))
				for _, arg := range args {
					argumentTypes = append(argumentTypes, tp.GetTypeAtLocation(arg))
				}
				return &PipeableSignatureWitness{ArgumentTypes: argumentTypes, SubjectType: subjectType}
			})

			for _, candidate := range candidates {
				if candidate == nil || !sameDual(candidate) {
					continue
				}
				if pipeableSignatureShape(tp, dataFirst, candidate, subjectIndex) == pipeableShapeMismatch {
					continue
				}
				if witness.get() == nil {
					break
				}
				if !MatchesPipeableSignature(tp, dataFirst, candidate, subjectIndex, witness.get()) {
					continue
				}

				if matched != nil && matched.subjectIndex != subjectIndex {
					if matched.subjectIndex < len(dataFirst.Parameters()) && isLikelySelfParameter(dataFirst.Parameters()[matched.subjectIndex]) {
						return matched, true
					}
					return nil, true
				}
				matched = &ParsedDataFirstOrLastCall{
					node:         call,
					callee:       call.Expression,
					subject:      call.Arguments.Nodes[subjectIndex],
					args:         args,
					subjectIndex: subjectIndex,
				}
				break
			}
		}
		return matched, false
	}

	matched, decided := matchWith(resolved)
	if matched != nil || decided {
		return matched
	}
	// The resolved overload is not always the data-first form that pairs with
	// the pipeable overload: Array.sort declares a NonEmptyReadonlyArray
	// overload before the Iterable one, and overload resolution picks the
	// first when the call does not type-check. For a `self`-named subject,
	// try the other overloads of the same dual with the same parameter list
	// length; the call-site witness still has to fit the pipeable overload.
	if params := resolved.Parameters(); len(params) == 0 || !isLikelySelfParameter(params[0]) {
		return nil
	}
	resolvedRaw := rawSignature(resolved)
	for _, alternative := range candidates {
		if alternative == nil || rawSignature(alternative) == resolvedRaw || !sameDual(alternative) ||
			len(alternative.Parameters()) != len(resolved.Parameters()) || alternative.HasRestParameter() != resolved.HasRestParameter() ||
			!isLikelySelfParameter(alternative.Parameters()[0]) {
			continue
		}
		if matched, decided = matchWith(alternative); matched != nil || decided {
			return matched
		}
	}
	return nil
}

// isSiblingIntersectionConstituent reports whether two signature declarations
// are constituents of the same intersection type node, looking through
// parenthesized types. A dual typed as an intersection of function types, as
// Effect v4 declares Ref.update with `(<A>(f) => (self) => R) & (<A>(self, f) => R)`,
// declares each overload with its own function type node, so the overloads do
// not share a declaration symbol.
func isSiblingIntersectionConstituent(left *ast.Node, right *ast.Node) bool {
	leftOwner := intersectionTypeOwner(left)
	return leftOwner != nil && leftOwner == intersectionTypeOwner(right)
}

func intersectionTypeOwner(declaration *ast.Node) *ast.Node {
	if declaration == nil || declaration.Kind != ast.KindFunctionType {
		return nil
	}
	parent := declaration.Parent
	for parent != nil && parent.Kind == ast.KindParenthesizedType {
		parent = parent.Parent
	}
	if parent == nil || parent.Kind != ast.KindIntersectionType {
		return nil
	}
	return parent
}

// MatchesPipeableSignature reports whether candidate is the pipeable form of
// dataFirst with the parameter at subjectIndex moved into a returned unary function.
func MatchesPipeableSignature(tp *TypeParser, dataFirst *checker.Signature, candidate *checker.Signature, subjectIndex int, witness *PipeableSignatureWitness) bool {
	if tp == nil || tp.checker == nil || dataFirst == nil || candidate == nil {
		return false
	}
	if subjectIndex < 0 || subjectIndex >= len(dataFirst.Parameters()) {
		return false
	}
	if witness == nil {
		return matchesPipeableSignatureByDeclaration(tp, dataFirst, candidate, subjectIndex)
	}
	return matchesPipeableSignatureAtCall(tp, dataFirst, candidate, subjectIndex, witness)
}

func matchesPipeableSignatureByDeclaration(tp *TypeParser, dataFirst *checker.Signature, candidate *checker.Signature, subjectIndex int) bool {
	c := tp.checker
	params := dataFirst.Parameters()
	argumentTypes := make([]*checker.Type, 0, len(params)-1)
	var subjectType *checker.Type
	for i, param := range params {
		if i == subjectIndex {
			subjectType = c.GetTypeOfSymbol(param)
			continue
		}
		argumentTypes = append(argumentTypes, c.GetTypeOfSymbol(param))
	}
	return argumentTypesMatchParameters(c, argumentTypes, candidate) &&
		candidateAcceptsSubject(c, candidate, subjectType) &&
		(pipeableSignatureShapesMatch(tp, dataFirst, candidate, subjectIndex) ||
			cachedPipeableSignatureComparison(tp, dataFirst, candidate, subjectIndex, pipeableComparisonInstance))
}

func matchesPipeableSignatureAtCall(tp *TypeParser, dataFirst *checker.Signature, candidate *checker.Signature, subjectIndex int, witness *PipeableSignatureWitness) bool {
	c := tp.checker
	return argumentTypesMatchParameters(c, witness.ArgumentTypes, candidate) &&
		candidateAcceptsSubject(c, candidate, witness.SubjectType) &&
		pipeableSignatureShape(tp, dataFirst, candidate, subjectIndex) != pipeableShapeMismatch
}

func argumentTypesMatchParameters(c *checker.Checker, args []*checker.Type, sig *checker.Signature) bool {
	if c == nil || sig == nil || len(args) < sig.MinArgumentCount() {
		return false
	}
	params := sig.Parameters()
	if len(params) == 0 {
		return len(args) == 0
	}
	if len(args) > len(params) && !sig.HasRestParameter() {
		return false
	}
	for i, argType := range args {
		paramIndex := i
		if paramIndex >= len(params) {
			paramIndex = len(params) - 1
		}
		paramType := c.GetTypeOfSymbol(params[paramIndex])
		if !typeAcceptsArgument(c, argType, paramType) && (len(sig.TypeParameters()) == 0 || !hasCompatibleCallShape(c, argType, paramType)) {
			return false
		}
	}
	return true
}

func candidateAcceptsSubject(c *checker.Checker, candidate *checker.Signature, subjectType *checker.Type) bool {
	if c == nil || candidate == nil || subjectType == nil {
		return false
	}
	candidateReturn := c.GetReturnTypeOfSignature(candidate)
	if candidateReturn == nil {
		return false
	}
	for _, returned := range c.GetSignaturesOfType(candidateReturn, checker.SignatureKindCall) {
		if returned == nil || len(returned.Parameters()) != 1 || returned.HasRestParameter() {
			continue
		}
		parameterType := c.GetTypeOfSymbol(returned.Parameters()[0])
		if typeAcceptsArgument(c, subjectType, parameterType) ||
			(len(candidate.TypeParameters()) != 0 || len(returned.TypeParameters()) != 0) && hasCompatibleCallShape(c, subjectType, parameterType) {
			return true
		}
	}
	return false
}

func hasCompatibleCallShape(c *checker.Checker, left *checker.Type, right *checker.Type) bool {
	if c == nil || left == nil || right == nil {
		return false
	}
	leftCallable := len(c.GetSignaturesOfType(left, checker.SignatureKindCall)) > 0
	rightCallable := len(c.GetSignaturesOfType(right, checker.SignatureKindCall)) > 0
	return leftCallable == rightCallable
}

func typeAcceptsArgument(c *checker.Checker, argument *checker.Type, parameter *checker.Type) bool {
	if c == nil || argument == nil || parameter == nil {
		return false
	}
	if parameter.Flags()&checker.TypeFlagsTypeParameter != 0 {
		constraint := c.GetConstraintOfTypeParameter(parameter)
		return constraint == nil || typeAcceptsArgument(c, argument, constraint)
	}
	return sameShallowTypeOrigin(c, argument, parameter) || checker.Checker_isTypeAssignableTo(c, argument, parameter)
}

func sameShallowTypeOrigin(c *checker.Checker, left *checker.Type, right *checker.Type) bool {
	if left == right {
		return true
	}
	if c == nil || left == nil || right == nil {
		return false
	}

	if left.ObjectFlags()&checker.ObjectFlagsReference != 0 || right.ObjectFlags()&checker.ObjectFlagsReference != 0 {
		if left.ObjectFlags()&checker.ObjectFlagsReference == 0 || right.ObjectFlags()&checker.ObjectFlagsReference == 0 {
			return false
		}
		leftTarget, rightTarget := left.Target(), right.Target()
		return leftTarget == rightTarget || sameSymbolReference(c, leftTarget.Symbol(), rightTarget.Symbol())
	}

	leftAlias, rightAlias := left.Alias(), right.Alias()
	if leftAlias != nil || rightAlias != nil {
		return leftAlias != nil && rightAlias != nil && sameSymbolReference(c, leftAlias.Symbol(), rightAlias.Symbol())
	}

	if left.Symbol() != nil || right.Symbol() != nil {
		return sameSymbolReference(c, left.Symbol(), right.Symbol())
	}

	return left.Flags() == right.Flags() && left.Flags()&checker.TypeFlagsSingleton != 0
}

func sameSymbolReference(c *checker.Checker, left *ast.Symbol, right *ast.Symbol) bool {
	return left != nil && right != nil && checker.Checker_getSymbolIfSameReference(c, left, right) != nil
}

func isLikelySelfParameter(sym *ast.Symbol) bool {
	if sym == nil {
		return false
	}
	name := strings.ToLower(ast.TSGetSymbolName(sym))
	return name == "self" || strings.HasPrefix(name, "self") || name == "this"
}

func omitArgAt(nodes []*ast.Node, index int) []*ast.Node {
	result := make([]*ast.Node, 0, len(nodes)-1)
	for i, node := range nodes {
		if i == index {
			continue
		}
		result = append(result, node)
	}
	return result
}
