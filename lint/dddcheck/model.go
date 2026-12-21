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
	Name                string `json:"name"`
	Line                int    `json:"line"`
	Public              bool   `json:"public,omitempty"`
	SerialisationMarker bool   `json:"serialisation_marker,omitempty"`
}

type Callable struct {
	Name         string      `json:"name"`
	Line         int         `json:"line"`
	ReturnedType string      `json:"returned_type,omitempty"`
	Parameters   []Parameter `json:"parameters,omitempty"`
}

type Method struct {
	Callable
	Owner           string `json:"owner"`
	MutatesReceiver bool   `json:"mutates_receiver,omitempty"`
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
