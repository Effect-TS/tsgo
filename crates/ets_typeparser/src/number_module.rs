use ets_shim::ast::{Node, SourceFile};
use ets_shim::core::P;

use crate::*;

// go: internal/typeparser/number_module.go:8 effectNumberModuleDescriptor 904b6fcbeb8112ff
pub(crate) static EFFECT_NUMBER_MODULE_DESCRIPTOR: PackageSourceFileDescriptor =
    new_package_source_file_descriptor(
        ModuleDescriptorId::Number,
        "effect",
        Some(&is_effect_number_source_file),
    );

// go: internal/typeparser/number_module.go:8 effectNumberModuleDescriptor 904b6fcbeb8112ff
// Rust: the descriptor's matcher (a Go func literal). Go's nil checker and source file guards cannot fail here.
fn is_effect_number_source_file(tp: &mut TypeParser<'_>, sf: P<SourceFile>) -> bool {
    let c = &mut *tp.checker;
    let Some(module) = get_symbol_of_declaration(c, sf.as_node()) else {
        return false;
    };
    // These exports identify the public Number module in both Effect v3 and v4: BigInt shares the math helpers, Predicate shares isNumber.
    c.try_get_member_in_module_exports_and_properties("isNumber", module).is_some()
        && c.try_get_member_in_module_exports_and_properties("sumAll", module).is_some()
        && c.try_get_member_in_module_exports_and_properties("clamp", module).is_some()
        && c.try_get_member_in_module_exports_and_properties("increment", module).is_some()
}

impl TypeParser<'_> {
    // go: internal/typeparser/number_module.go:26 TypeParser.IsNodeReferenceToEffectNumberModuleApi 72d195a017bc6236
    // IsNodeReferenceToEffectNumberModuleApi reports whether node resolves to a
    // member exported by Effect's Number module.
    pub fn is_node_reference_to_effect_number_module_api(
        &mut self,
        node: P<Node>,
        member_name: &str,
    ) -> bool {
        self.is_node_reference_to_module_export(node, &EFFECT_NUMBER_MODULE_DESCRIPTOR, member_name)
    }

    // go: internal/typeparser/number_module.go:31 TypeParser.IsExpressionEffectNumberModule 9b618fd9e8462992
    // IsExpressionEffectNumberModule reports whether node references Effect's Number module namespace.
    pub fn is_expression_effect_number_module(&mut self, node: P<Node>) -> bool {
        self.is_node_reference_to_module(node, &EFFECT_NUMBER_MODULE_DESCRIPTOR)
    }
}
