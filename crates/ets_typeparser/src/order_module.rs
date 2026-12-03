use ets_shim::ast::{Node, SourceFile};
use ets_shim::core::P;

use crate::*;

// go: internal/typeparser/order_module.go:8 effectOrderModuleDescriptor ac6f40e8e6ab5a10
pub(crate) static EFFECT_ORDER_MODULE_DESCRIPTOR: PackageSourceFileDescriptor =
    new_package_source_file_descriptor(
        ModuleDescriptorId::Order,
        "effect",
        Some(&is_effect_order_source_file),
    );

// go: internal/typeparser/order_module.go:8 effectOrderModuleDescriptor ac6f40e8e6ab5a10
// Rust: the descriptor's matcher (a Go func literal). Go's nil checker and source file guards cannot fail here.
fn is_effect_order_source_file(tp: &mut TypeParser<'_>, sf: P<SourceFile>) -> bool {
    let c = &mut *tp.checker;
    let Some(module) = get_symbol_of_declaration(c, sf.as_node()) else {
        return false;
    };
    // These exports identify the public Order module in both Effect v3 and v4: Equivalence shares make, mapInput and combine but not clamp.
    c.try_get_member_in_module_exports_and_properties("make", module).is_some()
        && c.try_get_member_in_module_exports_and_properties("mapInput", module).is_some()
        && c.try_get_member_in_module_exports_and_properties("combine", module).is_some()
        && c.try_get_member_in_module_exports_and_properties("clamp", module).is_some()
}

impl TypeParser<'_> {
    // go: internal/typeparser/order_module.go:26 TypeParser.IsNodeReferenceToEffectOrderModuleApi 1fe84bdaf6b4c087
    // IsNodeReferenceToEffectOrderModuleApi reports whether node resolves to a
    // member exported by Effect's Order module.
    pub fn is_node_reference_to_effect_order_module_api(
        &mut self,
        node: P<Node>,
        member_name: &str,
    ) -> bool {
        self.is_node_reference_to_module_export(node, &EFFECT_ORDER_MODULE_DESCRIPTOR, member_name)
    }

    // go: internal/typeparser/order_module.go:31 TypeParser.IsExpressionEffectOrderModule f002249eb6671146
    // IsExpressionEffectOrderModule reports whether node references Effect's Order module namespace.
    pub fn is_expression_effect_order_module(&mut self, node: P<Node>) -> bool {
        self.is_node_reference_to_module(node, &EFFECT_ORDER_MODULE_DESCRIPTOR)
    }
}
