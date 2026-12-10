package typeparser

import (
	"maps"
	"reflect"
	"slices"

	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/microsoft/TypeScript/tsc/shim/checker"
)

const (
	pipeableShapeMaxDepth       = 64
	pipeableShapeMaxWork        = 4096
	pipeableShapeMaxUnionSearch = 128
)

type pipeableSignatureShapeCacheKey struct {
	dataFirst    *checker.Signature
	candidate    *checker.Signature
	subjectIndex int
	selfDual     bool
}

type pipeableTypePair struct {
	left  *checker.Type
	right *checker.Type
}

func rawSignature(signature *checker.Signature) *checker.Signature {
	for signature != nil && signature.Target() != nil {
		signature = signature.Target()
	}
	return signature
}

type pipeableShapeMatch uint8

const (
	pipeableShapeMismatch pipeableShapeMatch = iota
	pipeableShapeExact
	pipeableShapeSelfDualUnconfirmed
)

func pipeableSignatureShape(tp *TypeParser, dataFirst *checker.Signature, candidate *checker.Signature, subjectIndex int) pipeableShapeMatch {
	if pipeableSignatureShapesMatch(tp, dataFirst, candidate, subjectIndex) {
		return pipeableShapeExact
	}
	if cachedPipeableSignatureComparison(tp, dataFirst, candidate, subjectIndex, true) {
		return pipeableShapeSelfDualUnconfirmed
	}
	return pipeableShapeMismatch
}

func pipeableSignatureShapesMatch(tp *TypeParser, dataFirst *checker.Signature, candidate *checker.Signature, subjectIndex int) bool {
	return cachedPipeableSignatureComparison(tp, dataFirst, candidate, subjectIndex, false)
}

func cachedPipeableSignatureComparison(tp *TypeParser, dataFirst *checker.Signature, candidate *checker.Signature, subjectIndex int, selfDual bool) bool {
	dataFirst = rawSignature(dataFirst)
	candidate = rawSignature(candidate)
	if tp == nil || tp.checker == nil || dataFirst == nil || candidate == nil {
		return false
	}
	c := tp.checker
	key := pipeableSignatureShapeCacheKey{dataFirst: dataFirst, candidate: candidate, subjectIndex: subjectIndex, selfDual: selfDual}
	if links, ok := c.EffectLinks.(*EffectLinks); ok && links != nil {
		return Cached(&links.PipeableSignatureShape, key, func() bool {
			return comparePipeableSignatureTypesWith(tp, dataFirst, candidate, subjectIndex, selfDual)
		})
	}
	return comparePipeableSignatureTypesWith(tp, dataFirst, candidate, subjectIndex, selfDual)
}

// signatureTypeMatcher zips existing, uninstantiated compiler type graphs. It
// never asks the checker to relate two signatures and never creates a mapper.
// Generic binders are paired by structural occurrence rather than declaration
// order, with maps in both directions to preserve binder identity.
type signatureTypeMatcher struct {
	tp           *TypeParser
	leftToRight  map[*checker.Type]*checker.Type
	rightToLeft  map[*checker.Type]*checker.Type
	leftBinders  map[*checker.Type]struct{}
	rightBinders map[*checker.Type]struct{}
	active       map[pipeableTypePair]struct{}
	work         *int
	unionSearch  *int
	selfDual     bool

	extraBinder           *checker.Type
	extraBinderTarget     *checker.Type
	extraBinderMatchesAny bool
	constrainedSelfBinder bool
}

func comparePipeableSignatureTypes(tp *TypeParser, dataFirst *checker.Signature, candidate *checker.Signature, subjectIndex int) bool {
	return comparePipeableSignatureTypesWith(tp, dataFirst, candidate, subjectIndex, false)
}

func comparePipeableSignatureTypesWith(tp *TypeParser, dataFirst *checker.Signature, candidate *checker.Signature, subjectIndex int, selfDual bool) bool {
	if tp == nil || tp.checker == nil || dataFirst == nil || candidate == nil {
		return false
	}
	c := tp.checker
	leftParameters := dataFirst.Parameters()
	if subjectIndex < 0 || subjectIndex >= len(leftParameters) {
		return false
	}
	if selfDual && !isLikelySelfParameter(leftParameters[subjectIndex]) {
		return false
	}
	rightParameters := candidate.Parameters()
	if len(rightParameters) != len(leftParameters)-1 {
		return false
	}

	candidateReturn := c.GetReturnTypeOfSignature(candidate)
	if candidateReturn == nil {
		return false
	}
	returnedSignatures := c.GetSignaturesOfType(candidateReturn, checker.SignatureKindCall)
	if len(returnedSignatures) != 1 || returnedSignatures[0] == nil || returnedSignatures[0].Target() != nil {
		// A target here means that discovering the callable shape instantiated a
		// generic alias. Dropping its mapper would compare the wrong raw graph.
		return false
	}
	returned := returnedSignatures[0]
	if len(returned.Parameters()) != 1 || returned.HasRestParameter() {
		return false
	}
	if selfDual && !isLikelySelfParameter(returned.Parameters()[0]) {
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
		selfDual:     selfDual,
	}
	m.registerBinders(dataFirst.TypeParameters(), true)
	m.registerBinders(candidate.TypeParameters(), false)
	m.registerBinders(returned.TypeParameters(), false)
	if selfDual {
		if len(m.rightBinders) != len(m.leftBinders)+1 {
			return false
		}
	} else if len(m.leftBinders) != len(m.rightBinders) {
		return false
	}

	rightIndex := 0
	for leftIndex, leftParameter := range leftParameters {
		if leftIndex == subjectIndex {
			continue
		}
		if !m.compareParameter(
			leftParameter,
			leftIndex == len(leftParameters)-1 && dataFirst.HasRestParameter(),
			rightParameters[rightIndex],
			rightIndex == len(rightParameters)-1 && candidate.HasRestParameter(),
			0,
		) {
			return false
		}
		rightIndex++
	}
	if !m.compareSubjectParameter(leftParameters[subjectIndex], returned.Parameters()[0]) {
		return false
	}
	if m.matchConstrainedSelfBinder(returned.Parameters()[0]) {
		// The returned function is generic over the subject's own type, so its
		// result is written in terms of that binder (Array.sort returns
		// ReadonlyArray.With<S, ReadonlyArray.Infer<S>> where the data-first
		// overload returns Array<A>). The two results cannot be zipped; require
		// only that the result depends on the subject. This shape is only
		// accepted with the call site's argument and subject types.
		if !typeMentionsBinder(c.GetReturnTypeOfSignature(returned), m.extraBinder, 0) {
			return false
		}
		return m.validateBinders()
	}
	if !m.compareType(c.GetReturnTypeOfSignature(dataFirst), c.GetReturnTypeOfSignature(returned), 0) {
		return false
	}
	return m.validateBinders()
}

func (m *signatureTypeMatcher) registerBinders(types []*checker.Type, left bool) {
	for _, t := range types {
		if t == nil || t.Flags()&checker.TypeFlagsTypeParameter == 0 {
			continue
		}
		if left {
			m.leftBinders[t] = struct{}{}
		} else {
			m.rightBinders[t] = struct{}{}
		}
	}
}

func (m *signatureTypeMatcher) compareParameter(left *ast.Symbol, leftRest bool, right *ast.Symbol, rightRest bool, depth int) bool {
	if left == nil || right == nil || leftRest != rightRest || symbolIsOptional(left) != symbolIsOptional(right) {
		return false
	}
	return m.compareType(m.tp.checker.GetTypeOfSymbol(left), m.tp.checker.GetTypeOfSymbol(right), depth+1)
}

func (m *signatureTypeMatcher) compareSubjectParameter(left *ast.Symbol, right *ast.Symbol) bool {
	if !m.selfDual || left == nil || right == nil || symbolIsOptional(left) != symbolIsOptional(right) {
		return m.compareParameter(left, false, right, false, 0)
	}
	rightType := selfTypeIgnoringGuard(m.tp.checker, m.tp.checker.GetTypeOfSymbol(right))
	return m.compareType(m.tp.checker.GetTypeOfSymbol(left), rightType, 1)
}

func selfTypeIgnoringGuard(c *checker.Checker, selfType *checker.Type) *checker.Type {
	if selfType != nil && selfType.Flags()&checker.TypeFlagsConditional != 0 && selfType.Alias() == nil {
		return c.GetFalseTypeOfConditionalType(selfType)
	}
	return selfType
}

func (m *signatureTypeMatcher) matchConstrainedSelfBinder(returnedSelf *ast.Symbol) bool {
	if !m.selfDual || m.extraBinder == nil || m.extraBinderTarget == nil || returnedSelf == nil {
		return false
	}
	c := m.tp.checker
	if checker.GetNonDistributedTypeParameter(c, selfTypeIgnoringGuard(c, c.GetTypeOfSymbol(returnedSelf))) != m.extraBinder {
		return false
	}
	constraint := c.GetConstraintOfTypeParameter(m.extraBinder)
	if constraint == nil || c.GetDefaultFromTypeParameter(m.extraBinder) != nil {
		return false
	}
	branch := m.clone()
	if !branch.compareType(m.extraBinderTarget, constraint, 1) {
		return false
	}
	m.commit(branch)
	m.constrainedSelfBinder = true
	return true
}

func typeMentionsBinder(t *checker.Type, binder *checker.Type, depth int) bool {
	if t == nil || binder == nil || depth > pipeableShapeMaxDepth {
		return false
	}
	if t == binder {
		return true
	}
	if alias := t.Alias(); alias != nil {
		for _, argument := range alias.TypeArguments() {
			if typeMentionsBinder(argument, binder, depth+1) {
				return true
			}
		}
	}
	if t.Flags()&(checker.TypeFlagsUnion|checker.TypeFlagsIntersection) != 0 {
		for _, member := range t.Types() {
			if typeMentionsBinder(member, binder, depth+1) {
				return true
			}
		}
	}
	return false
}

func symbolIsOptional(symbol *ast.Symbol) bool {
	return symbol != nil && ast.TSGetSymbolFlags(symbol)&ast.SymbolFlagsOptional != 0
}

func (m *signatureTypeMatcher) compareType(left *checker.Type, right *checker.Type, depth int) bool {
	left = checker.GetNonDistributedTypeParameter(m.tp.checker, left)
	right = checker.GetNonDistributedTypeParameter(m.tp.checker, right)
	if left == right {
		return left != nil
	}
	if left == nil || right == nil || depth > pipeableShapeMaxDepth {
		return false
	}
	*m.work++
	if *m.work > pipeableShapeMaxWork {
		return false
	}

	if base := noInferBaseType(m.tp, left); base != nil {
		return m.compareType(base, right, depth+1)
	}
	if base := noInferBaseType(m.tp, right); base != nil {
		return m.compareType(left, base, depth+1)
	}
	if matched, handled := m.compareExtraBinder(left, right); handled {
		return matched
	}

	pair := pipeableTypePair{left: left, right: right}
	if _, ok := m.active[pair]; ok {
		return true
	}
	m.active[pair] = struct{}{}
	defer delete(m.active, pair)

	leftAlias, rightAlias := left.Alias(), right.Alias()
	if leftAlias != nil || rightAlias != nil {
		return leftAlias != nil && rightAlias != nil &&
			sameSymbolReference(m.tp.checker, leftAlias.Symbol(), rightAlias.Symbol()) &&
			m.compareTypeList(leftAlias.TypeArguments(), rightAlias.TypeArguments(), depth+1)
	}

	leftIsBinder := left.Flags()&checker.TypeFlagsTypeParameter != 0
	rightIsBinder := right.Flags()&checker.TypeFlagsTypeParameter != 0
	if leftIsBinder || rightIsBinder {
		return leftIsBinder && rightIsBinder && m.compareTypeParameter(left, right)
	}
	if left.Flags() != right.Flags() {
		return false
	}

	switch {
	case left.Flags()&checker.TypeFlagsUnion != 0:
		return m.compareUnion(left.Types(), right.Types(), depth+1)
	case left.Flags()&checker.TypeFlagsIntersection != 0:
		// Preserve compiler order for intersections; unlike unions, their order
		// can affect overloaded callable behavior.
		return m.compareTypeList(left.Types(), right.Types(), depth+1)
	case left.Flags()&checker.TypeFlagsConditional != 0:
		leftConditional, rightConditional := left.AsConditionalType(), right.AsConditionalType()
		return m.compareType(leftConditional.CheckType(), rightConditional.CheckType(), depth+1) &&
			m.compareType(leftConditional.ExtendsType(), rightConditional.ExtendsType(), depth+1) &&
			m.compareType(m.tp.checker.GetTrueTypeOfConditionalType(left), m.tp.checker.GetTrueTypeOfConditionalType(right), depth+1) &&
			m.compareType(m.tp.checker.GetFalseTypeOfConditionalType(left), m.tp.checker.GetFalseTypeOfConditionalType(right), depth+1)
	case left.Flags()&checker.TypeFlagsIndexedAccess != 0:
		leftIndexed, rightIndexed := left.AsIndexedAccessType(), right.AsIndexedAccessType()
		return m.compareType(leftIndexed.ObjectType(), rightIndexed.ObjectType(), depth+1) &&
			m.compareType(leftIndexed.IndexType(), rightIndexed.IndexType(), depth+1)
	case left.Flags()&checker.TypeFlagsIndex != 0:
		return m.compareType(left.AsIndexType().Target(), right.AsIndexType().Target(), depth+1)
	case left.Flags()&checker.TypeFlagsTemplateLiteral != 0:
		return slices.Equal(left.AsTemplateLiteralType().Texts(), right.AsTemplateLiteralType().Texts()) &&
			m.compareTypeList(left.AsTemplateLiteralType().Types(), right.AsTemplateLiteralType().Types(), depth+1)
	case left.Flags()&checker.TypeFlagsStringMapping != 0:
		return sameSymbolReference(m.tp.checker, left.Symbol(), right.Symbol()) &&
			m.compareType(left.AsStringMappingType().Target(), right.AsStringMappingType().Target(), depth+1)
	case left.Flags()&checker.TypeFlagsSubstitution != 0:
		leftSubstitution, rightSubstitution := left.AsSubstitutionType(), right.AsSubstitutionType()
		return m.compareType(leftSubstitution.BaseType(), rightSubstitution.BaseType(), depth+1) &&
			m.compareType(leftSubstitution.SubstConstraint(), rightSubstitution.SubstConstraint(), depth+1)
	case left.Flags()&checker.TypeFlagsObject != 0:
		return m.compareObject(left, right, depth+1)
	case left.Flags()&checker.TypeFlagsLiteral != 0:
		return reflect.DeepEqual(left.AsLiteralType().Value(), right.AsLiteralType().Value()) &&
			sameOptionalSymbol(m.tp.checker, left.Symbol(), right.Symbol())
	case left.Flags()&checker.TypeFlagsUniqueESSymbol != 0,
		left.Flags()&checker.TypeFlagsEnum != 0:
		return sameSymbolReference(m.tp.checker, left.Symbol(), right.Symbol())
	case left.Flags()&checker.TypeFlagsSingleton != 0:
		return true
	default:
		return false
	}
}

func (m *signatureTypeMatcher) compareExtraBinder(left *checker.Type, right *checker.Type) (matched bool, handled bool) {
	if !m.selfDual || right.Flags()&checker.TypeFlagsTypeParameter == 0 || left.Flags()&checker.TypeFlagsTypeParameter != 0 {
		return false, false
	}
	if _, local := m.rightBinders[right]; !local {
		return false, false
	}
	if _, paired := m.rightToLeft[right]; paired {
		return false, false
	}
	if m.extraBinderMatchesAny {
		return right == m.extraBinder, true
	}
	if m.extraBinder != nil {
		return right == m.extraBinder && left == m.extraBinderTarget, true
	}
	m.extraBinder, m.extraBinderTarget = right, left
	return true, true
}

func (m *signatureTypeMatcher) compareTypeParameter(left *checker.Type, right *checker.Type) bool {
	if right == m.extraBinder {
		return false
	}
	_, leftLocal := m.leftBinders[left]
	_, rightLocal := m.rightBinders[right]
	if leftLocal || rightLocal {
		if !leftLocal || !rightLocal {
			return false
		}
		if mapped, ok := m.leftToRight[left]; ok {
			return mapped == right
		}
		if mapped, ok := m.rightToLeft[right]; ok {
			return mapped == left
		}
		m.leftToRight[left] = right
		m.rightToLeft[right] = left
		return true
	}
	return left == right || sameSymbolReference(m.tp.checker, left.Symbol(), right.Symbol())
}

func (m *signatureTypeMatcher) compareObject(left *checker.Type, right *checker.Type, depth int) bool {
	leftFlags, rightFlags := left.ObjectFlags(), right.ObjectFlags()
	leftMapped := leftFlags&checker.ObjectFlagsMapped != 0
	rightMapped := rightFlags&checker.ObjectFlagsMapped != 0
	if leftMapped || rightMapped {
		return leftMapped && rightMapped && m.compareMappedType(left, right, depth+1)
	}
	if leftFlags&checker.ObjectFlagsReverseMapped != 0 || rightFlags&checker.ObjectFlagsReverseMapped != 0 ||
		leftFlags&checker.ObjectFlagsEvolvingArray != 0 || rightFlags&checker.ObjectFlagsEvolvingArray != 0 ||
		leftFlags&checker.ObjectFlagsInstantiationExpressionType != 0 || rightFlags&checker.ObjectFlagsInstantiationExpressionType != 0 {
		return false
	}

	leftReference := leftFlags&checker.ObjectFlagsReference != 0
	rightReference := rightFlags&checker.ObjectFlagsReference != 0
	if leftReference || rightReference {
		if !leftReference || !rightReference {
			return false
		}
		leftTarget, rightTarget := left.Target(), right.Target()
		return (leftTarget == rightTarget || sameSymbolReference(m.tp.checker, leftTarget.Symbol(), rightTarget.Symbol())) &&
			m.compareTypeList(m.tp.checker.GetTypeArguments(left), m.tp.checker.GetTypeArguments(right), depth+1)
	}

	leftAnonymous := leftFlags&checker.ObjectFlagsAnonymous != 0
	rightAnonymous := rightFlags&checker.ObjectFlagsAnonymous != 0
	if !leftAnonymous || !rightAnonymous {
		return !leftAnonymous && !rightAnonymous && sameSymbolReference(m.tp.checker, left.Symbol(), right.Symbol())
	}
	return m.compareAnonymousObject(left, right, depth+1)
}

func (m *signatureTypeMatcher) compareMappedType(left *checker.Type, right *checker.Type, depth int) bool {
	leftBinder := checker.Checker_getTypeParameterFromMappedType(m.tp.checker, left)
	rightBinder := checker.Checker_getTypeParameterFromMappedType(m.tp.checker, right)
	if leftBinder == nil || rightBinder == nil || checker.GetMappedTypeModifiers(left) != checker.GetMappedTypeModifiers(right) {
		return false
	}
	m.registerBinders([]*checker.Type{leftBinder}, true)
	m.registerBinders([]*checker.Type{rightBinder}, false)
	return m.compareType(leftBinder, rightBinder, depth+1) &&
		m.compareType(
			checker.Checker_getConstraintTypeFromMappedType(m.tp.checker, left),
			checker.Checker_getConstraintTypeFromMappedType(m.tp.checker, right),
			depth+1,
		) &&
		m.compareOptionalTypeAt(
			checker.Checker_getNameTypeFromMappedType(m.tp.checker, left),
			checker.Checker_getNameTypeFromMappedType(m.tp.checker, right),
			depth+1,
		) &&
		m.compareType(
			checker.Checker_getTemplateTypeFromMappedType(m.tp.checker, left),
			checker.Checker_getTemplateTypeFromMappedType(m.tp.checker, right),
			depth+1,
		)
}

func (m *signatureTypeMatcher) compareAnonymousObject(left *checker.Type, right *checker.Type, depth int) bool {
	leftProperties := m.tp.checker.GetPropertiesOfType(left)
	rightProperties := m.tp.checker.GetPropertiesOfType(right)
	if len(leftProperties) != len(rightProperties) {
		return false
	}
	rightByName := make(map[string]*ast.Symbol, len(rightProperties))
	for _, property := range rightProperties {
		if property == nil || rightByName[ast.TSGetSymbolName(property)] != nil {
			return false
		}
		rightByName[ast.TSGetSymbolName(property)] = property
	}
	for _, leftProperty := range leftProperties {
		if leftProperty == nil {
			return false
		}
		rightProperty := rightByName[ast.TSGetSymbolName(leftProperty)]
		if rightProperty == nil || symbolIsOptional(leftProperty) != symbolIsOptional(rightProperty) ||
			checker.Checker_isReadonlySymbol(m.tp.checker, leftProperty) != checker.Checker_isReadonlySymbol(m.tp.checker, rightProperty) ||
			!m.compareType(m.tp.checker.GetTypeOfSymbol(leftProperty), m.tp.checker.GetTypeOfSymbol(rightProperty), depth+1) {
			return false
		}
	}

	leftIndexes, rightIndexes := m.tp.checker.GetIndexInfosOfType(left), m.tp.checker.GetIndexInfosOfType(right)
	if len(leftIndexes) != len(rightIndexes) {
		return false
	}
	for i := range leftIndexes {
		if leftIndexes[i].IsReadonly() != rightIndexes[i].IsReadonly() ||
			!m.compareType(leftIndexes[i].KeyType(), rightIndexes[i].KeyType(), depth+1) ||
			!m.compareType(leftIndexes[i].ValueType(), rightIndexes[i].ValueType(), depth+1) {
			return false
		}
	}

	if len(m.tp.checker.GetSignaturesOfType(left, checker.SignatureKindConstruct)) != 0 ||
		len(m.tp.checker.GetSignaturesOfType(right, checker.SignatureKindConstruct)) != 0 {
		return false
	}
	leftCalls := m.tp.checker.GetSignaturesOfType(left, checker.SignatureKindCall)
	rightCalls := m.tp.checker.GetSignaturesOfType(right, checker.SignatureKindCall)
	if len(leftCalls) != len(rightCalls) {
		return false
	}
	for i := range leftCalls {
		if leftCalls[i].Target() != nil || rightCalls[i].Target() != nil || !m.compareSignature(leftCalls[i], rightCalls[i], depth+1) {
			return false
		}
	}
	return true
}

func (m *signatureTypeMatcher) compareSignature(left *checker.Signature, right *checker.Signature, depth int) bool {
	if left == nil || right == nil || left.HasRestParameter() != right.HasRestParameter() ||
		left.MinArgumentCount() != right.MinArgumentCount() ||
		(m.tp.checker.GetTypePredicateOfSignature(left) != nil || m.tp.checker.GetTypePredicateOfSignature(right) != nil) {
		return false
	}
	m.registerBinders(left.TypeParameters(), true)
	m.registerBinders(right.TypeParameters(), false)
	leftParameters, rightParameters := left.Parameters(), right.Parameters()
	if len(leftParameters) != len(rightParameters) {
		return false
	}
	if (left.ThisParameter() == nil) != (right.ThisParameter() == nil) {
		return false
	}
	if left.ThisParameter() != nil && !m.compareParameter(left.ThisParameter(), false, right.ThisParameter(), false, depth+1) {
		return false
	}
	for i := range leftParameters {
		if !m.compareParameter(
			leftParameters[i], i == len(leftParameters)-1 && left.HasRestParameter(),
			rightParameters[i], i == len(rightParameters)-1 && right.HasRestParameter(),
			depth+1,
		) {
			return false
		}
	}
	return m.compareType(m.tp.checker.GetReturnTypeOfSignature(left), m.tp.checker.GetReturnTypeOfSignature(right), depth+1)
}

func (m *signatureTypeMatcher) compareTypeList(left []*checker.Type, right []*checker.Type, depth int) bool {
	if len(left) != len(right) {
		return false
	}
	for i := range left {
		if !m.compareType(left[i], right[i], depth+1) {
			return false
		}
	}
	return true
}

func (m *signatureTypeMatcher) compareUnion(left []*checker.Type, right []*checker.Type, depth int) bool {
	if len(left) != len(right) {
		return false
	}
	return m.compareUnionAt(left, right, make([]bool, len(right)), 0, depth+1)
}

func (m *signatureTypeMatcher) compareUnionAt(left []*checker.Type, right []*checker.Type, used []bool, index int, depth int) bool {
	if index == len(left) {
		return true
	}
	for rightIndex := range right {
		if used[rightIndex] {
			continue
		}
		*m.unionSearch++
		if *m.unionSearch > pipeableShapeMaxUnionSearch {
			return false
		}
		branch := m.clone()
		if !branch.compareType(left[index], right[rightIndex], depth+1) {
			continue
		}
		branchUsed := append([]bool(nil), used...)
		branchUsed[rightIndex] = true
		if branch.compareUnionAt(left, right, branchUsed, index+1, depth+1) {
			m.commit(branch)
			return true
		}
	}
	return false
}

func (m *signatureTypeMatcher) clone() *signatureTypeMatcher {
	clone := *m
	clone.leftToRight = maps.Clone(m.leftToRight)
	clone.rightToLeft = maps.Clone(m.rightToLeft)
	clone.leftBinders = maps.Clone(m.leftBinders)
	clone.rightBinders = maps.Clone(m.rightBinders)
	clone.active = maps.Clone(m.active)
	return &clone
}

func (m *signatureTypeMatcher) commit(branch *signatureTypeMatcher) {
	m.leftToRight = branch.leftToRight
	m.rightToLeft = branch.rightToLeft
	m.leftBinders = branch.leftBinders
	m.rightBinders = branch.rightBinders
	m.extraBinder = branch.extraBinder
	m.extraBinderTarget = branch.extraBinderTarget
}

func (m *signatureTypeMatcher) validateBinders() bool {
	if len(m.leftBinders) != len(m.rightBinders)-m.extraBinderCount() || len(m.leftToRight) != len(m.leftBinders) {
		return false
	}
	if m.selfDual && !m.hasUnconstrainedExtraBinder() && !m.constrainedSelfBinder {
		return false
	}
	bounds := m.boundsComparer()
	for left, right := range m.leftToRight {
		if checker.Checker_getTypeParameterModifiers(m.tp.checker, left) != checker.Checker_getTypeParameterModifiers(m.tp.checker, right) {
			return false
		}
		leftConstraint, rightConstraint := m.tp.checker.GetConstraintOfTypeParameter(left), m.tp.checker.GetConstraintOfTypeParameter(right)
		if !bounds.compareOptionalType(leftConstraint, rightConstraint) {
			return false
		}
		leftDefault, rightDefault := m.tp.checker.GetDefaultFromTypeParameter(left), m.tp.checker.GetDefaultFromTypeParameter(right)
		if (leftDefault == nil) != (rightDefault == nil) {
			if !m.selfDual {
				// A default declared on one overload only (Effect 4.2 catchTag's
				// data-first `E = any, R = unknown, ...`) applies only when a
				// binder is neither inferred nor given, so it does not make the
				// two overloads different call shapes.
				continue
			}
			leftDefault, rightDefault = defaultOrConstraint(leftDefault, leftConstraint), defaultOrConstraint(rightDefault, rightConstraint)
		}
		if !bounds.compareOptionalType(leftDefault, rightDefault) {
			return false
		}
	}
	return true
}

func (m *signatureTypeMatcher) extraBinderCount() int {
	if m.extraBinder == nil {
		return 0
	}
	return 1
}

func (m *signatureTypeMatcher) hasUnconstrainedExtraBinder() bool {
	return m.extraBinder != nil &&
		m.tp.checker.GetConstraintOfTypeParameter(m.extraBinder) == nil &&
		m.tp.checker.GetDefaultFromTypeParameter(m.extraBinder) == nil
}

func (m *signatureTypeMatcher) boundsComparer() *signatureTypeMatcher {
	bounds := *m
	bounds.extraBinderMatchesAny = true
	return &bounds
}

func defaultOrConstraint(defaultType *checker.Type, constraint *checker.Type) *checker.Type {
	if defaultType != nil {
		return defaultType
	}
	return constraint
}

func (m *signatureTypeMatcher) compareOptionalType(left *checker.Type, right *checker.Type) bool {
	return m.compareOptionalTypeAt(left, right, 0)
}

func (m *signatureTypeMatcher) compareOptionalTypeAt(left *checker.Type, right *checker.Type, depth int) bool {
	if left == nil || right == nil {
		return left == right
	}
	return m.compareType(left, right, depth+1)
}

func sameOptionalSymbol(c *checker.Checker, left *ast.Symbol, right *ast.Symbol) bool {
	if left == nil || right == nil {
		return left == right
	}
	return sameSymbolReference(c, left, right)
}

func noInferBaseType(tp *TypeParser, t *checker.Type) *checker.Type {
	if tp == nil || tp.checker == nil || t == nil {
		return nil
	}
	if checker.Checker_isNoInferType(tp.checker, t) {
		return t.AsSubstitutionType().BaseType()
	}
	alias := t.Alias()
	if alias == nil || len(alias.TypeArguments()) != 1 || alias.Symbol() == nil {
		return nil
	}
	for _, declaration := range ast.TSGetSymbolDeclarations(alias.Symbol()) {
		if isNoInferAliasDeclaration(tp, declaration) {
			return alias.TypeArguments()[0]
		}
	}
	return nil
}

// Effect supported NoInfer before it became a TypeScript intrinsic with the
// standard tuple/indexed-access encoding. Recognize only those two exact
// declarations so an unrelated alias named NoInfer is not made transparent.
func isNoInferAliasDeclaration(tp *TypeParser, declaration *ast.Node) bool {
	if declaration == nil || declaration.Kind != ast.KindTypeAliasDeclaration || len(declaration.TypeParameters()) != 1 {
		return false
	}
	body := declaration.Type()
	if body == nil {
		return false
	}
	if body.Kind == ast.KindIntrinsicKeyword {
		return true
	}
	if body.Kind != ast.KindIndexedAccessType {
		return false
	}
	indexed := body.AsIndexedAccessTypeNode()
	if indexed.ObjectType == nil || indexed.ObjectType.Kind != ast.KindTupleType ||
		len(indexed.ObjectType.AsTupleTypeNode().Elements.Nodes) != 1 ||
		indexed.IndexType == nil || indexed.IndexType.Kind != ast.KindConditionalType {
		return false
	}
	binder := declaration.TypeParameters()[0].Symbol()
	if binder == nil {
		binder = tp.GetSymbolAtLocation(declaration.TypeParameters()[0].Name())
	}
	conditional := indexed.IndexType.AsConditionalTypeNode()
	return binder != nil &&
		conditional.ExtendsType != nil && conditional.ExtendsType.Kind == ast.KindAnyKeyword &&
		isNumericLiteralTypeNode(conditional.TrueType, "0") &&
		conditional.FalseType != nil && conditional.FalseType.Kind == ast.KindNeverKeyword &&
		isTypeParameterTypeNode(tp, indexed.ObjectType.AsTupleTypeNode().Elements.Nodes[0], binder) &&
		isTypeParameterTypeNode(tp, conditional.CheckType, binder)
}

func isTypeParameterTypeNode(tp *TypeParser, node *ast.Node, binder *ast.Symbol) bool {
	if node == nil || node.Kind != ast.KindTypeReference {
		return false
	}
	reference := node.AsTypeReferenceNode()
	return reference.TypeArguments == nil && sameSymbolReference(tp.checker, tp.GetSymbolAtLocation(reference.TypeName), binder)
}

func isNumericLiteralTypeNode(node *ast.Node, value string) bool {
	return node != nil && node.Kind == ast.KindLiteralType &&
		node.AsLiteralTypeNode().Literal != nil && node.AsLiteralTypeNode().Literal.Kind == ast.KindNumericLiteral &&
		node.AsLiteralTypeNode().Literal.Text() == value
}
