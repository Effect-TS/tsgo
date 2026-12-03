use std::sync::LazyLock;

use ets_fixable::{Context, FixAction, Fixable};
use ets_rewriter::{NamespaceImport, PipingFlowTransformationReplacement, Tracker};
use ets_rules::{
    PreferEffectNumberClampOperands, PreferEffectNumberMatch, PreferEffectNumberPrecision,
    PreferEffectNumberShape,
};
use ets_shim::P;
use ets_shim::ast::{self, Kind, Node, NodeFlags, SourceFile, SymbolFlags, TokenFlags};
use ets_shim::core::stringutil::go_strings_to_lower;
use ets_shim::core::{TextRange, alloc_str};
use ets_shim::diagnostics::{self as tsdiag, Message};
use ets_shim::ls::CodeAction;
use ets_typeparser::{
    EffectMajorVersion, ModuleReference, TypeParser, find_module_reference,
    is_side_effect_free_expression,
};
use rustc_hash::{FxHashMap, FxHashSet};

use crate::*;

/// Rust-only: the fixable's message (Go spells it out in `ErrorCodes`).
static MESSAGE: &Message = &tsdiag::CONSIDER_0_INSTEAD_OF_1_2_EFFECT_PREFER_EFFECT_NUMBER;

// go: internal/fixables/prefer_effect_number.go:19 preferEffectNumberFixID 39a319ee97e09628
const PREFER_EFFECT_NUMBER_FIX_ID: &str = "preferEffectNumber_fix";

// go: internal/fixables/prefer_effect_number.go:21 PreferEffectNumberFix 2f356358dc647c29
pub static PREFER_EFFECT_NUMBER_FIX: LazyLock<Fixable> = LazyLock::new(|| Fixable {
    name: "preferEffectNumber",
    description: "Replace hand-written numeric code with its effect/Number equivalent",
    error_codes: vec![MESSAGE.code()],
    fix_ids: vec![PREFER_EFFECT_NUMBER_FIX_ID],
    run: run_prefer_effect_number_fix,
});

// go: internal/fixables/prefer_effect_number.go:31 runPreferEffectNumberFix 3e05d732b326a514
fn run_prefer_effect_number_fix(ctx: &mut Context<'_, '_>) -> Vec<CodeAction> {
    let sf = ctx.source_file;
    let matches = ets_rules::analyze_prefer_effect_number(&mut ctx.type_parser, sf);
    let Some(selected) = match_reported_at(&matches, ctx.span) else {
        return Vec::new();
    };
    if let Some(action) = prefer_effect_number_action(ctx, selected) {
        return vec![action];
    }
    Vec::new()
}

// go: internal/fixables/prefer_effect_number.go:42 matchReportedAt d63d5fb05922e2bc
fn match_reported_at(
    matches: &[PreferEffectNumberMatch],
    span: TextRange,
) -> Option<&PreferEffectNumberMatch> {
    let mut smallest_overlapping: Option<&PreferEffectNumberMatch> = None;
    for m in matches {
        if !m.location.intersects(span) && !span.contained_by(m.location) {
            continue;
        }
        if m.location == span {
            return Some(m);
        }
        if smallest_overlapping.is_none_or(|smallest| m.location.len() < smallest.location.len()) {
            smallest_overlapping = Some(m);
        }
    }
    smallest_overlapping
}

// go: internal/fixables/prefer_effect_number.go:58 preferEffectNumberTier 037de0f76980424d
// go: internal/fixables/prefer_effect_number.go:60 preferEffectNumberNoAction b80322ab945f6e0e
#[derive(Clone, Copy, PartialEq, Eq, Debug)]
enum PreferEffectNumberTier {
    NoAction,
    FixTier,
    SuggestionTier,
}

// go: internal/fixables/prefer_effect_number.go:66 classifyPreferEffectNumberAction 0cd6fb53c0ffc201
// Rust: Go's empty `behaviorChange` is `""`.
fn classify_prefer_effect_number_action(
    ctx: &Context<'_, '_>,
    m: &PreferEffectNumberMatch,
    clamp: Option<&ClampCall>,
) -> (PreferEffectNumberTier, &'static str) {
    if !can_rewrite_prefer_effect_number(ctx, m, clamp) {
        return (PreferEffectNumberTier::NoAction, "");
    }
    let reason = prefer_effect_number_behavior_change(m, clamp);
    if !reason.is_empty() {
        return (PreferEffectNumberTier::SuggestionTier, reason);
    }
    (PreferEffectNumberTier::FixTier, "")
}

// go: internal/fixables/prefer_effect_number.go:76 canRewritePreferEffectNumber 1d08010509281d9f
fn can_rewrite_prefer_effect_number(
    ctx: &Context<'_, '_>,
    m: &PreferEffectNumberMatch,
    clamp: Option<&ClampCall>,
) -> bool {
    match m.shape {
        PreferEffectNumberShape::UnchangedStep
        | PreferEffectNumberShape::ExtremeMin
        | PreferEffectNumberShape::ExtremeMax
        | PreferEffectNumberShape::Parse => return false,
        _ => {}
    }
    if edit_would_drop_comments(ctx, m) {
        return false;
    }
    match m.shape {
        PreferEffectNumberShape::Clamp => clamp.is_some(),
        PreferEffectNumberShape::Round => {
            let round = m.round.as_ref().expect("a round match has round operands");
            let PreferEffectNumberPrecision::Exponent(exponent) = round.precision else {
                return true;
            };
            is_side_effect_free_expression(exponent.exponent)
                && (!round.value_is_right_factor || is_side_effect_free_expression(round.value))
        }
        PreferEffectNumberShape::Between => {
            let between = m.between.as_ref().expect("a between match has between operands");
            all_side_effect_free(&[between.value, between.minimum, between.maximum])
        }
        PreferEffectNumberShape::Divide => {
            let divide = m.divide.as_ref().expect("a divide match has divide operands");
            all_side_effect_free(&[divide.dividend, divide.divisor])
                && !cannot_move_into_thunk(divide.fallback)
        }
        _ => true,
    }
}

// go: internal/fixables/prefer_effect_number.go:102 preferEffectNumberBehaviorChange 8a05e0f890cb5a50
fn prefer_effect_number_behavior_change(
    m: &PreferEffectNumberMatch,
    clamp: Option<&ClampCall>,
) -> &'static str {
    if ast::is_in_js_file(m.node) || m.untyped {
        return "the operands may not be numbers";
    }
    match m.shape {
        PreferEffectNumberShape::MultiplyAll => {
            return "Num.multiplyAll returns 0 at the first 0, ignoring a later NaN";
        }
        PreferEffectNumberShape::Between => {
            let between = m.between.as_ref().expect("a between match has between operands");
            if between.negated {
                return "a NaN value is outside every range for Num.between, while the native check is false";
            }
            if !ets_rules::is_signed_numeric_literal(Some(between.minimum)) {
                return "Num.between treats a NaN minimum as satisfied";
            }
        }
        PreferEffectNumberShape::Clamp
            if clamp.expect("a rewritable clamp has a clamp call").reorders_effects() =>
        {
            return "the operands are evaluated in another order";
        }
        _ => {}
    }
    ""
}

// go: internal/fixables/prefer_effect_number.go:124 editWouldDropComments c50ec455cb8cbd00
fn edit_would_drop_comments(ctx: &Context<'_, '_>, m: &PreferEffectNumberMatch) -> bool {
    ets_rewriter::has_comments_within(ctx.source_file, Some(m.node))
        || m.flow.as_ref().is_some_and(|flow| {
            ets_rewriter::has_comments_within(
                ctx.source_file,
                ets_rewriter::piping_flow_transformation_node_exported(
                    flow.transformations().at(m.index),
                ),
            )
        })
}

// go: internal/fixables/prefer_effect_number.go:129 allSideEffectFree 230063e07035b207
fn all_side_effect_free(nodes: &[P<Node>]) -> bool {
    !nodes.iter().any(|&node| !is_side_effect_free_expression(node))
}

// go: internal/fixables/prefer_effect_number.go:133 cannotMoveIntoThunk 8703c56190b5ba6e
fn cannot_move_into_thunk(node: P<Node>) -> bool {
    // Rust: Go's recursive `visit` closure is a nested function over the `found` flag.
    fn visit(child: P<Node>, found: &mut bool) -> bool {
        if *found || ast::is_function_like(Some(child)) || ast::is_class_like(child) {
            return false;
        }
        if child.kind() == Kind::AwaitExpression || child.kind() == Kind::YieldExpression {
            *found = true;
            return true;
        }
        //ets:ast-walk finds await and yield expressions in a fallback, which are not piping-flow steps
        child.for_each_child(&mut |grandchild| visit(grandchild, found));
        *found
    }
    let mut found = false;
    visit(node, &mut found);
    found
}

// go: internal/fixables/prefer_effect_number.go:152 clampCall e1e31d8b906c7cab
struct ClampCall {
    subject: P<Node>,
    minimum: P<Node>,
    maximum: P<Node>,
    evaluation_order: Vec<P<Node>>,
}

// go: internal/fixables/prefer_effect_number.go:157 newClampCall baffa16eec0dbc66
fn new_clamp_call(operands: &PreferEffectNumberClampOperands) -> Option<ClampCall> {
    let [first, second] = operands.inner;
    let (first_bound, second_bound) = (is_clamp_bound(first), is_clamp_bound(second));
    if first_bound == second_bound {
        return None;
    }
    let (mut subject, mut inner_bound) = (first, second);
    if first_bound {
        (subject, inner_bound) = (second, first);
    }
    let outer_bound = operands.outer_bound;
    let mut clamp = ClampCall {
        subject,
        minimum: outer_bound,
        maximum: inner_bound,
        evaluation_order: Vec::new(),
    };
    if operands.inner_is_max {
        (clamp.minimum, clamp.maximum) = (inner_bound, outer_bound);
    }
    if outer_bound.pos() < first.pos() {
        clamp.evaluation_order = vec![outer_bound, first, second];
    } else {
        clamp.evaluation_order = vec![first, second, outer_bound];
    }
    Some(clamp)
}

impl ClampCall {
    // go: internal/fixables/prefer_effect_number.go:180 clampCall.reordersEffects df7cb705adbb8536
    fn reorders_effects(&self) -> bool {
        let target = [self.subject, self.minimum, self.maximum];
        // Rust: Go's `slices.Index` (-1 when absent).
        let index = |node: P<Node>| -> i64 {
            target.iter().position(|&t| t == node).map_or(-1, |i| i as i64)
        };
        let mut source = Vec::new();
        for &operand in &self.evaluation_order {
            if !ets_rules::is_signed_numeric_literal(Some(operand)) {
                source.push(operand);
            }
        }
        for (i, &left) in source.iter().enumerate() {
            for &right in &source[i + 1..] {
                if all_side_effect_free(&[left, right]) {
                    continue;
                }
                if index(left) > index(right) {
                    return true;
                }
            }
        }
        false
    }
}

// go: internal/fixables/prefer_effect_number.go:201 clampBoundWords 0ec025b05503add3
//
// Rust: Go's `map[string]bool` of true values is a set.
static CLAMP_BOUND_WORDS: LazyLock<FxHashSet<&'static str>> = LazyLock::new(|| {
    [
        "lo", "hi", "low", "high", "lower", "upper", "min", "max", "minimum", "maximum", "limit",
        "bound",
    ]
    .into_iter()
    .collect()
});

// go: internal/fixables/prefer_effect_number.go:206 isClampBound f9ac678dc7790179
fn is_clamp_bound(node: P<Node>) -> bool {
    if ets_rules::is_signed_numeric_literal(Some(node)) {
        return true;
    }
    let node = ast::skip_parentheses(node);
    if node.kind() != Kind::Identifier {
        return false;
    }
    camel_case_words(node.text()).iter().any(|word| CLAMP_BOUND_WORDS.contains(word.as_str()))
}

// go: internal/fixables/prefer_effect_number.go:217 camelCaseWords 83279942ec7ce3db
fn camel_case_words(name: &str) -> Vec<String> {
    // Rust: Go's `flush` closure over `words` and `current` is a nested function.
    fn flush(words: &mut Vec<String>, current: &mut Vec<char>) {
        if !current.is_empty() {
            words.push(go_strings_to_lower(&current.iter().collect::<String>()));
            current.clear();
        }
    }
    let mut words = Vec::new();
    let mut current: Vec<char> = Vec::new();
    let runes: Vec<char> = name.chars().collect();
    for (i, &r) in runes.iter().enumerate() {
        if r == '_' || r == '$' || go_unicode_is_digit(r) {
            flush(&mut words, &mut current);
        } else if go_unicode_is_upper(r) {
            if !current.is_empty()
                && (!go_unicode_is_upper(runes[i - 1])
                    || i + 1 < runes.len() && go_unicode_is_lower(runes[i + 1]))
            {
                flush(&mut words, &mut current);
            }
            current.push(r);
        } else {
            current.push(r);
        }
    }
    flush(&mut words, &mut current);
    words
}

/// Rust-only: Go's `unicode.IsDigit` (the `Nd` category). ASCII is exact; elsewhere Rust's `char::is_numeric` is
/// `Nd` plus `Nl` and `No`, which differs only for letter and other numbers.
fn go_unicode_is_digit(r: char) -> bool {
    if r.is_ascii() {
        return r.is_ascii_digit();
    }
    r.is_numeric()
}

/// Rust-only: Go's `unicode.IsUpper` (the `Lu` category). ASCII is exact; elsewhere Rust's `char::is_uppercase` is
/// the `Uppercase` property (`Lu` plus `Other_Uppercase`), which differs only for a few letter numbers and symbols.
fn go_unicode_is_upper(r: char) -> bool {
    if r.is_ascii() {
        return r.is_ascii_uppercase();
    }
    r.is_uppercase()
}

// go: internal/fixables/prefer_effect_number.go:244 preferEffectNumberModule 17df5100f8057457
#[derive(Clone, Copy)]
struct PreferEffectNumberModule {
    export: &'static str,
    alias: &'static str,
    specifier: &'static str,
    is_module: fn(&mut TypeParser<'_>, P<Node>) -> bool,
    is_member: fn(&mut TypeParser<'_>, P<Node>, &str) -> bool,
}

// go: internal/fixables/prefer_effect_number.go:252 numberModule 19a6a6c66edfd44a
static NUMBER_MODULE: PreferEffectNumberModule = PreferEffectNumberModule {
    export: "Number",
    alias: "Num",
    specifier: "effect/Number",
    is_module: |tp, node| tp.is_expression_effect_number_module(node),
    is_member: |tp, node, name| tp.is_node_reference_to_effect_number_module_api(node, name),
};
// go: internal/fixables/prefer_effect_number.go:252 numberModule 19a6a6c66edfd44a
static OPTION_MODULE: PreferEffectNumberModule = PreferEffectNumberModule {
    export: "Option",
    alias: "Opt",
    specifier: "effect/Option",
    is_module: |tp, node| tp.is_expression_effect_option_module(node),
    is_member: |tp, node, name| tp.is_node_reference_to_effect_option_module_api(node, name),
};
// go: internal/fixables/prefer_effect_number.go:252 numberModule 19a6a6c66edfd44a
static ORDER_MODULE: PreferEffectNumberModule = PreferEffectNumberModule {
    export: "Order",
    alias: "Order",
    specifier: "effect/Order",
    is_module: |tp, node| tp.is_expression_effect_order_module(node),
    is_member: |tp, node, name| tp.is_node_reference_to_effect_order_module_api(node, name),
};

impl PreferEffectNumberModule {
    /// Rust-only: Go's `moduleMember` literal over this module's predicates.
    fn member(self, name: &'static str) -> ModuleMember {
        ModuleMember {
            name,
            is_module: Box::new(move |tp, node| (self.is_module)(tp, node)),
            is_member: Box::new(move |tp, node| (self.is_member)(tp, node, name)),
        }
    }
}

// go: internal/fixables/prefer_effect_number.go:270 preferEffectNumberReferences 48a40cdc45094f8f
// Rust: Go's `ctx` field is passed to `resolveOrImport` (it borrows the parser mutably).
struct PreferEffectNumberReferences {
    location: P<Node>,
    refs: FxHashMap<String, ModuleMemberReference>,
    imports: Vec<NamespaceImport>,
    failed: bool,
}

impl PreferEffectNumberReferences {
    // go: internal/fixables/prefer_effect_number.go:278 preferEffectNumberReferences.resolveOrImport 258d8b4ff3a6d690
    fn resolve_or_import(
        &mut self,
        ctx: &mut Context<'_, '_>,
        module: PreferEffectNumberModule,
        name: &'static str,
    ) {
        let key = module.alias.to_string() + "." + name;
        if self.refs.contains_key(&key) {
            return;
        }
        let member = module.member(name);
        let preferred = find_module_reference(Some(ctx.source_file), module.export);
        if let Some(reference) = resolve_module_member(ctx, self.location, &preferred, &member) {
            self.refs.insert(key, reference);
            return;
        }
        self.refs.insert(
            key,
            ModuleMemberReference {
                path: ModuleReference(vec![module.alias.to_string()]),
                via_module: true,
            },
        );
        if self.imports.iter().any(|i| i.alias == module.alias) {
            return;
        }
        if ctx
            .checker()
            .resolve_name_exported(
                module.alias,
                self.location,
                SymbolFlags::Value | SymbolFlags::Alias,
                false,
            )
            .is_some()
        {
            self.failed = true;
            return;
        }
        self.imports.push(NamespaceImport {
            alias: module.alias.to_string(),
            specifier: module.specifier.to_string(),
        });
    }

    // go: internal/fixables/prefer_effect_number.go:304 preferEffectNumberReferences.expression 9b1f78cf066f4384
    // Rust: Go passes a `moduleMember` with only its name; `expression` reads only the name.
    fn expression(
        &self,
        tracker: &Tracker,
        module: PreferEffectNumberModule,
        name: &'static str,
    ) -> P<Node> {
        self.refs[&(module.alias.to_string() + "." + name)]
            .expression(tracker, &module.member(name))
    }
}

// go: internal/fixables/prefer_effect_number.go:308 preferEffectNumberAPIs 74ea6580b48c099a
static PREFER_EFFECT_NUMBER_APIS: LazyLock<FxHashMap<PreferEffectNumberShape, &'static str>> =
    LazyLock::new(|| {
        [
            (PreferEffectNumberShape::Clamp, "clamp"),
            (PreferEffectNumberShape::Round, "round"),
            (PreferEffectNumberShape::SumAll, "sumAll"),
            (PreferEffectNumberShape::MultiplyAll, "multiplyAll"),
            (PreferEffectNumberShape::Increment, "increment"),
            (PreferEffectNumberShape::Decrement, "decrement"),
            (PreferEffectNumberShape::Order, "Order"),
            (PreferEffectNumberShape::Between, "between"),
            (PreferEffectNumberShape::Divide, "divide"),
        ]
        .into_iter()
        .collect()
    });

// go: internal/fixables/prefer_effect_number.go:320 preferEffectNumberEdit d24c193cdad19060
// Rust: Go's `ctx` field is the only source file the edit reads.
struct PreferEffectNumberEdit<'e> {
    source_file: P<SourceFile>,
    tracker: &'e mut Tracker,
    m: &'e PreferEffectNumberMatch,
    clamp: Option<&'e ClampCall>,
    refs: &'e PreferEffectNumberReferences,
    api: &'static str,
    flip: &'static str,
}

// go: internal/fixables/prefer_effect_number.go:330 preferEffectNumberAction db47b027b59feb4a
fn prefer_effect_number_action(
    ctx: &mut Context<'_, '_>,
    m: &PreferEffectNumberMatch,
) -> Option<CodeAction> {
    let mut clamp = None;
    if let Some(operands) = &m.clamp {
        clamp = new_clamp_call(operands);
    }
    let (tier, behavior_change) = classify_prefer_effect_number_action(ctx, m, clamp.as_ref());
    if tier == PreferEffectNumberTier::NoAction {
        return None;
    }
    let api = *PREFER_EFFECT_NUMBER_APIS.get(&m.shape)?;
    let mut refs = PreferEffectNumberReferences {
        location: m.node,
        refs: FxHashMap::default(),
        imports: Vec::new(),
        failed: false,
    };
    let mut flip = "flip";
    if ctx.type_parser.supported_effect_version() == EffectMajorVersion::V3 {
        flip = "reverse";
    }
    refs.resolve_or_import(ctx, NUMBER_MODULE, api);
    if m.shape == PreferEffectNumberShape::Order
        && m.callback.as_ref().expect("an order match has a callback").descending
    {
        refs.resolve_or_import(ctx, ORDER_MODULE, flip);
    } else if m.shape == PreferEffectNumberShape::Divide {
        refs.resolve_or_import(ctx, OPTION_MODULE, "getOrElse");
    }
    if refs.failed {
        return None;
    }

    let mut description = "Replace with Num.".to_string() + api;
    if tier == PreferEffectNumberTier::SuggestionTier {
        description += " (may change behavior: ";
        description += behavior_change;
        description += ")";
    }
    let mut edited = true;
    let sf = ctx.source_file;
    let ctx_ref: &Context<'_, '_> = ctx;
    let action = ctx_ref.new_fix_action(FixAction {
        description,
        run: Box::new(|tracker| {
            let mut edit = PreferEffectNumberEdit {
                source_file: sf,
                tracker,
                m,
                clamp: clamp.as_ref(),
                refs: &refs,
                api,
                flip,
            };
            if m.flow.is_some() {
                edited = edit.rewrite_flow();
            } else {
                let replacement = edit.replacement_for_walked_match();
                edit.tracker.replace_node(sf, Some(m.node), replacement, None);
            }
            if edited {
                edit.tracker.insert_namespace_imports(sf, &refs.imports);
            }
        }),
    });
    let mut action = action?;
    if !edited {
        return None;
    }
    if tier == PreferEffectNumberTier::FixTier {
        action.fix_id = PREFER_EFFECT_NUMBER_FIX_ID.to_string();
    }
    Some(action)
}

impl PreferEffectNumberEdit<'_> {
    // go: internal/fixables/prefer_effect_number.go:387 preferEffectNumberEdit.call 39c23a51112e0338
    fn call(&self, callee: P<Node>, arguments: Vec<P<Node>>) -> P<Node> {
        self.tracker.new_call_expression(
            callee,
            None,
            None,
            self.tracker.new_node_list(arguments),
            NodeFlags::None,
        )
    }

    // go: internal/fixables/prefer_effect_number.go:391 preferEffectNumberEdit.num 0052167e2fe3e041
    fn num(&self, name: &'static str) -> P<Node> {
        self.refs.expression(self.tracker, NUMBER_MODULE, name)
    }

    // go: internal/fixables/prefer_effect_number.go:395 preferEffectNumberEdit.clone af610f77a4f8a792
    fn clone(&self, node: P<Node>) -> P<Node> {
        self.tracker.deep_clone_node(Some(ast::skip_parentheses(node))).expect("a clone of a node")
    }

    // go: internal/fixables/prefer_effect_number.go:399 preferEffectNumberEdit.rangeOptions 7b2d0b00a38250ba
    fn range_options(&self, minimum: P<Node>, maximum: P<Node>) -> P<Node> {
        let t = &*self.tracker;
        t.new_object_literal_expression(
            t.new_node_list(vec![
                t.new_property_assignment(None, t.new_identifier("minimum"), None, None, minimum),
                t.new_property_assignment(None, t.new_identifier("maximum"), None, None, maximum),
            ]),
            false,
        )
    }

    // go: internal/fixables/prefer_effect_number.go:406 preferEffectNumberEdit.clampReplacement 44dfda4c565c9353
    fn clamp_replacement(&self) -> P<Node> {
        let operands = self.m.clamp.as_ref().expect("a clamp match has clamp operands");
        let clamp = self.clamp.expect("a rewritable clamp has a clamp call");
        let clone_operand = |node: P<Node>| -> P<Node> {
            if operands.outer_bound_is_piped_input && node == operands.outer_bound {
                return self
                    .tracker
                    .piping_flow_prefix_expression(self.m.flow.as_ref(), self.m.index)
                    .expect("the prefix before a flow step");
            }
            self.clone(node)
        };
        self.call(
            self.num("clamp"),
            vec![
                clone_operand(clamp.subject),
                self.range_options(clone_operand(clamp.minimum), clone_operand(clamp.maximum)),
            ],
        )
    }

    // go: internal/fixables/prefer_effect_number.go:416 preferEffectNumberEdit.rewriteFlow cdea763d4349a90b
    fn rewrite_flow(&mut self) -> bool {
        let m = self.m;
        let flow = m.flow.as_ref().expect("a flow match has its flow");
        match m.shape {
            PreferEffectNumberShape::Clamp => {
                let replacement = self.clamp_replacement();
                self.tracker.replace_piping_flow_prefix(
                    Some(self.source_file),
                    Some(flow),
                    m.index + 1,
                    Some(replacement),
                )
            }
            PreferEffectNumberShape::SumAll | PreferEffectNumberShape::MultiplyAll => {
                let step = flow.transformations().at(m.index);
                let callee = self.num(self.api);
                self.tracker.replace_piping_flow_transformation(
                    Some(self.source_file),
                    Some(step),
                    PipingFlowTransformationReplacement {
                        callee: Some(callee),
                        ..Default::default()
                    },
                )
            }
            PreferEffectNumberShape::Increment
            | PreferEffectNumberShape::Decrement
            | PreferEffectNumberShape::Order => {
                let mut replacement = self.num(self.api);
                if m.callback.as_ref().expect("a callback match has its position").descending {
                    replacement = self.call(
                        self.refs.expression(self.tracker, ORDER_MODULE, self.flip),
                        vec![replacement],
                    );
                }
                self.replace_callback(replacement)
            }
            _ => true,
        }
    }

    // go: internal/fixables/prefer_effect_number.go:434 preferEffectNumberEdit.replacementForWalkedMatch c77eba148993a0ee
    fn replacement_for_walked_match(&self) -> Option<P<Node>> {
        let m = self.m;
        match m.shape {
            PreferEffectNumberShape::Clamp => Some(self.clamp_replacement()),
            PreferEffectNumberShape::Round => {
                let round = m.round.as_ref().expect("a round match has round operands");
                let precision = match round.precision {
                    PreferEffectNumberPrecision::Constant(p) => self
                        .tracker
                        .new_numeric_literal(alloc_str(&p.digits.to_string()), TokenFlags::None),
                    PreferEffectNumberPrecision::Exponent(p) => {
                        self.tracker.deep_clone_node(Some(p.exponent)).expect("a clone of a node")
                    }
                };
                Some(self.call(self.num("round"), vec![self.clone(round.value), precision]))
            }
            PreferEffectNumberShape::SumAll | PreferEffectNumberShape::MultiplyAll => {
                let reduced_array =
                    self.tracker.deep_clone_node(m.reduced_array).expect("a clone of a node");
                Some(self.call(self.num(self.api), vec![reduced_array]))
            }
            PreferEffectNumberShape::Between => {
                let between = m.between.as_ref().expect("a between match has between operands");
                let mut replacement = self.call(
                    self.num("between"),
                    vec![
                        self.clone(between.value),
                        self.range_options(
                            self.clone(between.minimum),
                            self.clone(between.maximum),
                        ),
                    ],
                );
                if between.negated {
                    replacement = self
                        .tracker
                        .new_prefix_unary_expression(Kind::ExclamationToken, replacement);
                }
                Some(replacement)
            }
            PreferEffectNumberShape::Divide => {
                let divide = m.divide.as_ref().expect("a divide match has divide operands");
                let mut fallback = self.clone(divide.fallback);
                if ast::skip_parentheses(divide.fallback).kind() == Kind::ObjectLiteralExpression {
                    fallback = self.tracker.new_parenthesized_expression(fallback);
                }
                let thunk = self.tracker.new_arrow_function(
                    None,
                    None,
                    Some(self.tracker.new_node_list(Vec::new())),
                    None,
                    None,
                    Some(self.tracker.new_token(Kind::EqualsGreaterThanToken)),
                    Some(fallback),
                );
                let quotient = self.call(
                    self.num("divide"),
                    vec![self.clone(divide.dividend), self.clone(divide.divisor)],
                );
                Some(self.call(
                    self.refs.expression(self.tracker, OPTION_MODULE, "getOrElse"),
                    vec![quotient, thunk],
                ))
            }
            _ => None,
        }
    }

    // go: internal/fixables/prefer_effect_number.go:470 preferEffectNumberEdit.replaceCallback 2ca7dcb0a3acbb79
    fn replace_callback(&mut self, replacement: P<Node>) -> bool {
        let m = self.m;
        let flow = m.flow.as_ref().expect("a callback match has its flow");
        let callback = m.callback.as_ref().expect("a callback match has its position");
        let tracker = &mut *self.tracker;
        let step = flow.transformations().at(m.index);
        let mut type_arguments = None;
        if let Some(step_type_arguments) = step.type_arguments() {
            type_arguments =
                Some(tracker.new_node_list(clone_all(tracker, step_type_arguments.nodes())));
        }
        let original = ets_rewriter::piping_flow_transformation_node_exported(step);
        if callback.is_step_subject {
            let mut question_dot = None;
            let mut flags = NodeFlags::None;
            if let Some(original) = original
                && original.kind() == Kind::CallExpression
            {
                question_dot =
                    tracker.deep_clone_node(original.as_call_expression().question_dot_token());
                flags = original.flags() & NodeFlags::OptionalChain;
            }
            let applied = tracker.new_call_expression(
                tracker.deep_clone_node(Some(step.callee())).expect("a clone of a node"),
                question_dot,
                type_arguments,
                tracker.new_node_list(vec![replacement]),
                flags,
            );
            return tracker.replace_piping_flow_prefix(
                Some(self.source_file),
                Some(flow),
                1,
                Some(applied),
            );
        }
        let transformation_edit_drops_optional_chain = original.is_some_and(ast::is_optional_chain);
        if transformation_edit_drops_optional_chain {
            return false;
        }
        let mut arguments = clone_all(tracker, &step.args().copy().unwrap_or_default());
        arguments[callback.arg_index as usize] = replacement;
        let callee = tracker.deep_clone_node(Some(step.callee()));
        let arguments = Some(tracker.new_node_list(arguments));
        tracker.replace_piping_flow_transformation(
            Some(self.source_file),
            Some(step),
            PipingFlowTransformationReplacement { callee, type_arguments, arguments },
        )
    }
}

// go: internal/fixables/prefer_effect_number.go:501 cloneAll 2e5d1ed6a126a17b
fn clone_all(tracker: &Tracker, nodes: &[P<Node>]) -> Vec<P<Node>> {
    let mut clones = Vec::with_capacity(nodes.len());
    for &node in nodes {
        clones.push(tracker.deep_clone_node(Some(node)).expect("a clone of a node"));
    }
    clones
}
