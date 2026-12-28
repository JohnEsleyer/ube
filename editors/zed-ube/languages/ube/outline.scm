(world_decl
  "world" @context
  name: (type_identifier) @name) @item

(contract_decl
  "contract" @context
  name: (type_identifier) @name) @item

(unit_decl
  "unit" @context
  name: (type_identifier) @name) @item

(struct_decl
  "struct" @context
  name: (type_identifier) @name) @item

(enum_decl
  "enum" @context
  name: (type_identifier) @name) @item

(contract_fn_decl
  "fn" @context
  name: (identifier) @name) @item

(fn_decl
  "fn" @context
  name: (identifier) @name) @item

(step_decl
  "step" @context
  id: (identifier) @name
  summary: (string_literal) @context.extra) @item

(verify_decl
  "verify" @context
  name: (string_literal) @name) @item
