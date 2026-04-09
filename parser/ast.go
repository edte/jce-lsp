package parser

// Range represents a source range in the document.
type Range struct {
	Start Position
	End   Position
}

// Node is the interface for all AST nodes.
type Node interface {
	NodeRange() Range
}

// File represents the top-level AST node for a JCE file.
type File struct {
	Includes []*Include
	Modules  []*Module
	Comment  string // file-level leading comment
	Range_   Range
}

func (f *File) NodeRange() Range { return f.Range_ }

// Include represents a #include directive.
type Include struct {
	Path  string
	Range_ Range
}

func (i *Include) NodeRange() Range { return i.Range_ }

// Module represents a module declaration.
type Module struct {
	Name       string
	Structs    []*Struct
	Enums      []*Enum
	Interfaces []*Interface
	Consts     []*Const
	Comment    string // associated comment
	Range_     Range
	NameRange  Range // range of just the name identifier
}

func (m *Module) NodeRange() Range { return m.Range_ }

// Struct represents a struct declaration.
type Struct struct {
	Name      string
	Fields    []*Field
	Keys      []string // key field names
	Comment   string
	Range_    Range
	NameRange Range
}

func (s *Struct) NodeRange() Range { return s.Range_ }

// Field represents a struct field.
type Field struct {
	ID        int       // field number (0, 1, 2, ...)
	Modifier  string    // "require" or "optional"
	Type      TypeExpr  // field type
	Name      string
	Default   string    // default value as string, empty if none
	Comment   string
	Range_    Range
	NameRange Range
}

func (f *Field) NodeRange() Range { return f.Range_ }

// TypeExpr represents a type expression (including generics like vector<T>, map<K,V>).
type TypeExpr struct {
	Name     string      // "int", "string", "vector", "map", "unsigned int", or struct name
	Params   []*TypeExpr // generic parameters: vector<T> -> [T], map<K,V> -> [K, V]
	Range_   Range
}

func (t *TypeExpr) NodeRange() Range { return t.Range_ }

// String returns a human-readable representation of the type.
func (t *TypeExpr) String() string {
	if len(t.Params) == 0 {
		return t.Name
	}
	s := t.Name + "<"
	for i, p := range t.Params {
		if i > 0 {
			s += ", "
		}
		s += p.String()
	}
	s += ">"
	return s
}

// Enum represents an enum declaration.
type Enum struct {
	Name    string
	Members []*EnumMember
	Comment string
	Range_  Range
	NameRange Range
}

func (e *Enum) NodeRange() Range { return e.Range_ }

// EnumMember represents a single enum value.
type EnumMember struct {
	Name    string
	Value   string // may be empty if auto-assigned
	Comment string
	Range_  Range
	NameRange Range
}

func (e *EnumMember) NodeRange() Range { return e.Range_ }

// Interface represents an interface declaration.
type Interface struct {
	Name       string
	Operations []*Operation
	Comment    string
	Range_     Range
	NameRange  Range
}

func (i *Interface) NodeRange() Range { return i.Range_ }

// Operation represents an interface operation (method).
type Operation struct {
	ReturnType TypeExpr
	Name       string
	Params     []*Param
	Comment    string
	Range_     Range
	NameRange  Range
}

func (o *Operation) NodeRange() Range { return o.Range_ }

// Param represents a function parameter.
type Param struct {
	Direction string   // "out" or "" (empty for in)
	Type      TypeExpr
	Name      string
	Range_    Range
}

func (p *Param) NodeRange() Range { return p.Range_ }

// Const represents a constant declaration.
type Const struct {
	Type    TypeExpr
	Name    string
	Value   string
	Comment string
	Range_  Range
	NameRange Range
}

func (c *Const) NodeRange() Range { return c.Range_ }
