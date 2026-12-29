; Comments & narrative strings
(line_comment) @comment
(block_comment) @comment
(string_literal) @string

; Searchable tags (#billing, #wall-call)
(tag) @label

; Literals
(integer_literal) @number
(float_literal) @number
(boolean_literal) @boolean
(none_literal) @constant.builtin

; Architecture & declaration keywords
[
  "world"
  "contract"
  "unit"
  "implements"
  "requires"
  "needs"
  "use"
  "export"
  "struct"
  "enum"
  "fn"
  "let"
  "verify"
] @keyword

; Typed execution-flow keywords
[
  "entry"
  "step"
  "next"
  "branch"
  "route"
  "repeat"
  "again"
  "finish"
  "call"
  "done"
  "fail"
  "if"
  "else"
  "or_else"
  "assert"
] @keyword.control

; Narrative & contract-clause keywords
[
  "summary"
  "intent"
  "tags"
  "uses"
  "pure"
  "require"
  "ensure"
] @keyword.special

; Loan & cast modifiers
[
  "view"
  "mut"
  "move"
  "as"
] @keyword.modifier

; Types
(primitive_type) @type.builtin
(type_identifier) @type

; Contract calls & declarations
(contract_call_expr
  contract: (type_identifier) @type
  method: (identifier) @function.method)

(contract_fn_decl
  name: (identifier) @function)

(fn_decl
  name: (identifier) @function)

(step_decl
  id: (identifier) @function.method
  summary: (string_literal) @string.doc)

(repeat_expr
  label: (identifier) @label
  summary: (string_literal) @string.doc)

(field_decl
  name: (identifier) @property)

(param
  name: (identifier) @variable.parameter)

(next_stmt
  (identifier) @function.method)

(path_expr
  (type_identifier) @type
  (identifier) @variant)

; Operators & punctuation
[
  "->"
  "=>"
  "::"
  "=="
  "!="
  "<="
  ">="
  "&&"
  "||"
  "+="
  "-="
  "*="
  "/="
  "+"
  "-"
  "*"
  "/"
  "%"
  "="
  "<"
  ">"
  "!"
  "?"
] @operator

[
  "("
  ")"
  "{"
  "}"
  "["
  "]"
] @punctuation.bracket

[
  ","
  "."
  ":"
  ";"
] @punctuation.delimiter
