package customvalidator

import (
	"context"
	"fmt"

	"github.com/hashicorp/terraform-plugin-framework/path"
	schemavalidator "github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-go/tftypes"
	"github.com/hashicorp/terraform-plugin-log/tflog"
)

// VariantDefinition describes which sibling attributes are allowed and required when a particular discriminator value is active.
// Required attributes must also be present in the Allowed list.
type VariantDefinition struct {
	// Nested is an optional discriminator that only applies when this variant is active. Its property is a
	// sibling attribute of the same object (it must be part of Allowed, as must the nested variants' attributes).
	Nested   *NestedDiscriminator
	Allowed  []string
	Required []string
}

// NestedDiscriminator describes a discriminator scoped to one variant of a parent discriminator,
// e.g. authType (HEADER|OAUTH2) when type is OTEL_LOG_EXPORT.
type NestedDiscriminator struct {
	Definition DiscriminatorDefinition
	// Property is the name of the sibling attribute that holds the nested discriminator value.
	Property string
}

type DiscriminatorDefinition struct {
	Mapping map[string]VariantDefinition
	// DefaultVariant optionally names a Mapping key whose variant applies when the selector attribute is
	// null (omitted) instead of skipping the checks. Unknown selector values always skip. It implies no
	// Terraform schema default: the attribute stays optional, only the validation falls back.
	DefaultVariant string
}

// ValidateDiscriminator returns a config-phase string validator that checks sibling
// attribute presence/absence based on the active discriminator value.
//   - If the discriminator value is unknown or not found in Mapping all checks are skipped.
//   - A null (omitted) value also skips the checks, unless DefaultVariant names a Mapping key,
//     in which case that variant's checks apply.
//   - Required attributes for the active variant must be non-null (unknown is accepted as "set").
//   - Type-specific attributes from other variants must be null.
//   - A variant may declare a nested discriminator whose checks apply on top of the parent's.
//   - Note: Unset Optional+Computed attributes are null in the config, they only become unknown later during PlanResourceChange
func ValidateDiscriminator(def DiscriminatorDefinition) schemavalidator.String {
	return discriminatorValidator{def: def}
}

type discriminatorValidator struct {
	def DiscriminatorDefinition
}

func (v discriminatorValidator) Description(_ context.Context) string {
	return "validates sibling attributes based on the selected discriminator value"
}

func (v discriminatorValidator) MarkdownDescription(ctx context.Context) string {
	return v.Description(ctx)
}

func (v discriminatorValidator) ValidateString(ctx context.Context, req schemavalidator.StringRequest, resp *schemavalidator.StringResponse) {
	if req.ConfigValue.IsUnknown() {
		return
	}

	discriminatorName := lastPathStepName(req.Path)

	var variant VariantDefinition
	var condition string
	if req.ConfigValue.IsNull() {
		// An omitted selector falls back to the declared default variant; without one the checks are skipped.
		if v.def.DefaultVariant == "" {
			return
		}
		vv, ok := v.def.Mapping[v.def.DefaultVariant]
		if !ok {
			// Defensive and unreachable at runtime: codegen rejects a defaultMapping that is not a
			// mapping key, so a generated definition never lands here. Kept as a runtime warning
			// rather than a panic for hand-built definitions in tests.
			tflog.Warn(ctx, "Discriminator validation skipped: default variant not found in mapping",
				map[string]any{"path": req.Path.String(), "default": v.def.DefaultVariant})
			return
		}
		variant = vv
		condition = fmt.Sprintf("%s is %q (or omitted)", discriminatorName, v.def.DefaultVariant)
	} else {
		discriminatorValue := req.ConfigValue.ValueString()
		vv, ok := v.def.Mapping[discriminatorValue]
		if !ok {
			tflog.Warn(ctx, "Discriminator validation skipped: no mapping found for discriminator value",
				map[string]any{"path": req.Path.String(), "value": discriminatorValue})
			return
		}
		variant = vv
		condition = fmt.Sprintf("%s is %q", discriminatorName, discriminatorValue)
	}

	siblingAttrs, ok := parentObjectAttrs(ctx, req.Config.Raw, req.Path)
	if !ok {
		tflog.Warn(ctx, "Discriminator validation skipped: unable to resolve parent object attributes",
			map[string]any{"path": req.Path.String()})
		return
	}

	validateVariant(ctx, v.def, variant, req.Path, condition, siblingAttrs, resp)
}

// validateVariant checks the sibling attributes against the active variant of def and then, if the variant
// declares a nested discriminator whose value is known, recursively against the nested variant.
// condition describes the active discriminator values, e.g. `type is "OTEL" and auth_type is "HEADER"`.
// Diagnostics are attached to the path of the discriminator attribute whose value is being checked.
func validateVariant(ctx context.Context, def DiscriminatorDefinition, variant VariantDefinition, attrPath path.Path,
	condition string, siblingAttrs map[string]tftypes.Value, resp *schemavalidator.StringResponse) {
	allTypeSpecific := allTypeSpecificAttrs(def)
	activeAllowed := toSet(variant.Allowed)

	for _, name := range variant.Required {
		val, exists := siblingAttrs[name]
		if !exists || val.IsNull() {
			resp.Diagnostics.AddAttributeError(
				attrPath,
				"Missing Required Attribute",
				fmt.Sprintf("Attribute %q must be set when %s", name, condition),
			)
		}
	}

	for name := range allTypeSpecific {
		if activeAllowed[name] {
			continue
		}
		val, exists := siblingAttrs[name]
		if exists && !val.IsNull() {
			resp.Diagnostics.AddAttributeError(
				attrPath,
				"Invalid Attribute Combination",
				fmt.Sprintf("Attribute %q is not allowed when %s", name, condition),
			)
		}
	}

	if variant.Nested == nil {
		return
	}
	nestedVal, exists := siblingAttrs[variant.Nested.Property]
	if !exists || !nestedVal.IsKnown() {
		return
	}
	if nestedVal.IsNull() {
		// An omitted nested selector falls back to the nested default variant; without one the nested checks are skipped.
		nestedDef := variant.Nested.Definition
		if nestedDef.DefaultVariant == "" {
			return
		}
		nestedVariant, ok := nestedDef.Mapping[nestedDef.DefaultVariant]
		if !ok {
			// Defensive and unreachable at runtime: codegen rejects a defaultMapping that is not a
			// mapping key, so a generated nested definition never lands here. Kept as a runtime
			// warning rather than a panic for hand-built definitions in tests.
			tflog.Warn(ctx, "Nested discriminator validation skipped: default variant not found in mapping",
				map[string]any{"path": attrPath.String(), "property": variant.Nested.Property, "default": nestedDef.DefaultVariant})
			return
		}
		validateVariant(ctx, nestedDef, nestedVariant, attrPath.ParentPath().AtName(variant.Nested.Property),
			fmt.Sprintf("%s and %s is %q (or omitted)", condition, variant.Nested.Property, nestedDef.DefaultVariant), siblingAttrs, resp)
		return
	}
	var nestedValue string
	if err := nestedVal.As(&nestedValue); err != nil {
		return
	}
	nestedVariant, ok := variant.Nested.Definition.Mapping[nestedValue]
	if !ok {
		// Runtime warning, not a generation error: an unmapped nested value must not block users (the
		// API may add types); the enum validator or the API rejects bad values. Matches master's root
		// "no mapping found" warning.
		tflog.Warn(ctx, "Nested discriminator validation skipped: no mapping found for discriminator value",
			map[string]any{"path": attrPath.ParentPath().AtName(variant.Nested.Property).String(), "property": variant.Nested.Property, "value": nestedValue})
		return
	}
	validateVariant(ctx, variant.Nested.Definition, nestedVariant, attrPath.ParentPath().AtName(variant.Nested.Property),
		fmt.Sprintf("%s and %s is %q", condition, variant.Nested.Property, nestedValue), siblingAttrs, resp)
}

func allTypeSpecificAttrs(def DiscriminatorDefinition) map[string]bool {
	result := make(map[string]bool)
	for _, variant := range def.Mapping {
		for _, name := range variant.Allowed {
			result[name] = true
		}
	}
	return result
}

func toSet(names []string) map[string]bool {
	result := make(map[string]bool, len(names))
	for _, name := range names {
		result[name] = true
	}
	return result
}

func lastPathStepName(p path.Path) string {
	steps := p.Steps()
	if len(steps) == 0 {
		return ""
	}
	if nameStep, ok := steps[len(steps)-1].(path.PathStepAttributeName); ok {
		return string(nameStep)
	}
	return ""
}

// parentObjectAttrs walks raw to the parent of attrPath using ApplyTerraform5AttributePathStep
// and returns the parent object's attributes as a map keyed by attribute name.
// If any step in the path cannot be resolved, it returns nil, false.
func parentObjectAttrs(ctx context.Context, raw tftypes.Value, attrPath path.Path) (map[string]tftypes.Value, bool) {
	current := raw
	for _, step := range attrPath.ParentPath().Steps() {
		tfStep, ok := toTFTypesStep(ctx, step)
		if !ok {
			return nil, false
		}
		rawVal, err := current.ApplyTerraform5AttributePathStep(tfStep)
		if err != nil {
			return nil, false
		}
		val, ok := rawVal.(tftypes.Value)
		if !ok {
			return nil, false
		}
		current = val
	}
	var attrs map[string]tftypes.Value
	if err := current.As(&attrs); err != nil {
		return nil, false
	}
	return attrs, true
}

func toTFTypesStep(ctx context.Context, step path.PathStep) (tftypes.AttributePathStep, bool) {
	switch s := step.(type) {
	case path.PathStepAttributeName:
		return tftypes.AttributeName(string(s)), true
	case path.PathStepElementKeyInt:
		return tftypes.ElementKeyInt(int64(s)), true
	case path.PathStepElementKeyString:
		return tftypes.ElementKeyString(string(s)), true
	case path.PathStepElementKeyValue:
		tfVal, err := s.ToTerraformValue(ctx)
		if err != nil {
			return nil, false
		}
		return tftypes.ElementKeyValue(tfVal), true
	default:
		return nil, false
	}
}
