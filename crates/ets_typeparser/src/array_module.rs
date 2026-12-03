use ets_shim::ast::{Node, SourceFile};
use ets_shim::core::P;

use crate::*;

// go: internal/typeparser/array_module.go:8 effectArrayModuleDescriptor 825a351d41d8a070
pub(crate) static EFFECT_ARRAY_MODULE_DESCRIPTOR: PackageSourceFileDescriptor =
    new_package_source_file_descriptor(
        ModuleDescriptorId::Array,
        "effect",
        Some(&is_effect_array_source_file),
    );

// go: internal/typeparser/array_module.go:8 effectArrayModuleDescriptor 825a351d41d8a070
// Rust: the descriptor's matcher (a Go func literal). Go's nil checker and source file guards cannot fail here.
fn is_effect_array_source_file(tp: &mut TypeParser<'_>, sf: P<SourceFile>) -> bool {
    let c = &mut *tp.checker;
    let Some(module) = get_symbol_of_declaration(c, sf.as_node()) else {
        return false;
    };
    // These exports identify the public Array module in both Effect v3 and v4: Chunk shares the collection helpers but not isArray.
    c.try_get_member_in_module_exports_and_properties("isArray", module).is_some()
        && c.try_get_member_in_module_exports_and_properties("reduce", module).is_some()
        && c.try_get_member_in_module_exports_and_properties("sort", module).is_some()
        && c.try_get_member_in_module_exports_and_properties("makeBy", module).is_some()
}

impl TypeParser<'_> {
    // go: internal/typeparser/array_module.go:26 TypeParser.IsNodeReferenceToEffectArrayModuleApi 61fafeece01471bc
    // IsNodeReferenceToEffectArrayModuleApi reports whether node resolves to a
    // member exported by Effect's Array module.
    pub fn is_node_reference_to_effect_array_module_api(
        &mut self,
        node: P<Node>,
        member_name: &str,
    ) -> bool {
        self.is_node_reference_to_module_export(node, &EFFECT_ARRAY_MODULE_DESCRIPTOR, member_name)
    }

    // go: internal/typeparser/array_module.go:31 TypeParser.IsExpressionEffectArrayModule ab513ba06dc1597b
    // IsExpressionEffectArrayModule reports whether node references Effect's Array module namespace.
    pub fn is_expression_effect_array_module(&mut self, node: P<Node>) -> bool {
        self.is_node_reference_to_module(node, &EFFECT_ARRAY_MODULE_DESCRIPTOR)
    }
}
