package rules

import (
	"slices"
	"strings"
)

// FieldRole classifies the semantic role of an AST edge field.
type FieldRole uint8

const (
	RoleNone FieldRole = 0
	// RoleCallee is a callable expression or function target.
	RoleCallee FieldRole = 1 << 0
	// RoleReceiver is the target object in a method call or selector.
	RoleReceiver FieldRole = 1 << 1
	// RoleMember is a field, property, or method in a selector.
	RoleMember FieldRole = 1 << 2
	// RoleAssignedValue is the assigned RHS expression.
	RoleAssignedValue FieldRole = 1 << 3
	// RoleAssignTarget is the assignment LHS target (left, name).
	RoleAssignTarget FieldRole = 1 << 4
	// RolePairKey is a key, name, or designator in a pair or struct initializer.
	RolePairKey FieldRole = 1 << 5
	// RoleType is a type annotation or type specifier edge.
	RoleType FieldRole = 1 << 6
	// RoleModuleSource is the module path edge in an import or re-export statement.
	RoleModuleSource FieldRole = 1 << 7
)

// DocCommentRole classifies how a CST symbol participates in doc-comment scoping.
//
// Normally any comment right before a declaration binds as "doc", which breaks
// sibling continuity when you insert a new constant or field under a plain `//`
// section header. Rust marks explicit doc comments with dedicated CST marker
// nodes, while Java uses `/** ... */` Javadoc prefixes on block comments.
type DocCommentRole uint8

const (
	// DocCommentNone is the default role for symbols with no special doc-comment scoping.
	DocCommentNone DocCommentRole = iota
	// DocCommentMarkerOuter marks CST child nodes for outer doc comments (///, /** */).
	DocCommentMarkerOuter
	// DocCommentMarkerInner marks CST child nodes for inner doc comments (//!, /*! */).
	DocCommentMarkerInner
	// DocCommentExplicitDecl marks declarations where only explicit outer doc comments bind as "doc".
	DocCommentExplicitDecl
)

// Rules configures language-specific AST transformations and node matching.
type Rules struct {
	FieldRoles         map[string]FieldRole
	DocCommentRoles    map[string]DocCommentRole
	DocCommentPrefixes []string // Comment text prefixes (e.g. "/**") that mark explicit outer doc comments.
	Flattened          []string
	// Elided lists delimiter-free wrapper nodes (like Go's statement_list) spliced
	// out at ingestion, unlike Wrappers which stay in the AST. Don't put roots or
	// delimiter-bearing containers here (scanContainerDelims won't descend into them),
	// and avoid wrappers whose children carry fields that shouldn't attach to the parent.
	Elided                []string
	Strings               []string // Pure string literal node types eligible for word-level diffing.
	Ignored               []string
	Aliased               map[string]string
	Scaffolding           []string
	Keywords              []string
	Declarations          []string
	Identifiers           []string
	Blocks                []string
	Wrappers              []string
	Pairs                 []string
	Unordered             []string
	EquivalentTypes       [][]string
	Comments              []string
	Calls                 []string
	Indexed               []string // Subscript nodes with prefix receivers (e.g. arr[i]).
	Slices                []string // Colon-delimited slice nodes (e.g. slice, slice_expression).
	LocalVarDeclarations  []string
	Assignments           []string          // Assignment expressions or statements (e.g. assignment_expression, assignment_statement).
	ContainerDeclarations []string          // Major declaration scope boundaries (functions, classes, structs, etc.).
	Closures              []string          // Anonymous functions, lambdas, and callbacks.
	Types                 []string          // Type annotations and type expressions.
	JumpStatements        []string          // Control-flow exit statements (return, break, continue, goto, throw, raise).
	TerminalCalls         []string          // Dotted callee paths for execution-terminating calls (os.Exit, sys.exit, panic, etc.).
	DelimitedContainers   []string          // Containers whose elements are separated by delimiters (like commas).
	Selectors             []string          // Member or field access expressions (e.g. selector_expression, field_expression, member_expression, attribute, field_access).
	Expressions           []string          // Expression container node types.
	Clauses               []string          // Clause wrappers connecting control-flow constructs to alternative blocks (else_clause, elif_clause, catch_clause, finally_clause).
	CaseClauses           []string          // Arms that hold statements directly without curly braces (case, default, when, match_arm).
	Tags                  []string          // Markup elements and tags (e.g. element, start_tag, jsx_element, jsx_opening_element).
	Sentinels             []string          // Built-in nil, null, and boolean identifiers (e.g. NULL, None, undefined).
	Statements            []string          // Standalone statement and statement-level declaration node types.
	Imports               []string          // Import and include declaration node types.
	Attributes            []string          // Decorators, attributes, and annotations on declarations (e.g. attribute_item).
	Declarators           []string          // Declarator node types holding declaration identifiers and parameters (e.g. function_declarator).
	Implementations       []string          // Implementation declarations (e.g. Rust's impl_item).
	SelectorDelimiters    map[string]string // Maps selector node types to their delimiter (e.g. "." or ":").
	OpeningDelimiters     []string          // Container openers; defaults to standard brackets, braces, and angles unless overridden per language.
	ClosingDelimiters     []string          // Matching container closers used to locate headers and closing delimiter spans.
	Separators            []string          // Punctuation between sibling elements (commas, match arrows, colons) absorbed as trailing trivia.

	// SignificantWhitespace reports whether indentation defines blocks and scope (as in Python).
	SignificantWhitespace bool

	flattenedSet             map[string]struct{}
	elidedSet                map[string]struct{}
	stringsSet               map[string]struct{}
	statementsSet            map[string]struct{}
	ignoredSet               map[string]struct{}
	keywordsSet              map[string]struct{}
	declarationsSet          map[string]struct{}
	identifiersSet           map[string]struct{}
	scaffoldingSet           map[string]struct{}
	blocksSet                map[string]struct{}
	wrappersSet              map[string]struct{}
	pairsSet                 map[string]struct{}
	unorderedSet             map[string]struct{}
	commentsSet              map[string]struct{}
	callsSet                 map[string]struct{}
	indexedSet               map[string]struct{}
	slicesSet                map[string]struct{}
	localVarDeclarationsSet  map[string]struct{}
	assignmentsSet           map[string]struct{}
	containerDeclarationsSet map[string]struct{}
	closuresSet              map[string]struct{}
	typesSet                 map[string]struct{}
	jumpStatementsSet        map[string]struct{}
	terminalCallsSet         map[string]struct{}
	delimitedContainersSet   map[string]struct{}
	selectorsSet             map[string]struct{}
	expressionsSet           map[string]struct{}
	caseClausesSet           map[string]struct{}
	clausesSet               map[string]struct{}
	tagsSet                  map[string]struct{}
	sentinelsSet             map[string]struct{}
	openingDelimitersSet     map[string]struct{}
	closingDelimitersSet     map[string]struct{}
	separatorsSet            map[string]struct{}
	importsSet               map[string]struct{}
	attributesSet            map[string]struct{}
	declaratorsSet           map[string]struct{}
	implementationsSet       map[string]struct{}
	equivGroups              map[string][]int
}

func sliceToSet[T comparable](items []T) map[T]struct{} {
	if len(items) == 0 {
		return nil
	}
	set := make(map[T]struct{}, len(items))
	for _, item := range items {
		set[item] = struct{}{}
	}
	return set
}

var (
	defaultOpeningDelimitersSet = map[string]struct{}{
		"{": {}, "(": {}, "[": {}, "<": {}, "|": {},
	}

	defaultClosingDelimitersSet = map[string]struct{}{
		"}": {}, ")": {}, "]": {}, ">": {}, "|": {},
	}

	defaultSeparatorsSet = map[string]struct{}{
		",": {}, ";": {}, ":": {}, "=>": {}, "->": {}, "::": {},
	}
)

// CompileSets builds the internal lookup sets for fast querying.
func (r *Rules) CompileSets() {
	r.flattenedSet = sliceToSet(r.Flattened)
	r.elidedSet = sliceToSet(r.Elided)
	r.stringsSet = sliceToSet(r.Strings)
	r.ignoredSet = sliceToSet(r.Ignored)
	r.keywordsSet = sliceToSet(r.Keywords)
	r.declarationsSet = sliceToSet(r.Declarations)
	r.identifiersSet = sliceToSet(r.Identifiers)
	r.scaffoldingSet = sliceToSet(r.Scaffolding)
	r.blocksSet = sliceToSet(r.Blocks)
	r.wrappersSet = sliceToSet(r.Wrappers)
	r.pairsSet = sliceToSet(r.Pairs)
	r.unorderedSet = sliceToSet(r.Unordered)
	r.commentsSet = sliceToSet(r.Comments)
	r.callsSet = sliceToSet(r.Calls)
	r.indexedSet = sliceToSet(r.Indexed)
	r.slicesSet = sliceToSet(r.Slices)
	r.localVarDeclarationsSet = sliceToSet(r.LocalVarDeclarations)
	r.assignmentsSet = sliceToSet(r.Assignments)
	r.containerDeclarationsSet = sliceToSet(r.ContainerDeclarations)
	r.closuresSet = sliceToSet(r.Closures)
	r.typesSet = sliceToSet(r.Types)
	r.jumpStatementsSet = sliceToSet(r.JumpStatements)
	r.terminalCallsSet = sliceToSet(r.TerminalCalls)
	r.delimitedContainersSet = sliceToSet(r.DelimitedContainers)
	r.selectorsSet = sliceToSet(r.Selectors)
	r.expressionsSet = sliceToSet(r.Expressions)
	r.caseClausesSet = sliceToSet(r.CaseClauses)
	r.clausesSet = sliceToSet(r.Clauses)
	r.tagsSet = sliceToSet(r.Tags)
	r.sentinelsSet = sliceToSet(r.Sentinels)
	r.statementsSet = sliceToSet(r.Statements)
	r.importsSet = sliceToSet(r.Imports)
	r.attributesSet = sliceToSet(r.Attributes)
	r.declaratorsSet = sliceToSet(r.Declarators)
	r.implementationsSet = sliceToSet(r.Implementations)
	if len(r.OpeningDelimiters) > 0 {
		r.openingDelimitersSet = sliceToSet(r.OpeningDelimiters)
	} else {
		r.openingDelimitersSet = defaultOpeningDelimitersSet
	}
	if len(r.ClosingDelimiters) > 0 {
		r.closingDelimitersSet = sliceToSet(r.ClosingDelimiters)
	} else {
		r.closingDelimitersSet = defaultClosingDelimitersSet
	}
	if len(r.Separators) > 0 {
		r.separatorsSet = sliceToSet(r.Separators)
	} else {
		r.separatorsSet = defaultSeparatorsSet
	}
	if len(r.EquivalentTypes) > 0 {
		r.equivGroups = make(map[string][]int)
		for idx, group := range r.EquivalentTypes {
			for _, typ := range group {
				r.equivGroups[typ] = append(r.equivGroups[typ], idx)
			}
		}
	}
}

// FieldRole returns the role for a field name in this language.
func (r *Rules) FieldRole(f string) FieldRole {
	if r == nil {
		return RoleNone
	}
	return r.FieldRoles[f]
}

// IsCalleeField reports if f is a callee or function edge.
func (r *Rules) IsCalleeField(f string) bool {
	return r.FieldRole(f)&RoleCallee != 0
}

// IsReceiverField reports if f is a receiver or operand edge.
func (r *Rules) IsReceiverField(f string) bool {
	return r.FieldRole(f)&RoleReceiver != 0
}

// IsMemberField reports if f is a member, property, or attribute edge.
func (r *Rules) IsMemberField(f string) bool {
	return r.FieldRole(f)&RoleMember != 0
}

// IsAssignedValueField reports if f is an assigned RHS value edge.
func (r *Rules) IsAssignedValueField(f string) bool {
	return r.FieldRole(f)&RoleAssignedValue != 0
}

// IsAssignTargetField reports if f is an assignment LHS target edge.
func (r *Rules) IsAssignTargetField(f string) bool {
	return r.FieldRole(f)&RoleAssignTarget != 0
}

// IsPairKeyField reports if f is a key, name, or field identifier in a pair or struct initializer.
func (r *Rules) IsPairKeyField(f string) bool {
	return r.FieldRole(f)&RolePairKey != 0
}

// IsTypeField reports if f is a type annotation or type specifier edge.
func (r *Rules) IsTypeField(f string) bool {
	return r.FieldRole(f)&RoleType != 0
}

// IsModuleSourceField reports if f is a module path edge in an import or re-export statement.
func (r *Rules) IsModuleSourceField(f string) bool {
	return r.FieldRole(f)&RoleModuleSource != 0
}

// IsCall reports whether nodeType is a function, method, or macro invocation.
func (r *Rules) IsCall(nodeType string) bool {
	if r == nil || nodeType == "" {
		return false
	}
	if len(r.callsSet) > 0 {
		_, ok := r.callsSet[nodeType]
		return ok
	}
	return slices.Contains(r.Calls, nodeType)
}

// IsIndexed reports whether nodeType is a subscript container with a prefix receiver.
func (r *Rules) IsIndexed(nodeType string) bool {
	if r == nil || nodeType == "" {
		return false
	}
	if len(r.indexedSet) > 0 {
		_, ok := r.indexedSet[nodeType]
		return ok
	}
	return slices.Contains(r.Indexed, nodeType)
}

// IsSlice reports whether nodeType is a colon-delimited slice node.
func (r *Rules) IsSlice(nodeType string) bool {
	if r == nil || nodeType == "" {
		return false
	}
	if len(r.slicesSet) > 0 {
		_, ok := r.slicesSet[nodeType]
		return ok
	}
	return slices.Contains(r.Slices, nodeType)
}

// IsDelimitedContainer reports whether nodeType is a comma-delimited container (like an argument list or array).
func (r *Rules) IsDelimitedContainer(nodeType string) bool {
	if r == nil || nodeType == "" {
		return false
	}
	if len(r.delimitedContainersSet) > 0 {
		_, ok := r.delimitedContainersSet[nodeType]
		return ok
	}
	return slices.Contains(r.DelimitedContainers, nodeType)
}

// IsSelector reports whether nodeType is a member or field access expression.
func (r *Rules) IsSelector(nodeType string) bool {
	if r == nil || nodeType == "" {
		return false
	}
	if len(r.selectorsSet) > 0 {
		_, ok := r.selectorsSet[nodeType]
		return ok
	}
	return slices.Contains(r.Selectors, nodeType)
}

// IsComment reports whether nodeType is a comment in the language grammar.
func (r *Rules) IsComment(nodeType string) bool {
	if r == nil || nodeType == "" {
		return false
	}
	if len(r.commentsSet) > 0 {
		_, ok := r.commentsSet[nodeType]
		return ok
	}
	return slices.Contains(r.Comments, nodeType)
}

// IsString reports whether nodeType is a string literal eligible for word-level diffing.
func (r *Rules) IsString(nodeType string) bool {
	if r == nil || nodeType == "" {
		return false
	}
	if len(r.stringsSet) > 0 {
		_, ok := r.stringsSet[nodeType]
		return ok
	}
	return slices.Contains(r.Strings, nodeType)
}

// IsDeclarator reports whether nodeType is a declarator holding declaration identifiers and parameters.
func (r *Rules) IsDeclarator(nodeType string) bool {
	if r == nil || nodeType == "" {
		return false
	}
	if len(r.declaratorsSet) > 0 {
		_, ok := r.declaratorsSet[nodeType]
		return ok
	}
	return slices.Contains(r.Declarators, nodeType)
}

// IsImplementation reports whether nodeType is an implementation declaration.
func (r *Rules) IsImplementation(nodeType string) bool {
	if r == nil || nodeType == "" {
		return false
	}
	if len(r.implementationsSet) > 0 {
		_, ok := r.implementationsSet[nodeType]
		return ok
	}
	return slices.Contains(r.Implementations, nodeType)
}

// SelectorDelimiter returns the delimiter (e.g. "." or ":") for nodeType, defaulting to ".".
func (r *Rules) SelectorDelimiter(nodeType string) string {
	if r == nil || len(r.SelectorDelimiters) == 0 {
		return "."
	}
	if delim, ok := r.SelectorDelimiters[nodeType]; ok {
		return delim
	}
	return "."
}

// DocCommentRole returns the doc-comment scoping role for nodeType in this language.
func (r *Rules) DocCommentRole(nodeType string) DocCommentRole {
	if r == nil || nodeType == "" {
		return DocCommentNone
	}
	return r.DocCommentRoles[nodeType]
}

// IsOuterDocCommentMarker reports whether nodeType marks an outer doc comment in the CST.
func (r *Rules) IsOuterDocCommentMarker(nodeType string) bool {
	return r.DocCommentRole(nodeType) == DocCommentMarkerOuter
}

// IsInnerDocCommentMarker reports whether nodeType marks an inner doc comment in the CST.
func (r *Rules) IsInnerDocCommentMarker(nodeType string) bool {
	return r.DocCommentRole(nodeType) == DocCommentMarkerInner
}

// IsExplicitDocDeclaration reports whether nodeType only binds explicit outer doc comments as "doc".
func (r *Rules) IsExplicitDocDeclaration(nodeType string) bool {
	return r.DocCommentRole(nodeType) == DocCommentExplicitDecl
}

// IsOuterDocCommentText reports whether text starts with a configured outer doc comment prefix
// (excluding empty or decorative repeats like `/**/` or `/***`).
func (r *Rules) IsOuterDocCommentText(text string) bool {
	if r == nil || len(r.DocCommentPrefixes) == 0 || text == "" {
		return false
	}
	for _, p := range r.DocCommentPrefixes {
		if rest, ok := strings.CutPrefix(text, p); ok && rest != "" && rest[0] != '/' && rest[0] != '*' {
			return true
		}
	}
	return false
}

// IsDeclaration reports whether nodeType is a declaration.
func (r *Rules) IsDeclaration(nodeType string) bool {
	if r == nil || nodeType == "" {
		return false
	}
	if len(r.declarationsSet) > 0 {
		_, ok := r.declarationsSet[nodeType]
		return ok
	}
	return slices.Contains(r.Declarations, nodeType)
}

// IsLocalVarDeclaration reports whether nodeType is a local variable declaration.
func (r *Rules) IsLocalVarDeclaration(nodeType string) bool {
	if r == nil || nodeType == "" {
		return false
	}
	if len(r.localVarDeclarationsSet) > 0 {
		_, ok := r.localVarDeclarationsSet[nodeType]
		return ok
	}
	return slices.Contains(r.LocalVarDeclarations, nodeType)
}

// IsImport reports whether nodeType is an import or include declaration.
func (r *Rules) IsImport(nodeType string) bool {
	if r == nil || nodeType == "" {
		return false
	}
	if len(r.importsSet) > 0 {
		_, ok := r.importsSet[nodeType]
		return ok
	}
	return slices.Contains(r.Imports, nodeType)
}

// IsAttribute reports whether nodeType is an attribute or decorator in the language.
func (r *Rules) IsAttribute(nodeType string) bool {
	if r == nil || nodeType == "" {
		return false
	}
	if len(r.attributesSet) > 0 {
		_, ok := r.attributesSet[nodeType]
		return ok
	}
	return slices.Contains(r.Attributes, nodeType)
}

// IsAssignment reports whether nodeType is an assignment expression or statement.
func (r *Rules) IsAssignment(nodeType string) bool {
	if r == nil || nodeType == "" {
		return false
	}
	if len(r.assignmentsSet) > 0 {
		_, ok := r.assignmentsSet[nodeType]
		return ok
	}
	return slices.Contains(r.Assignments, nodeType)
}

// IsContainerDeclaration reports whether nodeType is a major container declaration
// (such as a function, method, class, struct, interface, trait, or enum).
func (r *Rules) IsContainerDeclaration(nodeType string) bool {
	if r == nil || nodeType == "" {
		return false
	}
	if len(r.containerDeclarationsSet) > 0 {
		_, ok := r.containerDeclarationsSet[nodeType]
		return ok
	}
	return slices.Contains(r.ContainerDeclarations, nodeType)
}

// IsClosure reports whether nodeType is an anonymous function, closure, or lambda callback.
func (r *Rules) IsClosure(nodeType string) bool {
	if r == nil || nodeType == "" {
		return false
	}
	if len(r.closuresSet) > 0 {
		_, ok := r.closuresSet[nodeType]
		return ok
	}
	return slices.Contains(r.Closures, nodeType)
}

// IsType reports whether nodeType is a type annotation or type expression in the language.
func (r *Rules) IsType(nodeType string) bool {
	if r == nil || nodeType == "" {
		return false
	}
	if len(r.typesSet) > 0 {
		_, ok := r.typesSet[nodeType]
		return ok
	}
	return slices.Contains(r.Types, nodeType)
}

// IsIdentifier reports whether nodeType is an identifier token.
func (r *Rules) IsIdentifier(nodeType string) bool {
	if r == nil || nodeType == "" {
		return false
	}
	if len(r.identifiersSet) > 0 {
		_, ok := r.identifiersSet[nodeType]
		return ok
	}
	return slices.Contains(r.Identifiers, nodeType)
}

// IsTag reports whether nodeType represents a markup element or tag.
func (r *Rules) IsTag(nodeType string) bool {
	if r == nil || nodeType == "" {
		return false
	}
	if len(r.tagsSet) > 0 {
		_, ok := r.tagsSet[nodeType]
		return ok
	}
	return slices.Contains(r.Tags, nodeType)
}

// IsJumpStatement reports whether nodeType is an early-exit jump statement
// (such as return, break, continue, goto, throw, raise, yield).
func (r *Rules) IsJumpStatement(nodeType string) bool {
	if r == nil || nodeType == "" {
		return false
	}
	if len(r.jumpStatementsSet) > 0 {
		_, ok := r.jumpStatementsSet[nodeType]
		return ok
	}
	return slices.Contains(r.JumpStatements, nodeType)
}

// IsTerminalCallPath reports whether calleePath matches an execution-terminating call.
// The path is a dot-joined identifier (e.g. "os.Exit", "sys.exit", "panic").
func (r *Rules) IsTerminalCallPath(calleePath string) bool {
	if r == nil || calleePath == "" {
		return false
	}
	if len(r.terminalCallsSet) > 0 {
		_, ok := r.terminalCallsSet[calleePath]
		return ok
	}
	return slices.Contains(r.TerminalCalls, calleePath)
}

// IsScaffolding reports whether nodeType is scaffolding.
func (r *Rules) IsScaffolding(nodeType string) bool {
	if r == nil || nodeType == "" {
		return false
	}
	if len(r.scaffoldingSet) > 0 {
		_, ok := r.scaffoldingSet[nodeType]
		return ok
	}
	return slices.Contains(r.Scaffolding, nodeType)
}

// AreTypesEquivalent reports whether t1 and t2 belong to the same equivalent_types group.
func (r *Rules) AreTypesEquivalent(t1, t2 string) bool {
	if r == nil || t1 == "" || t2 == "" {
		return t1 == t2
	}
	if t1 == t2 {
		return true
	}
	if len(r.equivGroups) > 0 {
		g1, ok1 := r.equivGroups[t1]
		g2, ok2 := r.equivGroups[t2]
		if !ok1 || !ok2 {
			return false
		}
		for _, id1 := range g1 {
			if slices.Contains(g2, id1) {
				return true
			}
		}
		return false
	}
	for _, group := range r.EquivalentTypes {
		if slices.Contains(group, t1) && slices.Contains(group, t2) {
			return true
		}
	}
	return false
}

// IsIgnored checks if a node type or label is filtered out when building the AST.
func (r *Rules) IsIgnored(nodeType, label string) bool {
	if r == nil {
		return false
	}
	if len(r.ignoredSet) > 0 {
		if _, ok := r.ignoredSet[nodeType]; ok {
			return true
		}
		if label != "" {
			if _, ok := r.ignoredSet[label]; ok {
				return true
			}
		}
		return false
	}
	return slices.Contains(r.Ignored, nodeType) || (label != "" && slices.Contains(r.Ignored, label))
}

// IsKeyword checks if a node type or label is a language keyword.
func (r *Rules) IsKeyword(nodeType, label string) bool {
	// Identifier tokens are never keywords, even if their label matches
	// a contextual keyword like "type" or "from".
	if r == nil || r.IsIdentifier(nodeType) {
		return false
	}
	if len(r.keywordsSet) > 0 {
		if _, ok := r.keywordsSet[nodeType]; ok {
			return true
		}
		if label != "" {
			if _, ok := r.keywordsSet[label]; ok {
				return true
			}
		}
		return false
	}
	return slices.Contains(r.Keywords, nodeType) || (label != "" && slices.Contains(r.Keywords, label))
}

// IsPair reports whether nodeType represents a key-value property pair.
func (r *Rules) IsPair(nodeType string) bool {
	if r == nil || nodeType == "" {
		return false
	}
	if len(r.pairsSet) > 0 {
		_, ok := r.pairsSet[nodeType]
		return ok
	}
	return slices.Contains(r.Pairs, nodeType)
}

// IsPair reports whether nodeType is configured as a pair in any language rule set.
func IsPair(nodeType string) bool {
	if nodeType == "" {
		return false
	}
	for _, r := range registry {
		if r.IsPair(nodeType) {
			return true
		}
	}
	return false
}

// IsUnordered checks if child order doesn't matter for this container.
func (r *Rules) IsUnordered(nodeType string) bool {
	if r == nil {
		return false
	}
	if len(r.unorderedSet) > 0 {
		_, ok := r.unorderedSet[nodeType]
		return ok
	}
	return slices.Contains(r.Unordered, nodeType)
}

// IsFlattened checks if intermediate nodes of this type should merge into their parent.
func (r *Rules) IsFlattened(nodeType string) bool {
	if r == nil {
		return false
	}
	if len(r.flattenedSet) > 0 {
		_, ok := r.flattenedSet[nodeType]
		return ok
	}
	return slices.Contains(r.Flattened, nodeType)
}

// HasElided reports whether this language declares any elided CST wrapper nodes.
func (r *Rules) HasElided() bool {
	return r != nil && len(r.Elided) > 0
}

// IsElided reports whether nodeType is an intermediate CST wrapper spliced out during ingestion.
func (r *Rules) IsElided(nodeType string) bool {
	if r == nil || nodeType == "" {
		return false
	}
	if len(r.elidedSet) > 0 {
		_, ok := r.elidedSet[nodeType]
		return ok
	}
	return slices.Contains(r.Elided, nodeType)
}

// IsFlattened reports whether nodeType is configured as flattened in any language rule set.
func IsFlattened(nodeType string) bool {
	if nodeType == "" {
		return false
	}
	for _, r := range registry {
		if r.IsFlattened(nodeType) {
			return true
		}
	}
	return false
}

// IsBlock checks if this node type is a code block.
func (r *Rules) IsBlock(nodeType string) bool {
	if r == nil {
		return false
	}
	if len(r.blocksSet) > 0 {
		_, ok := r.blocksSet[nodeType]
		return ok
	}
	return slices.Contains(r.Blocks, nodeType)
}

// IsClause reports whether nodeType is a clause wrapper in a control-flow construct.
func (r *Rules) IsClause(nodeType string) bool {
	if r == nil || nodeType == "" {
		return false
	}
	if len(r.clausesSet) > 0 {
		_, ok := r.clausesSet[nodeType]
		return ok
	}
	return slices.Contains(r.Clauses, nodeType)
}

// IsClause reports whether nodeType is configured as a clause wrapper in any language rule set.
func IsClause(nodeType string) bool {
	for _, r := range registry {
		if r.IsClause(nodeType) {
			return true
		}
	}
	return false
}

// IsCaseClause reports whether nodeType is a branch or pattern arm in a switch/match/select statement.
func (r *Rules) IsCaseClause(nodeType string) bool {
	if r == nil || nodeType == "" {
		return false
	}
	if len(r.caseClausesSet) > 0 {
		_, ok := r.caseClausesSet[nodeType]
		return ok
	}
	return slices.Contains(r.CaseClauses, nodeType)
}

// IsWrapper reports whether nodeType is a syntactic wrapper (e.g. parentheses, generics, subscripts).
func (r *Rules) IsWrapper(nodeType string) bool {
	if r == nil || nodeType == "" {
		return false
	}
	if len(r.wrappersSet) > 0 {
		_, ok := r.wrappersSet[nodeType]
		return ok
	}
	if len(r.Wrappers) > 0 {
		return slices.Contains(r.Wrappers, nodeType)
	}
	return false
}

// Alias returns the replacement node type if one exists for the label or node type.
func (r *Rules) Alias(nodeType, label string) (string, bool) {
	if r == nil || len(r.Aliased) == 0 {
		return "", false
	}
	if label != "" {
		if a, ok := r.Aliased[label]; ok {
			return a, true
		}
	}
	if a, ok := r.Aliased[nodeType]; ok {
		return a, true
	}
	return "", false
}

// IsDelimiter reports whether nodeType or label is a delimiter token (semicolon or comma).
func (r *Rules) IsDelimiter(nodeType, label string) bool {
	return label == ";" || label == "," || nodeType == "semicolon" || nodeType == "comma" || nodeType == "_automatic_semicolon"
}

// IsOperatorLiteral reports whether nodeType is an aliased operator literal.
func (r *Rules) IsOperatorLiteral(nodeType string) bool {
	if nodeType == "" {
		return false
	}
	return strings.HasSuffix(nodeType, "_operator_literal")
}

// IsLogicalOperator reports whether nodeType is an aliased logical operator literal (&&, ||, and, or, ??).
func (r *Rules) IsLogicalOperator(nodeType string) bool {
	return nodeType == "logical_operator_literal"
}

// IsSentinel reports whether label is a built-in sentinel identifier (like NULL, None, or undefined).
func (r *Rules) IsSentinel(label string) bool {
	if r == nil || label == "" {
		return false
	}
	if len(r.sentinelsSet) > 0 {
		_, ok := r.sentinelsSet[label]
		return ok
	}
	return slices.Contains(r.Sentinels, label)
}

// IsSentinel reports whether label is a sentinel in any language rule set.
func IsSentinel(label string) bool {
	if label == "" {
		return false
	}
	for _, r := range registry {
		if r.IsSentinel(label) {
			return true
		}
	}
	return false
}

// DefaultRootType returns the top-level root AST node type for the language.
func (r *Rules) DefaultRootType() string {
	if r != nil && len(r.Scaffolding) > 0 {
		return r.Scaffolding[0]
	}
	return ""
}

// IsComment reports whether nodeType is configured as a comment in any language rule set.
func IsComment(nodeType string) bool {
	for _, r := range registry {
		if r.IsComment(nodeType) {
			return true
		}
	}
	return false
}

// IsDeclarator reports whether nodeType is configured as a declarator in any language rule set.
func IsDeclarator(nodeType string) bool {
	for _, r := range registry {
		if r.IsDeclarator(nodeType) {
			return true
		}
	}
	return false
}

// IsImplementation reports whether nodeType is configured as an implementation in any language rule set.
func IsImplementation(nodeType string) bool {
	for _, r := range registry {
		if r.IsImplementation(nodeType) {
			return true
		}
	}
	return false
}

// IsOuterDocCommentMarker reports whether nodeType marks an outer doc comment in any language rule set.
func IsOuterDocCommentMarker(nodeType string) bool {
	for _, r := range registry {
		if r.IsOuterDocCommentMarker(nodeType) {
			return true
		}
	}
	return false
}

// IsInnerDocCommentMarker reports whether nodeType marks an inner doc comment in any language rule set.
func IsInnerDocCommentMarker(nodeType string) bool {
	for _, r := range registry {
		if r.IsInnerDocCommentMarker(nodeType) {
			return true
		}
	}
	return false
}

// IsExplicitDocDeclaration reports whether nodeType only binds explicit outer doc comments as "doc" in any language rule set.
func IsExplicitDocDeclaration(nodeType string) bool {
	for _, r := range registry {
		if r.IsExplicitDocDeclaration(nodeType) {
			return true
		}
	}
	return false
}

// IsDeclaration reports whether nodeType is configured as a declaration in any language rule set.
func IsDeclaration(nodeType string) bool {
	for _, r := range registry {
		if r.IsDeclaration(nodeType) {
			return true
		}
	}
	return false
}

// IsLocalVarDeclaration reports whether nodeType is configured as a local variable declaration in any language rule set.
func IsLocalVarDeclaration(nodeType string) bool {
	for _, r := range registry {
		if r.IsLocalVarDeclaration(nodeType) {
			return true
		}
	}
	return false
}

// IsImport reports whether nodeType is configured as an import in any language rule set.
func IsImport(nodeType string) bool {
	for _, r := range registry {
		if r.IsImport(nodeType) {
			return true
		}
	}
	return false
}

// IsAssignment reports whether nodeType is configured as an assignment in any language rule set.
func IsAssignment(nodeType string) bool {
	for _, r := range registry {
		if r.IsAssignment(nodeType) {
			return true
		}
	}
	return false
}

// IsIdentifier reports whether nodeType is configured as an identifier in any language rule set.
func IsIdentifier(nodeType string) bool {
	for _, r := range registry {
		if r.IsIdentifier(nodeType) {
			return true
		}
	}
	return false
}

// IsScaffolding reports whether nodeType is configured as scaffolding in any language rule set.
func IsScaffolding(nodeType string) bool {
	for _, r := range registry {
		if r.IsScaffolding(nodeType) {
			return true
		}
	}
	return false
}

// IsBlock reports whether nodeType is configured as a block in any language rule set.
func IsBlock(nodeType string) bool {
	for _, r := range registry {
		if r.IsBlock(nodeType) {
			return true
		}
	}
	return false
}

// IsCaseClause reports whether nodeType is configured as a case clause in any language rule set.
func IsCaseClause(nodeType string) bool {
	for _, r := range registry {
		if r.IsCaseClause(nodeType) {
			return true
		}
	}
	return false
}

// IsWrapper reports whether nodeType is configured as a wrapper in any language rule set.
func IsWrapper(nodeType string) bool {
	for _, r := range registry {
		if r.IsWrapper(nodeType) {
			return true
		}
	}
	return false
}

// IsOperatorLiteral reports whether nodeType is configured as an operator literal in any language rule set.
func IsOperatorLiteral(nodeType string) bool {
	return defaultRules.IsOperatorLiteral(nodeType)
}

// IsLogicalOperator reports whether nodeType is configured as a logical operator literal in any language rule set.
func IsLogicalOperator(nodeType string) bool {
	return defaultRules.IsLogicalOperator(nodeType)
}

// IsKeyword reports whether nodeType or label is configured as a keyword in any language rule set.
func IsKeyword(nodeType, label string) bool {
	if (nodeType == "" && label == "") || IsIdentifier(nodeType) {
		return false
	}
	for _, r := range registry {
		if r.IsKeyword(nodeType, label) {
			return true
		}
	}
	return false
}

// IsPunctuation reports whether a string is a structural punctuation token (braces, brackets, parentheses, delimiters).
func (r *Rules) IsPunctuation(token string) bool {
	switch token {
	case "}", "};", "],", "]", ")", ");", "},", "{", "begin", "end", ";", ",", "(", "[", ":", "->", "=>", "\"", "'", "`", "#", "@":
		return true
	}
	if r == nil || token == "" {
		return false
	}
	return r.IsIgnored(token, token) || r.IsDelimiter(token, token)
}

// IsPunctuation reports whether a string is a structural punctuation token in any language rule set.
func IsPunctuation(token string) bool {
	switch token {
	case "}", "};", "],", "]", ")", ");", "},", "{", "begin", "end", ";", ",", "(", "[", ":", "->", "=>", "\"", "'", "`", "#", "@":
		return true
	}
	for _, r := range registry {
		if r.IsPunctuation(token) {
			return true
		}
	}
	return false
}

// IsDelimiter reports whether nodeType or label is a delimiter token (semicolon or comma).
func IsDelimiter(nodeType, label string) bool {
	return label == ";" || label == "," || nodeType == "semicolon" || nodeType == "comma" || nodeType == "_automatic_semicolon"
}

// IsContainer reports whether nodeType wraps children (block, wrapper, unordered, or indexed).
func (r *Rules) IsContainer(nodeType string) bool {
	if r == nil || nodeType == "" {
		return false
	}
	return r.IsWrapper(nodeType) || r.IsBlock(nodeType) || r.IsUnordered(nodeType) || r.IsIndexed(nodeType) || r.IsDelimitedContainer(nodeType)
}

// IsContainer reports whether any registered language treats nodeType as a container.
func IsContainer(nodeType string) bool {
	for _, r := range registry {
		if r.IsContainer(nodeType) {
			return true
		}
	}
	return false
}

// IsOpeningDelimiter checks if token marks the start of a block, wrapper, or parameter list.
func (r *Rules) IsOpeningDelimiter(token string) bool {
	if token == "" {
		return false
	}
	if r == nil {
		_, ok := defaultOpeningDelimitersSet[token]
		return ok
	}
	if len(r.openingDelimitersSet) > 0 {
		_, ok := r.openingDelimitersSet[token]
		return ok
	}
	if len(r.OpeningDelimiters) > 0 {
		return slices.Contains(r.OpeningDelimiters, token)
	}
	_, ok := defaultOpeningDelimitersSet[token]
	return ok
}

// IsOpeningDelimiter checks if token opens a container under any registered language rules.
func IsOpeningDelimiter(token string) bool {
	if token == "" {
		return false
	}
	for _, r := range registry {
		if r.IsOpeningDelimiter(token) {
			return true
		}
	}
	_, ok := defaultOpeningDelimitersSet[token]
	return ok
}

// IsClosingDelimiter checks if token marks the end of an enclosed body or argument list.
func (r *Rules) IsClosingDelimiter(token string) bool {
	if token == "" {
		return false
	}
	if r == nil {
		_, ok := defaultClosingDelimitersSet[token]
		return ok
	}
	if len(r.closingDelimitersSet) > 0 {
		_, ok := r.closingDelimitersSet[token]
		return ok
	}
	if len(r.ClosingDelimiters) > 0 {
		return slices.Contains(r.ClosingDelimiters, token)
	}
	_, ok := defaultClosingDelimitersSet[token]
	return ok
}

// IsClosingDelimiter checks if token closes a container under any registered language rules.
func IsClosingDelimiter(token string) bool {
	if token == "" {
		return false
	}
	for _, r := range registry {
		if r.IsClosingDelimiter(token) {
			return true
		}
	}
	_, ok := defaultClosingDelimitersSet[token]
	return ok
}

// IsTrailingSeparator checks if token acts as a delimiter between sibling items in lists or match arms.
func (r *Rules) IsTrailingSeparator(token string) bool {
	if token == "" {
		return false
	}
	if r == nil {
		_, ok := defaultSeparatorsSet[token]
		return ok
	}
	if len(r.separatorsSet) > 0 {
		_, ok := r.separatorsSet[token]
		return ok
	}
	if len(r.Separators) > 0 {
		return slices.Contains(r.Separators, token)
	}
	_, ok := defaultSeparatorsSet[token]
	return ok
}

// IsTrailingSeparator checks if token is an item separator in any registered language.
func IsTrailingSeparator(token string) bool {
	if token == "" {
		return false
	}
	for _, r := range registry {
		if r.IsTrailingSeparator(token) {
			return true
		}
	}
	_, ok := defaultSeparatorsSet[token]
	return ok
}

// IsCall reports whether nodeType is configured as a call in any language rule set.
func IsCall(nodeType string) bool {
	for _, r := range registry {
		if r.IsCall(nodeType) {
			return true
		}
	}
	return false
}

// IsIndexed reports whether nodeType is configured as an indexed container in any language rule set.
func IsIndexed(nodeType string) bool {
	for _, r := range registry {
		if r.IsIndexed(nodeType) {
			return true
		}
	}
	return false
}

// IsSlice reports whether nodeType is configured as a slice node in any language rule set.
func IsSlice(nodeType string) bool {
	for _, r := range registry {
		if r.IsSlice(nodeType) {
			return true
		}
	}
	return false
}

// IsDelimitedContainer reports whether nodeType is a delimited container in any registered language.
func IsDelimitedContainer(nodeType string) bool {
	if nodeType == "" {
		return false
	}
	for _, r := range registry {
		if r.IsDelimitedContainer(nodeType) {
			return true
		}
	}
	return false
}

// IsSelector reports whether nodeType is a selector/field access in any registered language.
func IsSelector(nodeType string) bool {
	if nodeType == "" {
		return false
	}
	for _, r := range registry {
		if r.IsSelector(nodeType) {
			return true
		}
	}
	return false
}

// IsContainerDeclaration reports whether nodeType is configured as a container declaration in any language rule set.
func IsContainerDeclaration(nodeType string) bool {
	if nodeType == "" {
		return false
	}
	for _, r := range registry {
		if r.IsContainerDeclaration(nodeType) {
			return true
		}
	}
	return false
}

// IsClosure reports whether nodeType is configured as a closure in any language rule set.
func IsClosure(nodeType string) bool {
	if nodeType == "" {
		return false
	}
	for _, r := range registry {
		if r.IsClosure(nodeType) {
			return true
		}
	}
	return false
}

// IsType reports whether nodeType is a type annotation or type expression in any language rule set.
func IsType(nodeType string) bool {
	if nodeType == "" {
		return false
	}
	for _, r := range registry {
		if r.IsType(nodeType) {
			return true
		}
	}
	return false
}

// IsJumpStatement reports whether nodeType is configured as a jump statement in any language rule set.
func IsJumpStatement(nodeType string) bool {
	if nodeType == "" {
		return false
	}
	for _, r := range registry {
		if r.IsJumpStatement(nodeType) {
			return true
		}
	}
	return defaultRules.IsJumpStatement(nodeType)
}

// IsAttribute reports whether nodeType is configured as an attribute or decorator in any language rule set.
func IsAttribute(nodeType string) bool {
	if nodeType == "" {
		return false
	}
	for _, r := range registry {
		if r.IsAttribute(nodeType) {
			return true
		}
	}
	return false
}

// IsExpression reports whether nodeType represents an expression node.
func (r *Rules) IsExpression(nodeType string) bool {
	if nodeType == "" {
		return false
	}
	if r != nil {
		if len(r.expressionsSet) > 0 {
			if _, ok := r.expressionsSet[nodeType]; ok {
				return true
			}
		} else if slices.Contains(r.Expressions, nodeType) {
			return true
		}
		if r.IsCall(nodeType) || r.IsIndexed(nodeType) {
			return true
		}
	}
	return strings.HasSuffix(nodeType, "_expression") ||
		strings.HasSuffix(nodeType, "_operator") ||
		nodeType == "expression" ||
		nodeType == "binary" ||
		nodeType == "unary"
}

// IsExpression reports whether nodeType is configured as an expression in any language rule set.
func IsExpression(nodeType string) bool {
	if nodeType == "" {
		return false
	}
	if strings.HasSuffix(nodeType, "_expression") ||
		strings.HasSuffix(nodeType, "_operator") ||
		nodeType == "expression" ||
		nodeType == "binary" ||
		nodeType == "unary" {
		return true
	}
	for _, r := range registry {
		if r.IsExpression(nodeType) {
			return true
		}
	}
	return defaultRules.IsExpression(nodeType)
}

// IsExpressionStatement reports whether nodeType represents an expression statement.
func (r *Rules) IsExpressionStatement(nodeType string) bool {
	return nodeType == "expression_statement"
}

// IsExpressionStatement reports whether nodeType represents an expression statement.
func IsExpressionStatement(nodeType string) bool {
	return nodeType == "expression_statement"
}

// IsStatement reports whether nodeType represents a statement or statement-level declaration.
func (r *Rules) IsStatement(nodeType string) bool {
	if nodeType == "" {
		return false
	}
	if r != nil {
		if r.statementsSet != nil {
			if _, ok := r.statementsSet[nodeType]; ok {
				return true
			}
		} else if slices.Contains(r.Statements, nodeType) {
			return true
		}
		if r.IsJumpStatement(nodeType) || r.IsAssignment(nodeType) || r.IsLocalVarDeclaration(nodeType) {
			return true
		}
		return strings.HasSuffix(nodeType, "_statement") || nodeType == "statement"
	}
	return IsStatement(nodeType)
}

// IsStatement reports whether nodeType represents a statement in any language rule set.
func IsStatement(nodeType string) bool {
	if nodeType == "" {
		return false
	}
	if strings.HasSuffix(nodeType, "_statement") || nodeType == "statement" {
		return true
	}
	for _, r := range registry {
		if r.IsStatement(nodeType) {
			return true
		}
	}
	return defaultRules.IsStatement(nodeType)
}

var registry = map[string]*Rules{
	"c":          cRules,
	"cpp":        cppRules,
	"go":         golangRules,
	"java":       javaRules,
	"javascript": javascriptRules,
	"lua":        luaRules,
	"python":     pythonRules,
	"rust":       rustRules,
	"tsx":        tsxRules,
	"typescript": typescriptRules,
	"zig":        zigRules,
}

var defaultRules = &Rules{}

// Get returns the compiled AST rules for a language, or a default empty rule set if none exist.
func Get(lang string) *Rules {
	if r, ok := registry[lang]; ok && r != nil {
		return r
	}
	return defaultRules
}

func init() {
	defaultRules.CompileSets()
	for _, r := range registry {
		r.CompileSets()
	}
}
