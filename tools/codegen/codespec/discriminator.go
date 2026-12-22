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
func extractDiscriminator(schema *APISpecSchema) *Discriminator {
	if schema == nil {
		return nil
	}
	return buildDiscriminator(schema, schema.GetXGenDiscriminator())
}

// extractRootDiscriminator is extractDiscriminator for a resource's root request/response schema
// (and its data sources). skipRootNestedDiscriminators, from
// config.SchemaOptions.SkipRootNestedDiscriminators, strips variant-scoped nested discriminators
// from the freshly decoded extension, so the root discriminator is built exactly as if the spec
// had no nested entries (parent variant required/allowed lists included). Nested-object
// discriminators built elsewhere are unaffected.
func extractRootDiscriminator(schema *APISpecSchema, skipRootNestedDiscriminators bool) *Discriminator {
	if schema == nil {
		return nil
	}
	xGenDisc := schema.GetXGenDiscriminator()
	if skipRootNestedDiscriminators && xGenDisc != nil {
		for name, variant := range xGenDisc.Mapping {
			variant.Discriminator = nil
			xGenDisc.Mapping[name] = variant
		}
	}
	return buildDiscriminator(schema, xGenDisc)
}

// buildDiscriminator converts a raw extension into a model Discriminator, recursing into
// variant-scoped nested discriminators (see extractNestedDiscriminator).
func buildDiscriminator(schema *APISpecSchema, xGenDisc *DiscriminatorExtension) *Discriminator {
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

		nested := extractNestedDiscriminator(schema, variantType)
		if nested != nil {
			// Attributes that only apply to some nested variant are conditional on the nested value,
			// so they can't be unconditionally required by the parent variant. They must stay allowed
			// for the parent value (and thereby forbidden for the other parent values).
			conditional := nestedAttrNames(nested)
			required = slices.DeleteFunc(required, func(n DiscriminatorAttrName) bool {
				return slices.ContainsFunc(conditional, func(c DiscriminatorAttrName) bool { return c.APIName == n.APIName })
			})
			allowed = unionDiscriminatorAttrNames(allowed, conditional)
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

	// A default that names no mapping key would silently weaken or misapply validation, so it is
	// dropped with a warning instead of failing generation (consistent with the other extension quirks).
	defaultMapping := xGenDisc.DefaultMapping
	if defaultMapping != "" {
		if _, ok := mapping[defaultMapping]; !ok {
			log.Printf("[WARN] %s declares defaultMapping %q which is not a mapping key, ignoring it", discriminatorExtensionKey, defaultMapping)
			defaultMapping = ""
		}
	}

	return &Discriminator{
		PropertyName:   propertyName,
		Mapping:        mapping,
		DefaultMapping: defaultMapping,
	}
}

// extractNestedDiscriminator builds the discriminator scoped to one variant of a parent discriminator.
// The nested property must be one of the variant's properties (it is a sibling attribute of the same object),
// otherwise the nested declaration is ignored with a warning. Returns nil when it is not actionable.
func extractNestedDiscriminator(schema *APISpecSchema, variant DiscriminatorExtensionType) *Discriminator {
	if variant.Discriminator == nil {
		return nil
	}
	if !slices.Contains(variant.Properties, variant.Discriminator.PropertyName) {
		log.Printf("[WARN] nested discriminator property %q is not among the variant properties, ignoring it", variant.Discriminator.PropertyName)
		return nil
	}
	return buildDiscriminator(schema, variant.Discriminator)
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
	// The request schema (existing) is authoritative for the default; a differing response default is a
	// spec inconsistency and is warned about rather than overriding.
	merged.DefaultMapping = existing.DefaultMapping
	if merged.DefaultMapping == "" {
		merged.DefaultMapping = incoming.DefaultMapping
	} else if incoming.DefaultMapping != "" && incoming.DefaultMapping != existing.DefaultMapping {
		log.Printf("[WARN] discriminator defaultMapping differs between request (%q) and response (%q), keeping the request value",
			existing.DefaultMapping, incoming.DefaultMapping)
	}

	for key, variant := range existing.Mapping {
		merged.Mapping[key] = DiscriminatorType{
			Allowed:       slices.Clone(variant.Allowed),
			Required:      slices.Clone(variant.Required),
			Discriminator: variant.Discriminator,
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
		PropertyName:   disc.PropertyName,
		Mapping:        make(map[string]DiscriminatorType, len(disc.Mapping)),
		DefaultMapping: disc.DefaultMapping,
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
