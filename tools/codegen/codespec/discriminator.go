package codespec

import (
	"cmp"
	"context"
	"log"
	"slices"

	"github.com/mongodb/terraform-provider-mongodbatlas/internal/common/autogen/stringcase"
	"github.com/pb33f/libopenapi/orderedmap"
)

// NewDiscriminatorAttrName creates a DiscriminatorAttrName from a camelCase API property name,
// deriving the TF schema name via snake_case conversion.
func NewDiscriminatorAttrName(apiName string) DiscriminatorAttrName {
	return DiscriminatorAttrName{
		APIName:      apiName,
		TFSchemaName: stringcase.ToSnakeCase(apiName),
	}
}

// extractDiscriminator converts a raw XGenDiscriminator into an intermediate model Discriminator.
// It converts API property names (camelCase) to TF schema names (snake_case),
// excludes the discriminator property itself from variant mappings,
// and filters readOnly properties from the required list (keeping them in allowed).
//
// Returns nil when the discriminator does not provide actionable per-variant metadata
// for Terraform. This includes cases where all variant mappings have empty allowed
// lists (polymorphism is at the value level, e.g. different enum values for a single
// property like `units`, rather than structural differences), or when the mapping has
// fewer than two variants (0 or 1 entry), so there is effectively no meaningful
// polymorphism to capture.
func extractDiscriminator(schema *APISpecSchema, resourceName string) *Discriminator {
	if schema == nil {
		return nil
	}
	return buildDiscriminator(schema, schema.GetXGenDiscriminator(), resourceName)
}

// buildDiscriminator converts a raw extension into a model Discriminator, recursing into
// variant-scoped nested discriminators (see extractNestedDiscriminator).
func buildDiscriminator(schema *APISpecSchema, xGenDisc *DiscriminatorExtension, resourceName string) *Discriminator {
	if xGenDisc == nil {
		return nil
	}

	propertyName := NewDiscriminatorAttrName(xGenDisc.PropertyName)

	mapping := make(map[string]DiscriminatorType, len(xGenDisc.Mapping))
	for discriminatorValue, variantType := range xGenDisc.Mapping {
		var allowed []DiscriminatorAttrName
		var required []DiscriminatorAttrName

		for _, prop := range variantType.Properties {
			if prop == xGenDisc.PropertyName {
				continue
			}
			allowed = append(allowed, NewDiscriminatorAttrName(prop))
		}

		for _, prop := range variantType.Required {
			if prop == xGenDisc.PropertyName {
				continue
			}
			if isReadOnlyProperty(schema, prop) {
				continue
			}
			required = append(required, NewDiscriminatorAttrName(prop))
		}

		nested := extractNestedDiscriminator(schema, xGenDisc, discriminatorValue, variantType, resourceName)
		if nested != nil {
			// Attributes allowed by some but not all nested variants are conditional on the nested value,
			// so they can't be unconditionally required by the parent variant. Attributes allowed by every
			// nested variant (or by none, i.e. not nested-scoped at all) stay unconditionally required.
			nestedUnion := nestedAttrNames(nested)
			conditional := map[string]bool{}
			for _, n := range nestedUnion {
				allowedByEveryVariant := true
				for _, variant := range nested.Mapping {
					if !slices.ContainsFunc(variant.Allowed, func(a DiscriminatorAttrName) bool { return a.APIName == n.APIName }) {
						allowedByEveryVariant = false
						break
					}
				}
				if !allowedByEveryVariant {
					conditional[n.APIName] = true
				}
			}
			requiredByNestedVariant := func(apiName string) bool {
				for _, variant := range nested.Mapping {
					if slices.ContainsFunc(variant.Required, func(r DiscriminatorAttrName) bool { return r.APIName == apiName }) {
						return true
					}
				}
				return false
			}
			required = slices.DeleteFunc(required, func(n DiscriminatorAttrName) bool {
				if !conditional[n.APIName] {
					return false
				}
				if !requiredByNestedVariant(n.APIName) {
					log.Printf("[WARN] Dropping %q from the required list of variant %q of discriminator %q%s: conditional on the nested %q value but required by no nested variant",
						n.APIName, discriminatorValue, xGenDisc.PropertyName, resourceLogSuffix(resourceName), nested.PropertyName.APIName)
				}
				return true
			})
			allowed = unionDiscriminatorAttrNames(allowed, nestedUnion)
		}

		sortDiscriminatorAttrNames(allowed)
		sortDiscriminatorAttrNames(required)

		mapping[discriminatorValue] = DiscriminatorType{
			Allowed:       allowed,
			Required:      required,
			Discriminator: nested,
		}
	}

	if ShouldSkipDiscriminator(mapping) {
		return nil
	}

	return &Discriminator{
		PropertyName: propertyName,
		Mapping:      mapping,
	}
}

// extractNestedDiscriminator builds the discriminator scoped to one variant of a parent discriminator.
// The nested property must be one of the variant's properties (it is a sibling attribute of the same
// object), otherwise the nested declaration is ignored with a warning. Returns nil when it is not actionable.
func extractNestedDiscriminator(schema *APISpecSchema, parent *DiscriminatorExtension, discriminatorValue string, variant DiscriminatorExtensionType, resourceName string) *Discriminator {
	if variant.Discriminator == nil {
		return nil
	}
	if !slices.Contains(variant.Properties, variant.Discriminator.PropertyName) {
		log.Printf("[WARN] Ignoring nested discriminator %q%s: property is not among the properties of variant %q of discriminator %q",
			variant.Discriminator.PropertyName, resourceLogSuffix(resourceName), discriminatorValue, parent.PropertyName)
		return nil
	}
	return buildDiscriminator(schema, variant.Discriminator, resourceName)
}

// resourceLogSuffix attributes a warning to a resource when the name is known; parse-time code deep in
// nested objects may not have it.
func resourceLogSuffix(resourceName string) string {
	if resourceName == "" {
		return ""
	}
	return " of resource " + resourceName
}

// nestedAttrNames returns every attribute allowed by any variant of the discriminator, including deeper levels.
func nestedAttrNames(disc *Discriminator) []DiscriminatorAttrName {
	var result []DiscriminatorAttrName
	for _, variant := range disc.Mapping {
		result = unionDiscriminatorAttrNames(result, variant.Allowed)
	}
	return result
}

// MergeDiscriminators merges discriminator data from two sources (typically request and response schemas).
// allowed = union of both sources (captures response-only computed properties).
// required = union of request sources only; response data never contributes to required.
// If either argument is nil, the other is returned as-is.
func MergeDiscriminators(existing, incoming *Discriminator, incomingIsFromResponse bool) *Discriminator {
	if existing == nil && incoming == nil {
		return nil
	}
	if existing == nil {
		if incomingIsFromResponse {
			return clearRequired(incoming)
		}
		return incoming
	}
	if incoming == nil {
		return existing
	}

	merged := &Discriminator{
		PropertyName: existing.PropertyName,
		Mapping:      make(map[string]DiscriminatorType, len(existing.Mapping)),
	}

	for key, variant := range existing.Mapping {
		merged.Mapping[key] = DiscriminatorType{
			Allowed:       slices.Clone(variant.Allowed),
			Required:      slices.Clone(variant.Required),
			Discriminator: cloneDiscriminator(variant.Discriminator),
		}
	}

	for key, incomingVariant := range incoming.Mapping {
		if existingVariant, found := merged.Mapping[key]; found {
			mergedAllowed := unionDiscriminatorAttrNames(existingVariant.Allowed, incomingVariant.Allowed)

			mergedRequired := existingVariant.Required
			if !incomingIsFromResponse {
				mergedRequired = unionDiscriminatorAttrNames(existingVariant.Required, incomingVariant.Required)
			}

			merged.Mapping[key] = DiscriminatorType{
				Allowed:       mergedAllowed,
				Required:      mergedRequired,
				Discriminator: MergeDiscriminators(existingVariant.Discriminator, incomingVariant.Discriminator, incomingIsFromResponse),
			}
		} else {
			newVariant := DiscriminatorType{
				Allowed:       slices.Clone(incomingVariant.Allowed),
				Discriminator: MergeDiscriminators(nil, incomingVariant.Discriminator, incomingIsFromResponse),
			}
			if !incomingIsFromResponse {
				newVariant.Required = slices.Clone(incomingVariant.Required)
			}
			merged.Mapping[key] = newVariant
		}
	}

	return merged
}

// cloneDiscriminator returns a deep copy of disc, so later in-place mutations of the merged model
// (e.g. applyAliasesToDiscriminator) cannot leak into the source discriminators.
func cloneDiscriminator(disc *Discriminator) *Discriminator {
	if disc == nil {
		return nil
	}
	mapping := make(map[string]DiscriminatorType, len(disc.Mapping))
	for key, variant := range disc.Mapping {
		mapping[key] = DiscriminatorType{
			Allowed:       slices.Clone(variant.Allowed),
			Required:      slices.Clone(variant.Required),
			Discriminator: cloneDiscriminator(variant.Discriminator),
		}
	}
	return &Discriminator{
		PropertyName:   disc.PropertyName,
		Mapping:        mapping,
		SkipValidation: disc.SkipValidation,
	}
}

// isReadOnlyProperty checks whether a property (by its camelCase API name) is readOnly in the schema.
func isReadOnlyProperty(schema *APISpecSchema, apiPropertyName string) bool {
	if schema == nil || schema.Schema == nil || schema.Schema.Properties == nil {
		return false
	}

	for pair := range orderedmap.Iterate(context.Background(), schema.Schema.Properties) {
		if pair.Key() == apiPropertyName {
			propSchema, err := BuildSchema(pair.Value())
			if err != nil {
				return false
			}
			return propSchema.Schema.ReadOnly != nil && *propSchema.Schema.ReadOnly
		}
	}

	return false
}

// clearRequired returns a copy of the discriminator with all required lists emptied.
// Used when a discriminator is sourced exclusively from a response schema.
func clearRequired(disc *Discriminator) *Discriminator {
	if disc == nil {
		return nil
	}
	result := &Discriminator{
		PropertyName: disc.PropertyName,
		Mapping:      make(map[string]DiscriminatorType, len(disc.Mapping)),
	}
	for key, variant := range disc.Mapping {
		result.Mapping[key] = DiscriminatorType{
			Allowed:       slices.Clone(variant.Allowed),
			Discriminator: clearRequired(variant.Discriminator),
		}
	}
	return result
}

func ShouldSkipDiscriminator(mapping map[string]DiscriminatorType) bool {
	if len(mapping) <= 1 {
		return true
	}
	for _, variant := range mapping {
		if len(variant.Allowed) > 0 {
			return false
		}
	}
	return true
}

// unionDiscriminatorAttrNames returns the sorted union of two DiscriminatorAttrName slices, deduplicating by APIName.
func unionDiscriminatorAttrNames(a, b []DiscriminatorAttrName) []DiscriminatorAttrName {
	seen := make(map[string]DiscriminatorAttrName, len(a)+len(b))
	for _, n := range a {
		seen[n.APIName] = n
	}
	for _, n := range b {
		seen[n.APIName] = n
	}
	result := make([]DiscriminatorAttrName, 0, len(seen))
	for _, n := range seen {
		result = append(result, n)
	}
	sortDiscriminatorAttrNames(result)
	return result
}

func sortDiscriminatorAttrNames(names []DiscriminatorAttrName) {
	slices.SortFunc(names, func(a, b DiscriminatorAttrName) int {
		return cmp.Compare(a.TFSchemaName, b.TFSchemaName)
	})
}
