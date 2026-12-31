package rules

import (
	"testing"
)

func TestRulesAliased(t *testing.T) {
	tests := []struct {
		lang      string
		operators []string
	}{
		{
			lang: "go",
			operators: []string{
				"+", "-", "*", "/", "%",
				"==", "!=", "<", "<=", ">", ">=",
				"&&", "||",
				"=", ":=", "+=", "-=", "*=", "/=", "%=",
				"&", "|", "^", "<<", ">>", "&^",
				"!", "<-", "++", "--",
			},
		},
		{
			lang: "python",
			operators: []string{
				"==", "<=", ">=", "!=", "<", ">", "<>",
				"and", "or",
				"=", "-=", "+=", "*=", "/=", "//=", "%=", "**=",
				"is", "is not",
				"+", "-", "*", "/", "//", "%", "**",
				"&", "|", "^", "<<", ">>",
				"not",
			},
		},
		{
			lang: "javascript",
			operators: []string{
				"+", "-", "*", "/", "%", "**",
				"==", "!=", "===", "!==", "<", "<=", ">", ">=",
				"&&", "||", "??",
				"=", "+=", "-=", "*=", "/=", "%=", "**=",
				"&&=", "||=", "??=",
				"&", "|", "^", "<<", ">>", ">>>",
				"!", "~", "++", "--", "?",
				"=>",
				"/>", "</",
			},
		},
		{
			lang: "typescript",
			operators: []string{
				"+", "-", "*", "/", "%", "**",
				"==", "!=", "===", "!==", "<", "<=", ">", ">=",
				"&&", "||", "??",
				"=", "+=", "-=", "*=", "/=", "%=", "**=",
				"&&=", "||=", "??=",
				"&", "|", "^", "<<", ">>", ">>>",
				"!", "~", "++", "--", "?",
			},
		},
		{
			lang: "zig",
			operators: []string{
				"+", "-", "*", "/", "%",
				"+%", "-%", "*%",
				"+|", "-|", "*|", "<<|",
				"++", "**", "..", "...",
				"==", "!=", "<", "<=", ">", ">=",
				"and", "or", "orelse",
				"=", "+=", "-=", "*=", "/=", "%=",
				"+%=", "-%=", "*%=",
				"+|=", "-|=", "*|=", "<<|=",
				"&", "|", "^", "<<", ">>",
				"!", ".?", ".*",
			},
		},
		{
			lang: "tsx",
			operators: []string{
				"+", "-", "*", "/", "%", "**",
				"==", "!=", "===", "!==", "<", "<=", ">", ">=",
				"&&", "||", "??",
				"=", "+=", "-=", "*=", "/=", "%=", "**=",
				"&&=", "||=", "??=",
				"&", "|", "^", "<<", ">>", ">>>",
				"!", "~", "++", "--", "?",
				"=>",
				"/>", "</",
			},
		},
		{
			lang: "rust",
			operators: []string{
				"+", "-", "*", "/", "%",
				"==", "!=", "<", "<=", ">", ">=",
				"&&", "||", "!", "?",
				"=", "+=", "-=", "*=", "/=", "%=", "^=", "&=", "|=", "<<=", ">>=",
				"&", "|", "^", "<<", ">>",
				"..", "..=",
			},
		},
		{
			lang: "c",
			operators: []string{
				"+", "-", "*", "/", "%",
				"==", "!=", "<", "<=", ">", ">=",
				"&&", "||", "!", "?",
				"=", "+=", "-=", "*=", "/=", "%=", "&=", "|=", "^=", "<<=", ">>=",
				"&", "|", "^", "~", "<<", ">>",
				"++", "--",
			},
		},
		{
			lang: "cpp",
			operators: []string{
				"+", "-", "*", "/", "%",
				"==", "!=", "<", "<=", ">", ">=",
				"&&", "||", "!", "?",
				"=", "+=", "-=", "*=", "/=", "%=", "&=", "|=", "^=", "<<=", ">>=",
				"&", "|", "^", "~", "<<", ">>",
				"++", "--",
			},
		},
		{
			lang: "java",
			operators: []string{
				"+", "-", "*", "/", "%",
				"==", "!=", "<", "<=", ">", ">=",
				"&&", "||", "!", "?",
				"=", "+=", "-=", "*=", "/=", "%=", "&=", "|=", "^=", "<<=", ">>=", ">>>=",
				"&", "|", "^", "~", "<<", ">>", ">>>",
				"++", "--",
			},
		},
		{
			lang: "lua",
			operators: []string{
				"+", "-", "*", "/", "//", "%", "^",
				"==", "~=", "<", "<=", ">", ">=",
				"and", "or", "not",
				"=",
				"&", "|", "~", "<<", ">>",
				"..", "#",
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.lang, func(t *testing.T) {
			rules := Get(tt.lang)
			if rules == nil {
				t.Fatalf("rules for %s not loaded", tt.lang)
			}

			for _, op := range tt.operators {
				alias, ok := rules.Aliased[op]
				if !ok {
					t.Errorf("expected operator %q to be aliased, but it was not", op)
				}
				if alias == "" {
					t.Errorf("expected non-empty alias for operator %q", op)
				}
			}

			if len(rules.Scaffolding) == 0 {
				t.Errorf("expected non-empty scaffolding list for %s", tt.lang)
			}
		})
	}
}

func TestRulesDefaultRootType(t *testing.T) {
	var nilRules *Rules
	if got := nilRules.DefaultRootType(); got != "" {
		t.Errorf("nilRules.DefaultRootType() = %q, want empty", got)
	}

	emptyRules := &Rules{}
	if got := emptyRules.DefaultRootType(); got != "" {
		t.Errorf("emptyRules.DefaultRootType() = %q, want empty", got)
	}

	r := &Rules{
		Scaffolding: []string{"source_file", "block"},
	}
	if got := r.DefaultRootType(); got != "source_file" {
		t.Errorf("r.DefaultRootType() = %q, want %q", got, "source_file")
	}

	for _, lang := range []string{"go", "python", "javascript", "typescript", "c", "cpp", "rust", "zig", "java", "lua"} {
		lr := Get(lang)
		if lr == nil {
			t.Fatalf("Get(%q) = nil", lang)
		}
		if got := lr.DefaultRootType(); got == "" {
			t.Errorf("Get(%q).DefaultRootType() = empty, want non-empty root type", lang)
		}
	}
}

func TestRulesUnordered(t *testing.T) {
	r := &Rules{
		Unordered: []string{"object", "start_tag"},
	}
	if len(r.Unordered) != 2 {
		t.Fatalf("expected 2 unordered entries, got %d", len(r.Unordered))
	}
	if r.Unordered[0] != "object" || r.Unordered[1] != "start_tag" {
		t.Errorf("unexpected unordered entries: %v", r.Unordered)
	}
}

func TestRulesPairs(t *testing.T) {
	r := &Rules{
		Pairs: []string{"pair", "key_value_pair"},
	}
	if len(r.Pairs) != 2 {
		t.Fatalf("expected 2 pairs entries, got %d", len(r.Pairs))
	}
	if r.Pairs[0] != "pair" || r.Pairs[1] != "key_value_pair" {
		t.Errorf("unexpected pairs entries: %v", r.Pairs)
	}
}

func TestRulesAreTypesEquivalent(t *testing.T) {
	r := &Rules{
		EquivalentTypes: [][]string{
			{"function_declaration", "function_definition", "variable_declaration"},
			{"if_statement", "elseif_statement"},
		},
	}

	if !r.AreTypesEquivalent("function_declaration", "variable_declaration") {
		t.Errorf("expected function_declaration and variable_declaration to be equivalent")
	}
	if !r.AreTypesEquivalent("if_statement", "elseif_statement") {
		t.Errorf("expected if_statement and elseif_statement to be equivalent")
	}
	if r.AreTypesEquivalent("function_declaration", "if_statement") {
		t.Errorf("expected function_declaration and if_statement NOT to be equivalent")
	}
	if !r.AreTypesEquivalent("same", "same") {
		t.Errorf("expected same types to be equivalent")
	}
}

func TestRulesFieldRoles(t *testing.T) {
	r := &Rules{
		FieldRoles: map[string]FieldRole{
			"function": RoleCallee,
			"operand":  RoleReceiver,
			"field":    RoleMember,
			"value":    RoleAssignedValue,
			"left":     RoleAssignTarget,
			"key":      RolePairKey,
			"name":     RoleAssignTarget | RolePairKey,
			"custom":   RoleReceiver | RoleAssignedValue,
		},
	}

	t.Run("field roles lookup", func(t *testing.T) {
		if got := r.FieldRole("function"); got != RoleCallee {
			t.Errorf("FieldRole(function) = %v, want %v", got, RoleCallee)
		}
		if got := r.FieldRole("operand"); got != RoleReceiver {
			t.Errorf("FieldRole(operand) = %v, want %v", got, RoleReceiver)
		}
		if got := r.FieldRole("field"); got != RoleMember {
			t.Errorf("FieldRole(field) = %v, want %v", got, RoleMember)
		}
		if got := r.FieldRole("value"); got != RoleAssignedValue {
			t.Errorf("FieldRole(value) = %v, want %v", got, RoleAssignedValue)
		}
		if got := r.FieldRole("left"); got != RoleAssignTarget {
			t.Errorf("FieldRole(left) = %v, want %v", got, RoleAssignTarget)
		}
		if got := r.FieldRole("key"); got != RolePairKey {
			t.Errorf("FieldRole(key) = %v, want %v", got, RolePairKey)
		}
		if got := r.FieldRole("unknown"); got != RoleNone {
			t.Errorf("FieldRole(unknown) = %v, want %v", got, RoleNone)
		}
	})

	t.Run("predicates", func(t *testing.T) {
		if !r.IsCalleeField("function") {
			t.Errorf("IsCalleeField(function) = false, want true")
		}
		if r.IsCalleeField("operand") {
			t.Errorf("IsCalleeField(operand) = true, want false")
		}
		if !r.IsReceiverField("operand") {
			t.Errorf("IsReceiverField(operand) = false, want true")
		}
		if !r.IsMemberField("field") {
			t.Errorf("IsMemberField(field) = false, want true")
		}
		if !r.IsAssignedValueField("value") {
			t.Errorf("IsAssignedValueField(value) = false, want true")
		}
		if !r.IsAssignTargetField("left") {
			t.Errorf("IsAssignTargetField(left) = false, want true")
		}
		if !r.IsPairKeyField("key") {
			t.Errorf("IsPairKeyField(key) = false, want true")
		}
		if !r.IsAssignTargetField("name") || !r.IsPairKeyField("name") {
			t.Errorf("name should satisfy both assign target and pair key")
		}
		if (r.FieldRole("name") & r.FieldRole("left")) == RoleNone {
			t.Errorf("name and left should share RoleAssignTarget in bitmask intersection")
		}
		if !r.IsReceiverField("custom") || !r.IsAssignedValueField("custom") {
			t.Errorf("custom should satisfy both receiver and assigned value")
		}
	})

	t.Run("nil receiver safe", func(t *testing.T) {
		var nilR *Rules
		if nilR.FieldRole("function") != RoleNone {
			t.Errorf("nil Rules FieldRole = %v, want %v", nilR.FieldRole("function"), RoleNone)
		}
		if nilR.IsCalleeField("function") {
			t.Errorf("nil Rules IsCalleeField = true, want false")
		}
		if nilR.IsReceiverField("operand") {
			t.Errorf("nil Rules IsReceiverField = true, want false")
		}
		if nilR.IsMemberField("field") {
			t.Errorf("nil Rules IsMemberField = true, want false")
		}
		if nilR.IsAssignedValueField("value") {
			t.Errorf("nil Rules IsAssignedValueField = true, want false")
		}
	})
}

func TestRulesHelperMethods(t *testing.T) {
	newSampleRules := func() *Rules {
		return &Rules{
			Ignored:            []string{"comment", ";"},
			Keywords:           []string{"func", "return"},
			Identifiers:        []string{"identifier"},
			Aliased:            map[string]string{"type_alias": "aliased_type", "label_val": "aliased_label"},
			Unordered:          []string{"object", "hash"},
			Flattened:          []string{"string_literal"},
			Blocks:             []string{"block", "compound_statement"},
			Calls:              []string{"call_expression"},
			Indexed:            []string{"subscript_expression", "index_expression"},
			Tags:               []string{"element", "jsx_element", "start_tag", "jsx_opening_element"},
			Declarators:        []string{"function_declarator", "init_declarator"},
			Implementations:    []string{"impl_item"},
			SelectorDelimiters: map[string]string{"method_index_expression": ":"},
			EquivalentTypes: [][]string{
				{"function_declaration", "function_definition", "variable_declaration"},
				{"assignment_statement", "variable_declaration"},
			},
		}
	}

	t.Run("compiled sets", func(t *testing.T) {
		r := newSampleRules()
		r.CompileSets()

		if !r.IsIgnored("comment", "") {
			t.Errorf("IsIgnored(comment) = false, want true")
		}
		if !r.IsIgnored("other", ";") {
			t.Errorf("IsIgnored(other, ;) = false, want true")
		}
		if r.IsIgnored("node", "val") {
			t.Errorf("IsIgnored(node, val) = true, want false")
		}

		if !r.IsKeyword("func", "") {
			t.Errorf("IsKeyword(func) = false, want true")
		}
		if !r.IsKeyword("other", "return") {
			t.Errorf("IsKeyword(other, return) = false, want true")
		}
		if r.IsKeyword("identifier", "return") {
			t.Errorf("IsKeyword(identifier, return) = true, want false")
		}
		if r.IsKeyword("node", "val") {
			t.Errorf("IsKeyword(node, val) = true, want false")
		}

		if !r.IsUnordered("object") {
			t.Errorf("IsUnordered(object) = false, want true")
		}
		if r.IsUnordered("array") {
			t.Errorf("IsUnordered(array) = true, want false")
		}

		if !r.IsFlattened("string_literal") {
			t.Errorf("IsFlattened(string_literal) = false, want true")
		}
		if r.IsFlattened("other") {
			t.Errorf("IsFlattened(other) = true, want false")
		}

		if !r.IsBlock("compound_statement") {
			t.Errorf("IsBlock(compound_statement) = false, want true")
		}
		if r.IsBlock("other") {
			t.Errorf("IsBlock(other) = true, want false")
		}

		if !r.IsCall("call_expression") {
			t.Errorf("IsCall(call_expression) = false, want true")
		}
		if r.IsCall("other") {
			t.Errorf("IsCall(other) = true, want false")
		}

		if !r.IsIndexed("subscript_expression") || !r.IsIndexed("index_expression") {
			t.Errorf("IsIndexed(subscript_expression/index_expression) = false, want true")
		}
		if r.IsIndexed("other") {
			t.Errorf("IsIndexed(other) = true, want false")
		}

		if !r.IsTag("element") || !r.IsTag("jsx_element") || !r.IsTag("start_tag") || !r.IsTag("jsx_opening_element") || r.IsTag("other") {
			t.Errorf("IsTag failed in compiled sets")
		}

		if !r.IsDeclarator("function_declarator") || !r.IsDeclarator("init_declarator") || r.IsDeclarator("other") {
			t.Errorf("IsDeclarator failed in compiled sets")
		}

		if !r.IsImplementation("impl_item") || r.IsImplementation("other") {
			t.Errorf("IsImplementation failed in compiled sets")
		}
		if got := r.SelectorDelimiter("method_index_expression"); got != ":" {
			t.Errorf("SelectorDelimiter(method_index_expression) = %q, want %q", got, ":")
		}
		if got := r.SelectorDelimiter("other"); got != "." {
			t.Errorf("SelectorDelimiter(other) = %q, want %q", got, ".")
		}

		if !r.AreTypesEquivalent("function_declaration", "variable_declaration") {
			t.Errorf("AreTypesEquivalent(function_declaration, variable_declaration) = false, want true")
		}
		if !r.AreTypesEquivalent("assignment_statement", "variable_declaration") {
			t.Errorf("AreTypesEquivalent(assignment_statement, variable_declaration) = false, want true")
		}
		if r.AreTypesEquivalent("function_declaration", "assignment_statement") {
			t.Errorf("AreTypesEquivalent(function_declaration, assignment_statement) = true, want false")
		}

		if got, ok := r.Alias("type_alias", ""); !ok || got != "aliased_type" {
			t.Errorf("Alias(type_alias, \"\") = (%q, %v), want (\"aliased_type\", true)", got, ok)
		}
		if got, ok := r.Alias("other", "label_val"); !ok || got != "aliased_label" {
			t.Errorf("Alias(other, label_val) = (%q, %v), want (\"aliased_label\", true)", got, ok)
		}
		if _, ok := r.Alias("other", "unknown"); ok {
			t.Errorf("Alias(other, unknown) returned ok = true, want false")
		}
	})

	t.Run("uncompiled fallback", func(t *testing.T) {
		r := newSampleRules()

		if !r.IsIgnored("comment", "") || !r.IsIgnored("other", ";") || r.IsIgnored("node", "val") {
			t.Errorf("IsIgnored uncompiled fallback failed")
		}
		if !r.IsKeyword("func", "") || !r.IsKeyword("other", "return") || r.IsKeyword("identifier", "return") || r.IsKeyword("node", "val") {
			t.Errorf("IsKeyword uncompiled fallback failed")
		}
		if !r.IsUnordered("object") || r.IsUnordered("array") {
			t.Errorf("IsUnordered uncompiled fallback failed")
		}
		if !r.IsFlattened("string_literal") || r.IsFlattened("other") {
			t.Errorf("IsFlattened uncompiled fallback failed")
		}
		if !r.IsBlock("compound_statement") || r.IsBlock("other") {
			t.Errorf("IsBlock uncompiled fallback failed")
		}
		if !r.IsCall("call_expression") || r.IsCall("other") {
			t.Errorf("IsCall uncompiled fallback failed")
		}
		if !r.IsIndexed("subscript_expression") || r.IsIndexed("other") {
			t.Errorf("IsIndexed uncompiled fallback failed")
		}
		if !r.IsTag("element") || !r.IsTag("jsx_element") || !r.IsTag("start_tag") || !r.IsTag("jsx_opening_element") || r.IsTag("other") {
			t.Errorf("IsTag uncompiled fallback failed")
		}
		if !r.IsDeclarator("function_declarator") || !r.IsDeclarator("init_declarator") || r.IsDeclarator("other") {
			t.Errorf("IsDeclarator uncompiled fallback failed")
		}
		if !r.IsImplementation("impl_item") || r.IsImplementation("other") {
			t.Errorf("IsImplementation uncompiled fallback failed")
		}
		if !r.AreTypesEquivalent("function_declaration", "variable_declaration") {
			t.Errorf("AreTypesEquivalent uncompiled fallback failed")
		}
		if got, ok := r.Alias("type_alias", ""); !ok || got != "aliased_type" {
			t.Errorf("Alias uncompiled fallback failed")
		}
	})

	t.Run("nil receiver safe", func(t *testing.T) {
		var r *Rules
		if r.IsIgnored("a", "b") {
			t.Errorf("nil.IsIgnored returned true")
		}
		if r.IsKeyword("a", "b") {
			t.Errorf("nil.IsKeyword returned true")
		}
		if r.IsUnordered("a") {
			t.Errorf("nil.IsUnordered returned true")
		}
		if r.IsFlattened("a") {
			t.Errorf("nil.IsFlattened returned true")
		}
		if r.IsBlock("a") {
			t.Errorf("nil.IsBlock returned true")
		}
		if r.IsCall("a") {
			t.Errorf("nil.IsCall returned true")
		}
		if r.IsDeclarator("a") {
			t.Errorf("nil.IsDeclarator returned true")
		}
		if r.IsImplementation("a") {
			t.Errorf("nil.IsImplementation returned true")
		}
		if got := r.SelectorDelimiter("method_index_expression"); got != "." {
			t.Errorf("nil.SelectorDelimiter = %q, want %q", got, ".")
		}
		var emptyR Rules
		if got := emptyR.SelectorDelimiter("method_index_expression"); got != "." {
			t.Errorf("empty.SelectorDelimiter = %q, want %q", got, ".")
		}
		if r.IsIndexed("a") {
			t.Errorf("nil.IsIndexed returned true")
		}
		if !r.AreTypesEquivalent("a", "a") {
			t.Errorf("nil.AreTypesEquivalent(a, a) returned false, want true")
		}
		if _, ok := r.Alias("a", "b"); ok {
			t.Errorf("nil.Alias returned ok = true, want false")
		}
	})

	t.Run("unknown language fallback", func(t *testing.T) {
		r := Get("nonexistent_lang")
		if r == nil {
			t.Fatalf("Get(unknown) returned nil, want non-nil defaultRules")
		}
		if r.IsDeclaration("func") {
			t.Errorf("defaultRules.IsDeclaration returned true")
		}
		if r.IsDeclarator("func") {
			t.Errorf("defaultRules.IsDeclarator returned true")
		}
		if !r.AreTypesEquivalent("a", "a") {
			t.Errorf("defaultRules.AreTypesEquivalent(a, a) returned false")
		}
		if r.AreTypesEquivalent("a", "b") {
			t.Errorf("defaultRules.AreTypesEquivalent(a, b) returned true")
		}
	})

	t.Run("package-level helpers", func(t *testing.T) {
		if !IsFlattened("raw_string_literal") {
			t.Errorf("IsFlattened(raw_string_literal) = false, want true")
		}
		if IsFlattened("nonexistent_type_xyz") {
			t.Errorf("IsFlattened(nonexistent_type_xyz) = true, want false")
		}
		if IsFlattened("") {
			t.Errorf("IsFlattened(\"\") = true, want false")
		}
		if !IsCall("call_expression") {
			t.Errorf("IsCall(call_expression) = false, want true")
		}
		if IsCall("nonexistent_call_xyz") {
			t.Errorf("IsCall(nonexistent_call_xyz) = true, want false")
		}
		if !IsDeclarator("function_declarator") {
			t.Errorf("IsDeclarator(function_declarator) = false, want true")
		}
		if IsDeclarator("nonexistent_declarator_xyz") {
			t.Errorf("IsDeclarator(nonexistent_declarator_xyz) = true, want false")
		}
		if !IsImplementation("impl_item") {
			t.Errorf("IsImplementation(impl_item) = false, want true")
		}
		if IsImplementation("nonexistent_impl_xyz") {
			t.Errorf("IsImplementation(nonexistent_impl_xyz) = true, want false")
		}
		if !IsIndexed("subscript_expression") || !IsIndexed("index_expression") {
			t.Errorf("IsIndexed(subscript_expression) = false, want true")
		}
		if IsIndexed("nonexistent_indexed_xyz") {
			t.Errorf("IsIndexed(nonexistent_indexed_xyz) = true, want false")
		}
		if !IsContainer("block") || !IsContainer("object") || !IsContainer("subscript_expression") {
			t.Errorf("IsContainer failed for valid container types")
		}
		if IsContainer("nonexistent_container_xyz") {
			t.Errorf("IsContainer(nonexistent_container_xyz) = true, want false")
		}
		if !IsOpeningDelimiter("{") || !IsOpeningDelimiter("(") || !IsOpeningDelimiter("[") {
			t.Errorf("IsOpeningDelimiter failed for standard opening delimiters")
		}
		if IsOpeningDelimiter("}") || IsOpeningDelimiter(";") {
			t.Errorf("IsOpeningDelimiter returned true for closing delimiter/separator")
		}
		if !IsClosingDelimiter("}") || !IsClosingDelimiter(")") || !IsClosingDelimiter("]") {
			t.Errorf("IsClosingDelimiter failed for standard closing delimiters")
		}
		if IsClosingDelimiter("{") || IsClosingDelimiter(";") {
			t.Errorf("IsClosingDelimiter returned true for opening delimiter/separator")
		}
		if !IsTrailingSeparator(",") || !IsTrailingSeparator(";") || !IsTrailingSeparator("=>") {
			t.Errorf("IsTrailingSeparator failed for standard separators")
		}
		if IsTrailingSeparator("{") || IsTrailingSeparator("x") {
			t.Errorf("IsTrailingSeparator returned true for non-separator")
		}
	})
}

func TestRulesIsOperatorLiteral(t *testing.T) {
	r := &Rules{}

	positive := []string{
		"arithmetic_operator_literal",
		"logical_operator_literal",
		"comparison_operator_literal",
		"assignment_operator_literal",
		"bitwise_operator_literal",
		"unary_operator_literal",
		"channel_operator_literal",
		"update_operator_literal",
		"range_operator_literal",
		"concat_operator_literal",
		"length_operator_literal",
		"null_coalescing_operator_literal",
		"ternary_operator_literal",
		"try_operator_literal",
	}

	for _, p := range positive {
		if !r.IsOperatorLiteral(p) {
			t.Errorf("r.IsOperatorLiteral(%q) = false, want true", p)
		}
		if !IsOperatorLiteral(p) {
			t.Errorf("IsOperatorLiteral(%q) = false, want true", p)
		}
	}

	negative := []string{
		"",
		"identifier",
		"field_identifier",
		"block",
		"function_declaration",
		"literal",
		"string",
		"is_operator",
		"is_not_operator",
		"not_in_operator",
	}

	for _, n := range negative {
		if r.IsOperatorLiteral(n) {
			t.Errorf("r.IsOperatorLiteral(%q) = true, want false", n)
		}
		if IsOperatorLiteral(n) {
			t.Errorf("IsOperatorLiteral(%q) = true, want false", n)
		}
	}
}

func TestRulesIsAssignment(t *testing.T) {
	r := &Rules{
		Assignments: []string{"custom_assignment"},
	}
	r.CompileSets()

	if !r.IsAssignment("custom_assignment") {
		t.Errorf("r.IsAssignment(\"custom_assignment\") = false, want true")
	}
	if r.IsAssignment("other") {
		t.Errorf("r.IsAssignment(\"other\") = true, want false")
	}

	// Uncompiled fallback path
	uncompiled := &Rules{
		Assignments: []string{"custom_assignment"},
	}
	if !uncompiled.IsAssignment("custom_assignment") {
		t.Errorf("uncompiled.IsAssignment(\"custom_assignment\") = false, want true")
	}

	// Package-level registry lookup
	if !IsAssignment("assignment_statement") { // from Go, Lua
		t.Errorf("IsAssignment(\"assignment_statement\") = false, want true")
	}
	if !IsAssignment("assignment_expression") { // from C, C++, JS, TS, Rust, Java, Zig
		t.Errorf("IsAssignment(\"assignment_expression\") = false, want true")
	}
	if !IsAssignment("augmented_assignment") { // from Python
		t.Errorf("IsAssignment(\"augmented_assignment\") = false, want true")
	}
	if IsAssignment("non_existent_node") {
		t.Errorf("IsAssignment(\"non_existent_node\") = true, want false")
	}
}

func TestRulesIsExpression(t *testing.T) {
	r := &Rules{
		Calls:   []string{"custom_call"},
		Indexed: []string{"custom_index"},
	}
	r.CompileSets()

	universal := []string{
		"binary_expression",
		"unary_expression",
		"call_expression",
		"update_expression",
		"assignment_expression",
		"binary_operator",
		"boolean_operator",
		"comparison_operator",
		"unary_operator",
		"expression",
		"binary",
		"unary",
	}

	for _, p := range universal {
		if !r.IsExpression(p) {
			t.Errorf("r.IsExpression(%q) = false, want true", p)
		}
		if !IsExpression(p) {
			t.Errorf("IsExpression(%q) = false, want true", p)
		}
	}

	custom := []string{
		"custom_call",
		"custom_index",
	}
	for _, c := range custom {
		if !r.IsExpression(c) {
			t.Errorf("r.IsExpression(%q) = false, want true", c)
		}
	}

	negative := []string{
		"",
		"expression_statement",
		"function_declaration",
		"method_declaration",
		"block",
		"short_var_declaration",
		"assignment_statement",
		"identifier",
	}

	for _, n := range negative {
		if r.IsExpression(n) {
			t.Errorf("r.IsExpression(%q) = true, want false", n)
		}
		if IsExpression(n) {
			t.Errorf("IsExpression(%q) = true, want false", n)
		}
	}
}

func TestIsIdentifier(t *testing.T) {
	tests := []struct {
		lang     string
		nodeType string
		want     bool
	}{
		{"javascript", "identifier", true},
		{"javascript", "property_identifier", true},
		{"javascript", "shorthand_property_identifier", true},
		{"javascript", "private_property_identifier", true},
		{"typescript", "property_identifier", true},
		{"tsx", "property_identifier", true},
		{"c", "identifier", true},
		{"c", "field_identifier", true},
		{"cpp", "destructor_name", true},
		{"rust", "field_identifier", true},
		{"rust", "shorthand_field_identifier", true},
		{"go", "field_identifier", true},
		{"go", "package_identifier", true},
		{"c", "comment", false},
		{"javascript", "string", false},
	}

	for _, tt := range tests {
		r := Get(tt.lang)
		if r == nil {
			t.Fatalf("Get(%q) returned nil", tt.lang)
		}
		if got := r.IsIdentifier(tt.nodeType); got != tt.want {
			t.Errorf("Get(%q).IsIdentifier(%q) = %v, want %v", tt.lang, tt.nodeType, got, tt.want)
		}
		if tt.want && !IsIdentifier(tt.nodeType) {
			t.Errorf("IsIdentifier(%q) = false, want true", tt.nodeType)
		}
	}

	var nilRules *Rules
	if nilRules.IsIdentifier("identifier") {
		t.Error("nilRules.IsIdentifier should return false")
	}
}

func TestRulesIsCaseClause(t *testing.T) {
	tests := []struct {
		lang     string
		nodeType string
		want     bool
	}{
		{"go", "expression_case", true},
		{"go", "default_case", true},
		{"go", "type_case", true},
		{"go", "communication_case", true},
		{"go", "block", false},
	}
	for _, tt := range tests {
		r := Get(tt.lang)
		if got := r.IsCaseClause(tt.nodeType); got != tt.want {
			t.Errorf("Get(%q).IsCaseClause(%q) = %v, want %v", tt.lang, tt.nodeType, got, tt.want)
		}
	}

	globalTests := []struct {
		nodeType string
		want     bool
	}{
		{"switch_case", true},
		{"case_clause", true},
		{"match_arm", true},
		{"some_random_type", false},
	}
	for _, tt := range globalTests {
		if got := IsCaseClause(tt.nodeType); got != tt.want {
			t.Errorf("IsCaseClause(%q) = %v, want %v", tt.nodeType, got, tt.want)
		}
	}

	// Uncompiled fallback uses slices.Contains.
	uncompiled := &Rules{CaseClauses: []string{"custom_case"}}
	if !uncompiled.IsCaseClause("custom_case") {
		t.Errorf("uncompiled.IsCaseClause(custom_case) = false, want true")
	}
	if uncompiled.IsCaseClause("other") {
		t.Errorf("uncompiled.IsCaseClause(other) = true, want false")
	}

	var nilR *Rules
	if nilR.IsCaseClause("expression_case") {
		t.Errorf("nilR.IsCaseClause = true, want false")
	}

	r := Get("go")
	if r.IsCaseClause("") {
		t.Errorf("r.IsCaseClause(\"\") = true, want false")
	}
}

func TestRulesIsSlice(t *testing.T) {
	tests := []struct {
		lang     string
		nodeType string
		want     bool
	}{
		{"python", "slice", true},
		{"python", "subscript", false},
		{"go", "slice_expression", true},
		{"go", "index_expression", false},
	}
	for _, tt := range tests {
		r := Get(tt.lang)
		if got := r.IsSlice(tt.nodeType); got != tt.want {
			t.Errorf("Get(%q).IsSlice(%q) = %v, want %v", tt.lang, tt.nodeType, got, tt.want)
		}
	}

	if !IsSlice("slice") || !IsSlice("slice_expression") || IsSlice("subscript") {
		t.Errorf("global IsSlice returned unexpected result")
	}

	uncompiled := &Rules{Slices: []string{"custom_slice"}}
	if !uncompiled.IsSlice("custom_slice") || uncompiled.IsSlice("other") {
		t.Errorf("uncompiled IsSlice fallback failed")
	}

	var nilR *Rules
	if nilR.IsSlice("slice") || Get("go").IsSlice("") {
		t.Errorf("nil/empty IsSlice must return false")
	}
}

func TestRulesIsSentinel(t *testing.T) {
	tests := []struct {
		lang      string
		sentinels []string
	}{
		{"c", []string{"NULL", "true", "false"}},
		{"cpp", []string{"NULL", "nullptr", "true", "false"}},
		{"go", []string{"nil", "true", "false"}},
		{"java", []string{"null", "true", "false"}},
		{"javascript", []string{"undefined", "null", "NaN", "Infinity", "true", "false"}},
		{"lua", []string{"nil", "true", "false"}},
		{"python", []string{"None", "True", "False"}},
		{"rust", []string{"None"}},
		{"tsx", []string{"undefined", "null", "NaN", "Infinity", "true", "false"}},
		{"typescript", []string{"undefined", "null", "NaN", "Infinity", "true", "false"}},
		{"zig", []string{"null", "undefined", "true", "false"}},
	}

	for _, tc := range tests {
		t.Run(tc.lang, func(t *testing.T) {
			r := Get(tc.lang)
			for _, s := range tc.sentinels {
				if !r.IsSentinel(s) {
					t.Errorf("r.IsSentinel(%q) = false, want true for %s", s, tc.lang)
				}
				if !IsSentinel(s) {
					t.Errorf("IsSentinel(%q) = false, want true", s)
				}
			}
		})
	}

	rGo := Get("go")
	if rGo.IsSentinel("foo") {
		t.Errorf("rGo.IsSentinel(foo) = true, want false")
	}
	if IsSentinel("unknown_var") {
		t.Errorf("IsSentinel(unknown_var) = true, want false")
	}

	uncompiled := &Rules{Sentinels: []string{"custom_sentinel"}}
	if !uncompiled.IsSentinel("custom_sentinel") {
		t.Errorf("uncompiled.IsSentinel(custom_sentinel) = false, want true")
	}
	if uncompiled.IsSentinel("other") {
		t.Errorf("uncompiled.IsSentinel(other) = true, want false")
	}

	var nilR *Rules
	if nilR.IsSentinel("NULL") {
		t.Errorf("nilR.IsSentinel = true, want false")
	}
}

func TestRulesDelimitersAndSeparators(t *testing.T) {
	t.Run("default fallbacks when unspecified", func(t *testing.T) {
		r := &Rules{}
		r.CompileSets()

		if !r.IsOpeningDelimiter("{") || !r.IsOpeningDelimiter("(") || !r.IsOpeningDelimiter("<") {
			t.Errorf("expected default opening delimiters")
		}
		if r.IsOpeningDelimiter("}") || r.IsOpeningDelimiter(";") {
			t.Errorf("unexpected opening delimiter match")
		}

		if !r.IsClosingDelimiter("}") || !r.IsClosingDelimiter(")") || !r.IsClosingDelimiter(">") {
			t.Errorf("expected default closing delimiters")
		}
		if r.IsClosingDelimiter("{") || r.IsClosingDelimiter(";") {
			t.Errorf("unexpected closing delimiter match")
		}

		if !r.IsTrailingSeparator(",") || !r.IsTrailingSeparator(";") || !r.IsTrailingSeparator("=>") {
			t.Errorf("expected default separators")
		}
		if r.IsTrailingSeparator("{") || r.IsTrailingSeparator("x") {
			t.Errorf("unexpected separator match")
		}
	})

	t.Run("custom compiled overrides", func(t *testing.T) {
		r := &Rules{
			OpeningDelimiters: []string{"begin", "do"},
			ClosingDelimiters: []string{"end", "done"},
			Separators:        []string{"|", "\\"},
		}
		r.CompileSets()

		if !r.IsOpeningDelimiter("begin") || !r.IsOpeningDelimiter("do") {
			t.Errorf("expected custom opening delimiter")
		}
		if r.IsOpeningDelimiter("{") {
			t.Errorf("standard opening delimiter should be overridden")
		}

		if !r.IsClosingDelimiter("end") || !r.IsClosingDelimiter("done") {
			t.Errorf("expected custom closing delimiter")
		}
		if r.IsClosingDelimiter("}") {
			t.Errorf("standard closing delimiter should be overridden")
		}

		if !r.IsTrailingSeparator("|") || !r.IsTrailingSeparator("\\") {
			t.Errorf("expected custom separator")
		}
		if r.IsTrailingSeparator(",") {
			t.Errorf("standard separator should be overridden")
		}
	})

	t.Run("uncompiled fallback with custom slices", func(t *testing.T) {
		r := &Rules{
			OpeningDelimiters: []string{"begin"},
			ClosingDelimiters: []string{"end"},
			Separators:        []string{"\\"},
		}

		if !r.IsOpeningDelimiter("begin") || r.IsOpeningDelimiter("{") {
			t.Errorf("uncompiled custom opening delimiter failed")
		}
		if !r.IsClosingDelimiter("end") || r.IsClosingDelimiter("}") {
			t.Errorf("uncompiled custom closing delimiter failed")
		}
		if !r.IsTrailingSeparator("\\") || r.IsTrailingSeparator(",") {
			t.Errorf("uncompiled custom separator failed")
		}
	})

	t.Run("nil receiver safe", func(t *testing.T) {
		var r *Rules
		if !r.IsOpeningDelimiter("{") || r.IsOpeningDelimiter("unknown") {
			t.Errorf("nil receiver opening delimiter failed")
		}
		if !r.IsClosingDelimiter("}") || r.IsClosingDelimiter("unknown") {
			t.Errorf("nil receiver closing delimiter failed")
		}
		if !r.IsTrailingSeparator(",") || r.IsTrailingSeparator("unknown") {
			t.Errorf("nil receiver separator failed")
		}
		if r.IsOpeningDelimiter("") || r.IsClosingDelimiter("") || r.IsTrailingSeparator("") {
			t.Errorf("empty string should return false")
		}
	})
}

func TestRulesIsSelector(t *testing.T) {
	t.Run("compiled sets", func(t *testing.T) {
		r := &Rules{
			Selectors: []string{"selector_expression", "field_expression"},
		}
		r.CompileSets()

		if !r.IsSelector("selector_expression") {
			t.Errorf("expected selector_expression to be recognized")
		}
		if !r.IsSelector("field_expression") {
			t.Errorf("expected field_expression to be recognized")
		}
		if r.IsSelector("binary_expression") {
			t.Errorf("unexpected match for binary_expression")
		}
		if r.IsSelector("") {
			t.Errorf("empty string should return false")
		}
	})

	t.Run("uncompiled fallback", func(t *testing.T) {
		r := &Rules{
			Selectors: []string{"member_expression", "attribute"},
		}

		if !r.IsSelector("member_expression") {
			t.Errorf("expected member_expression in uncompiled rules")
		}
		if !r.IsSelector("attribute") {
			t.Errorf("expected attribute in uncompiled rules")
		}
		if r.IsSelector("subscript") {
			t.Errorf("unexpected match for subscript")
		}
	})

	t.Run("nil receiver safe", func(t *testing.T) {
		var r *Rules
		if r.IsSelector("field_expression") {
			t.Errorf("nil receiver should return false")
		}
		if r.IsSelector("") {
			t.Errorf("empty string on nil receiver should return false")
		}
	})

	t.Run("package level IsSelector registry", func(t *testing.T) {
		knownSelectors := []string{
			"selector_expression",  // Go
			"field_expression",     // C, C++, Rust, Zig
			"member_expression",    // JS, TS, TSX
			"field_access",         // Java
			"attribute",            // Python
			"dot_index_expression", // Lua
		}
		for _, sel := range knownSelectors {
			if !IsSelector(sel) {
				t.Errorf("expected package IsSelector(%q) to be true", sel)
			}
		}

		if IsSelector("binary_expression") {
			t.Errorf("binary_expression should not be a selector")
		}
		if IsSelector("") {
			t.Errorf("empty string should return false")
		}
	})
}

func TestRustRules_SuperKeywordAndConstBlock(t *testing.T) {
	r := Get("rust")
	if !r.IsKeyword("super", "super") {
		t.Errorf("expected rust IsKeyword(\"super\", \"super\") to be true")
	}
	if !r.IsBlock("const_block") {
		t.Errorf("expected rust IsBlock(\"const_block\") to be true")
	}
}

func TestPythonAndLuaRules_TypeParamReturnTypeAndGoto(t *testing.T) {
	py := Get("python")
	if !py.IsScaffolding("type_parameter") {
		t.Errorf("expected python IsScaffolding(\"type_parameter\") to be true")
	}
	if !py.IsWrapper("type_parameter") {
		t.Errorf("expected python IsWrapper(\"type_parameter\") to be true")
	}
	if !py.IsDelimitedContainer("type_parameter") {
		t.Errorf("expected python IsDelimitedContainer(\"type_parameter\") to be true")
	}
	if py.FieldRole("return_type") != RoleType {
		t.Errorf("expected python FieldRole(\"return_type\") == RoleType, got %v", py.FieldRole("return_type"))
	}

	lua := Get("lua")
	if !lua.IsJumpStatement("goto_statement") {
		t.Errorf("expected lua IsJumpStatement(\"goto_statement\") to be true")
	}
}

func TestJavaScriptJSXRulesParity(t *testing.T) {
	js := Get("javascript")
	tsx := Get("tsx")

	if !js.IsPair("jsx_attribute") || js.IsPair("jsx_attribute") != tsx.IsPair("jsx_attribute") {
		t.Errorf("expected javascript IsPair(jsx_attribute) == tsx == true, got js=%v tsx=%v",
			js.IsPair("jsx_attribute"), tsx.IsPair("jsx_attribute"))
	}
	for _, nodeType := range []string{"jsx_opening_element", "jsx_self_closing_element"} {
		if !js.IsUnordered(nodeType) || js.IsUnordered(nodeType) != tsx.IsUnordered(nodeType) {
			t.Errorf("expected javascript IsUnordered(%q) == tsx == true, got js=%v tsx=%v",
				nodeType, js.IsUnordered(nodeType), tsx.IsUnordered(nodeType))
		}
	}
	if !js.AreTypesEquivalent("jsx_element", "jsx_self_closing_element") ||
		js.AreTypesEquivalent("jsx_element", "jsx_self_closing_element") != tsx.AreTypesEquivalent("jsx_element", "jsx_self_closing_element") {
		t.Errorf("expected javascript AreTypesEquivalent(jsx_element, jsx_self_closing_element) == tsx == true")
	}
	if !js.IsOpeningDelimiter("<") || !js.IsClosingDelimiter(">") || !js.IsClosingDelimiter("/>") || !tsx.IsClosingDelimiter("/>") {
		t.Errorf("expected OpeningDelimiters/ClosingDelimiters to include <, >, and /> (open=%v closeGt=%v jsCloseSelf=%v tsxCloseSelf=%v)",
			js.IsOpeningDelimiter("<"), js.IsClosingDelimiter(">"), js.IsClosingDelimiter("/>"), tsx.IsClosingDelimiter("/>"))
	}

	aliasCases := []struct {
		tok  string
		want string
	}{
		{"/>", "jsx_self_closing_operator_literal"},
		{"</", "jsx_closing_operator_literal"},
	}
	for _, tc := range aliasCases {
		for _, lang := range []struct {
			name string
			r    *Rules
		}{
			{"javascript", js},
			{"tsx", tsx},
		} {
			got, ok := lang.r.Alias(tc.tok, tc.tok)
			if !ok || got != tc.want {
				t.Errorf("[%s] Alias(%q, %q) = (%q, %v), want (%q, true)", lang.name, tc.tok, tc.tok, got, ok, tc.want)
			}
			if !lang.r.IsOperatorLiteral(got) {
				t.Errorf("[%s] IsOperatorLiteral(%q) = false, want true", lang.name, got)
			}
		}
	}
}

func TestJSTSTSXRules_OptionalChainInterfaceRegexModifiers(t *testing.T) {
	t.Run("TSInterfaceBodyNotDeclaration", func(t *testing.T) {
		for _, lang := range []string{"typescript", "tsx"} {
			r := Get(lang)
			if r.IsDeclaration("interface_body") {
				t.Errorf("[%s] IsDeclaration(\"interface_body\") = true, want false", lang)
			}
			if !r.IsScaffolding("interface_body") || !r.IsDelimitedContainer("interface_body") || !r.IsUnordered("interface_body") {
				t.Errorf("[%s] interface_body must be scaffolding, delimited container, and unordered", lang)
			}
			if !r.AreTypesEquivalent("interface_body", "object_type") {
				t.Errorf("[%s] AreTypesEquivalent(\"interface_body\", \"object_type\") = false, want true", lang)
			}
		}
	})

	t.Run("RegexAndModifierKeywords", func(t *testing.T) {
		for _, lang := range []string{"javascript", "typescript", "tsx"} {
			r := Get(lang)
			if !r.IsFlattened("regex") || !r.IsString("regex") {
				t.Errorf("[%s] regex must be flattened and in Strings", lang)
			}
			for _, kw := range []string{"static", "get", "set"} {
				if !r.IsKeyword(kw, kw) {
					t.Errorf("[%s] IsKeyword(%q, %q) = false, want true", lang, kw, kw)
				}
				if r.IsKeyword("property_identifier", kw) || r.IsKeyword("identifier", kw) {
					t.Errorf("[%s] identifier/property_identifier %q must not be a keyword", lang, kw)
				}
			}
		}
	})

	t.Run("OptionalChainNotIgnored", func(t *testing.T) {
		for _, lang := range []string{"javascript", "typescript", "tsx"} {
			r := Get(lang)
			if r.IsIgnored("?.", "?.") || r.IsIgnored("optional_chain", "?.") {
				t.Errorf("[%s] optional chain must not be ignored", lang)
			}
		}
		for _, lang := range []string{"typescript", "tsx"} {
			if !Get(lang).IsFlattened("optional_chain") {
				t.Errorf("[%s] IsFlattened(\"optional_chain\") = false, want true", lang)
			}
		}
	})
}

func TestContainerBlockAndWrapperRules(t *testing.T) {
	if zig := Get("zig"); !zig.IsWrapper("labeled_statement") || !zig.IsScaffolding("labeled_statement") {
		t.Errorf("zig labeled_statement must be wrapper and scaffolding")
	}
	for _, lang := range []string{"javascript", "typescript", "tsx", "java"} {
		if !Get(lang).IsBlock("class_body") {
			t.Errorf("[%s] IsBlock(\"class_body\") = false, want true", lang)
		}
	}
	for _, lang := range []string{"c", "cpp"} {
		if !Get(lang).IsBlock("field_declaration_list") {
			t.Errorf("[%s] IsBlock(\"field_declaration_list\") = false, want true", lang)
		}
	}
}
