package autogen

import (
	"context"
	"fmt"
	"reflect"

	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/mongodb/terraform-provider-mongodbatlas/internal/common/autogen/customtypes"
)

// CopyWriteOnlyFromConfig copies every `writeonly` field from config into plan, recursing into nested objects and lists.
// Terraform nulls write-only values in the plan, so the request body must read them from config.
// List elements are matched by index: the plan list is derived from the config list, so both have the same order.
func CopyWriteOnlyFromConfig(plan, config any) error {
	return syncWriteOnly(reflect.ValueOf(plan).Elem(), reflect.ValueOf(config).Elem())
}

// NullWriteOnly sets every `writeonly` field to null. Terraform fails the apply if new state holds a write-only value.
func NullWriteOnly(model any) error {
	return syncWriteOnly(reflect.ValueOf(model).Elem(), reflect.Value{})
}

// syncWriteOnly sets the `writeonly` fields of dst from src, or to null when src is invalid.
func syncWriteOnly(dst, src reflect.Value) error {
	ctx := context.Background()
	for i := range dst.NumField() {
		field := dst.Type().Field(i)
		dstField := dst.Field(i)
		var srcField reflect.Value
		if src.IsValid() {
			srcField = src.Field(i)
		}
		if GetPropertyTags(&field).WriteOnly {
			if srcField.IsValid() {
				dstField.Set(srcField)
				continue
			}
			if _, ok := dstField.Interface().(types.String); !ok {
				return fmt.Errorf("writeonly field %s must be types.String", field.Name)
			}
			dstField.Set(reflect.ValueOf(types.StringNull()))
			continue
		}
		switch dstVal := dstField.Interface().(type) {
		case customtypes.ObjectValueInterface:
			if dstVal.IsNull() || dstVal.IsUnknown() {
				continue
			}
			dstPtr, diags := dstVal.ValuePtrAsAny(ctx)
			if diags.HasError() {
				return fmt.Errorf("writeonly object %s: %v", field.Name, diags)
			}
			srcElem, err := objectElem(srcField)
			if err != nil {
				return err
			}
			if err := syncWriteOnly(reflect.ValueOf(dstPtr).Elem(), srcElem); err != nil {
				return err
			}
			dstField.Set(reflect.ValueOf(dstVal.NewObjectValue(ctx, dstPtr)))
		case customtypes.NestedListValueInterface:
			if dstVal.IsNull() || dstVal.IsUnknown() {
				continue
			}
			dstPtr, diags := dstVal.SlicePtrAsAny(ctx)
			if diags.HasError() {
				return fmt.Errorf("writeonly list %s: %v", field.Name, diags)
			}
			srcSlice, err := listElems(srcField)
			if err != nil {
				return err
			}
			dstSlice := reflect.ValueOf(dstPtr).Elem()
			for j := range dstSlice.Len() {
				var srcElem reflect.Value
				if j < srcSlice.Len() {
					srcElem = srcSlice.Index(j)
				}
				if err := syncWriteOnly(dstSlice.Index(j), srcElem); err != nil {
					return err
				}
			}
			dstField.Set(reflect.ValueOf(dstVal.NewNestedListValue(ctx, dstPtr)))
		}
	}
	return nil
}

func objectElem(field reflect.Value) (reflect.Value, error) {
	if !field.IsValid() {
		return reflect.Value{}, nil
	}
	obj := field.Interface().(customtypes.ObjectValueInterface)
	if obj.IsNull() || obj.IsUnknown() {
		return reflect.Value{}, nil
	}
	ptr, diags := obj.ValuePtrAsAny(context.Background())
	if diags.HasError() {
		return reflect.Value{}, fmt.Errorf("writeonly config object: %v", diags)
	}
	return reflect.ValueOf(ptr).Elem(), nil
}

func listElems(field reflect.Value) (reflect.Value, error) {
	empty := reflect.ValueOf([]struct{}{})
	if !field.IsValid() {
		return empty, nil
	}
	list := field.Interface().(customtypes.NestedListValueInterface)
	if list.IsNull() || list.IsUnknown() {
		return empty, nil
	}
	ptr, diags := list.SlicePtrAsAny(context.Background())
	if diags.HasError() {
		return reflect.Value{}, fmt.Errorf("writeonly config list: %v", diags)
	}
	return reflect.ValueOf(ptr).Elem(), nil
}
