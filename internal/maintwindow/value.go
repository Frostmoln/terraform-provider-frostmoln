package maintwindow

import (
	"context"
	"fmt"

	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-framework/types/basetypes"
	"github.com/hashicorp/terraform-plugin-go/tftypes"
)

// ObjectType is the block's custom type. It exists for one reason: the ZERO Value is a
// typed null. A plain types.Object zero value has no attribute types, and the framework
// refuses it, so every model built as a struct literal (an adoption path, a state
// upgrader, a test) would have to remember to null the block by hand.
type ObjectType struct {
	basetypes.ObjectType
}

var (
	_ basetypes.ObjectTypable  = ObjectType{}
	_ basetypes.ObjectValuable = Value{}
)

// Type is the block's type.
func Type() ObjectType { return ObjectType{ObjectType: basetypes.ObjectType{AttrTypes: AttrTypes}} }

// Equal reports whether o is this type.
func (t ObjectType) Equal(o attr.Type) bool {
	other, ok := o.(ObjectType)
	return ok && t.ObjectType.Equal(other.ObjectType)
}

// String names the type.
func (t ObjectType) String() string { return "maintwindow.ObjectType" }

// ValueType is the type's value.
func (t ObjectType) ValueType(context.Context) attr.Value { return Value{} }

// ValueFromObject wraps an object value.
func (t ObjectType) ValueFromObject(_ context.Context, in basetypes.ObjectValue) (basetypes.ObjectValuable, diag.Diagnostics) {
	return Value{ObjectValue: in}, nil
}

// ValueFromTerraform decodes a Terraform value.
func (t ObjectType) ValueFromTerraform(ctx context.Context, in tftypes.Value) (attr.Value, error) {
	v, err := basetypes.ObjectType{AttrTypes: AttrTypes}.ValueFromTerraform(ctx, in)
	if err != nil {
		return nil, err
	}
	ov, ok := v.(basetypes.ObjectValue)
	if !ok {
		return nil, fmt.Errorf("unexpected value type %T", v)
	}
	return Value{ObjectValue: ov}, nil
}

// Value is the block's value. Its zero value is null.
type Value struct {
	basetypes.ObjectValue
}

// Of wraps an object value of the block's type.
func Of(o types.Object) Value { return Value{ObjectValue: o} }

// Object is the value as a typed object: the zero value reads as a typed null.
func (v Value) Object() types.Object {
	if !v.IsUnknown() && len(v.AttributeTypes(context.Background())) == 0 {
		return Null()
	}
	return v.ObjectValue
}

// Type is the block's type, also for the zero value.
func (v Value) Type(context.Context) attr.Type { return Type() }

// Equal compares two values, the zero value equal to a typed null.
func (v Value) Equal(o attr.Value) bool {
	other, ok := o.(Value)
	if !ok {
		return false
	}
	return v.Object().Equal(other.Object())
}

// ToObjectValue is the value as an object.
func (v Value) ToObjectValue(context.Context) (basetypes.ObjectValue, diag.Diagnostics) {
	return v.Object(), nil
}

// ToTerraformValue encodes the value; the zero value is a typed null.
func (v Value) ToTerraformValue(ctx context.Context) (tftypes.Value, error) {
	return v.Object().ToTerraformValue(ctx)
}

// IsNull reports a null value, the zero value included.
func (v Value) IsNull() bool { return v.Object().IsNull() }

// String renders the value.
func (v Value) String() string { return v.Object().String() }

// TerraformType is the block's Terraform type, for building raw values.
func TerraformType() tftypes.Object {
	return Type().TerraformType(context.Background()).(tftypes.Object)
}
