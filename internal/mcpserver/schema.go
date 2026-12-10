package mcpserver

import (
	"fmt"
	"reflect"

	"github.com/google/jsonschema-go/jsonschema"

	"github.com/bart-sysf/timekeepr/internal/catalog"
)

// Billability overrides the project rules of a new entry.
type Billability string

// BillabilityUpdate also allows going back to the rules.
type BillabilityUpdate string

const (
	billable    = "billable"
	nonBillable = "non_billable"
	byDefault   = "default"
)

var schemaOptions = &jsonschema.ForOptions{TypeSchemas: map[reflect.Type]*jsonschema.Schema{
	reflect.TypeFor[Billability]():       {Type: "string", Enum: []any{billable, nonBillable}},
	reflect.TypeFor[BillabilityUpdate](): {Type: "string", Enum: []any{billable, nonBillable, byDefault}},
}}

// inputSchema infers a tool's arguments, with the billability enums the SDK's
// own inference cannot add. It panics on a type it cannot describe, which every
// start of the server would show.
func inputSchema[In any]() *jsonschema.Schema {
	s, err := jsonschema.For[In](schemaOptions)
	if err != nil {
		panic(fmt.Sprintf("mcp: input schema: %v", err))
	}
	return s
}

// opt is an argument that may be absent.
func opt[T any](v *T) catalog.Opt[T] {
	if v == nil {
		return catalog.Opt[T]{}
	}
	return catalog.Opt[T]{Set: true, Value: *v}
}

// set is a required argument; the services report an empty one.
func set(v string) catalog.Opt[string] { return catalog.Opt[string]{Set: true, Value: v} }

func override(b *Billability) catalog.Opt[bool] {
	if b == nil {
		return catalog.Opt[bool]{}
	}
	return catalog.Opt[bool]{Set: true, Value: *b == billable}
}

// overrideUpdate maps "default" to null, which clears the override as a REST
// PATCH with "billable_override": null does.
func overrideUpdate(b *BillabilityUpdate) catalog.Opt[bool] {
	switch {
	case b == nil:
		return catalog.Opt[bool]{}
	case *b == byDefault:
		return catalog.Opt[bool]{Set: true, Null: true}
	}
	return catalog.Opt[bool]{Set: true, Value: *b == billable}
}
