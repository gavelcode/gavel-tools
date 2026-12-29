package dddcheck

type TypeKind string

const (
	KindStruct    TypeKind = "struct"
	KindInterface TypeKind = "interface"
	KindEnum      TypeKind = "enum"
	KindAlias     TypeKind = "alias"
)

type File struct {
	Path          string                    `json:"path"`
	Types         []Type                    `json:"types,omitempty"`
	Methods       []Method                  `json:"methods,omitempty"`
	Functions     []Function                `json:"functions,omitempty"`
	Values        []Value                   `json:"values,omitempty"`
	Serialisation []SerialisationDependency `json:"serialisation,omitempty"`
	Imports       []Import                  `json:"imports,omitempty"`
	SQL           []SQLReference            `json:"sql,omitempty"`
	SQLDecisions  []SQLDecisionReference    `json:"sql_decisions,omitempty"`
}

type Type struct {
	Name                string   `json:"name"`
	Kind                TypeKind `json:"kind"`
	Line                int      `json:"line"`
	Fields              []Field  `json:"fields,omitempty"`
	CarriesData         bool     `json:"carries_data,omitempty"`
	SerialisationMarker bool     `json:"serialisation_marker,omitempty"`
}

type Field struct {
	Name                string    `json:"name"`
	Line                int       `json:"line"`
	Public              bool      `json:"public,omitempty"`
	SerialisationMarker bool      `json:"serialisation_marker,omitempty"`
	RawText             bool      `json:"raw_text,omitempty"`
	Collection          bool      `json:"collection,omitempty"`
	Type                TypeRef   `json:"type,omitzero"`
	Reaches             []TypeRef `json:"reaches,omitempty"`
}

type Callable struct {
	Name         string      `json:"name"`
	Line         int         `json:"line"`
	ReturnedType string      `json:"returned_type,omitempty"`
	Parameters   []Parameter `json:"parameters,omitempty"`
	Calls        []Call      `json:"calls,omitempty"`
	Closures     []Closure   `json:"closures,omitempty"`
	Yields       string      `json:"yields,omitempty"`
	ReturnsError bool        `json:"returns_error,omitempty"`
	Failures     []Failure   `json:"failures,omitempty"`
	Handoffs     []Handoff   `json:"handoffs,omitempty"`
	Sets         []FieldSet  `json:"sets,omitempty"`
}

type Dependence struct {
	Parameters      []string `json:"parameters,omitempty"`
	Fields          []string `json:"fields,omitempty"`
	MaybeParameters []string `json:"maybe_parameters,omitempty"`
	MaybeFields     []string `json:"maybe_fields,omitempty"`
}

type Failure struct {
	Line      int        `json:"line"`
	DependsOn Dependence `json:"depends_on"`
}

type Handoff struct {
	Name        string       `json:"name"`
	Line        int          `json:"line"`
	Plain       bool         `json:"plain,omitempty"`
	Receiver    TypeRef      `json:"receiver"`
	Subject     Dependence   `json:"subject,omitzero"`
	Arguments   []Dependence `json:"arguments,omitempty"`
	ErrorPassed bool         `json:"error_passed,omitempty"`
	MaybePassed bool         `json:"maybe_passed,omitempty"`
	Spread      bool         `json:"spread,omitempty"`
}

type FieldSet struct {
	Field string   `json:"field"`
	From  []string `json:"from"`
}

type Closure struct {
	Name string `json:"name"`
	Line int    `json:"line"`
}

type Method struct {
	Callable
	Owner           string       `json:"owner"`
	MutatesReceiver bool         `json:"mutates_receiver,omitempty"`
	Public          bool         `json:"public,omitempty"`
	ReturnsNothing  bool         `json:"returns_nothing,omitempty"`
	OtherStatements int          `json:"other_statements,omitempty"`
	Assignments     []Assignment `json:"assignments,omitempty"`
	ReturnedFields  []string     `json:"returned_fields,omitempty"`
}

type AssignedFrom string

const (
	AssignedFromParameter AssignedFrom = "parameter"
	AssignedFromConstant  AssignedFrom = "constant"
	AssignedFromOther     AssignedFrom = "other"
)

type Assignment struct {
	Field string       `json:"field"`
	Line  int          `json:"line"`
	From  AssignedFrom `json:"from"`
}

type TypeRef struct {
	Directory string `json:"directory"`
	Name      string `json:"name"`
}

type Call struct {
	Name     string  `json:"name"`
	Line     int     `json:"line"`
	Receiver TypeRef `json:"receiver"`
	Plain    bool    `json:"plain,omitempty"`
	Closure  string  `json:"closure,omitempty"`
}

type Import struct {
	Path string `json:"path"`
	Line int    `json:"line"`
}

type SQLReference struct {
	Line   int      `json:"line"`
	Tables []string `json:"tables"`
}

type SQLDecisionReference struct {
	Line     int    `json:"line"`
	Decision string `json:"decision"`
}

type Function struct {
	Callable
	Public bool `json:"public,omitempty"`
}

type Parameter struct {
	Name         string `json:"name"`
	Line         int    `json:"line"`
	RawPrimitive bool   `json:"raw_primitive,omitempty"`
}

type Value struct {
	Name string `json:"name"`
	Line int    `json:"line"`
}

type SerialisationDependency struct {
	Path string `json:"path"`
	Line int    `json:"line"`
}

func (source File) declaresAnything() bool {
	return len(source.Types)+len(source.Methods)+len(source.Functions)+len(source.Values) > 0
}
