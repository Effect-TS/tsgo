use ets_shim::ast::{self, Kind, Node, SourceFile, TokenFlags};
use ets_shim::core::{P, alloc_str};
use ets_shim::scanner;

use crate::*;

// go: internal/rewriter/imports.go:8 NamespaceImport 5de543cf8ffdf08b
#[derive(Clone, Debug)]
pub struct NamespaceImport {
    pub alias: String,
    pub specifier: String,
}

impl Tracker {
    // go: internal/rewriter/imports.go:18 Tracker.InsertNamespaceImports 138203381b86aa2a
    // InsertNamespaceImports adds one namespace import declaration per entry
    // before the file's first statement after its directive prologue ("use
    // strict", "use client"), after the comments that lead that statement, in the
    // given order. A directive only counts while it starts the file, so nothing is
    // inserted above it.
    //
    // Rust: Go's nil tracker and source file guards cannot fail here.
    pub fn insert_namespace_imports(
        &mut self,
        source_file: P<SourceFile>,
        imports: &[NamespaceImport],
    ) {
        if imports.is_empty() {
            return;
        }
        let mut statements = Vec::with_capacity(imports.len());
        for namespace_import in imports {
            let name = self.new_identifier(alloc_str(&namespace_import.alias));
            let namespace = self.new_namespace_import(name);
            let clause = self.new_import_clause(Kind::Unknown, None, Some(namespace));
            let specifier =
                self.new_string_literal(alloc_str(&namespace_import.specifier), TokenFlags::None);
            statements.push(self.new_import_declaration(None, Some(clause), specifier, None));
        }
        let mut first: Option<P<Node>> = None;
        for &statement in source_file.statements().nodes() {
            if !ast::is_prologue_directive(statement) {
                first = Some(statement);
                break;
            }
        }
        let Some(first) = first else {
            // No statement follows the prologue: InsertAtTopOfFile places the
            // imports after the directives.
            self.tracker.insert_at_top_of_file(source_file, &statements, false);
            return;
        };
        for statement in statements {
            self.insert_node_before(
                source_file,
                Some(first),
                Some(statement),
                false,
                LEADING_TRIVIA_OPTION_EXCLUDE,
            );
        }
    }
}

// go: internal/rewriter/imports.go:53 HasCommentsWithin d7d5dec715e28e1f
// HasCommentsWithin reports whether a comment appears inside node, between
// its first token and its end.
//
// Rust: Go's nil source file guard cannot fail here; node is a parsed node or nil.
pub fn has_comments_within(source_file: P<SourceFile>, node: Option<P<Node>>) -> bool {
    let Some(node) = node else {
        return false;
    };
    let start = scanner::skip_trivia(
        source_file.text(),
        node.pos().expect_source("HasCommentsWithin reads a parsed node"),
    );
    !source_comments(
        source_file,
        start,
        node.end().expect_source("HasCommentsWithin reads a parsed node"),
    )
    .is_empty()
}
