package codespec

import (
	"fmt"
	"maps"
	"slices"
	"strings"
)

const (
	DescriptionPrefixRequired = "Required for"
	DescriptionPrefixOptional = "Optional for"
	DescriptionPrefixApplies  = "Applies to"
)

// EnhanceDescriptionsWithDiscriminator prepends polymorphic type context to attribute descriptions.
// These prefixes serve two purposes: the doc post-processor parses them to generate per-type
// subsections in the published documentation, and they surface discriminator constraints in
// schema-aware tools (IDE autocompletion, LSP hovers) that display attribute descriptions.
// isDataSource=false (resources) distinguishes "Required for" vs "Optional for";
// isDataSource=true (data sources) always uses "Applies to" since all attributes are read-only.
func EnhanceDescriptionsWithDiscriminator(attrs Attributes, disc *Discriminator, isDataSource bool) {
	enhanceCurrentLevel(attrs, disc, isDataSource)

	for i := range attrs {
		attr := &attrs[i]
		if nested := attr.NestedObject(); nested != nil {
			EnhanceDescriptionsWithDiscriminator(nested.Attributes, nested.Discriminator, isDataSource)
		}
	}
}

type attrTypeInfo struct {
	requiredTypes []string
	optionalTypes []string
}

func enhanceCurrentLevel(attrs Attributes, disc *Discriminator, isDataSource bool) {
	if disc == nil {
		return
	}

	reverseIndex := buildReverseIndex(disc)
	nestedProse := buildNestedConditionProse(disc, isDataSource)

	discriminatorPropName := disc.PropertyName.TFSchemaName
	for i := range attrs {
		attr := &attrs[i]
		if attr.TFSchemaName == discriminatorPropName {
			continue
		}
		prose := nestedProse[attr.TFSchemaName]
		if attr.Description == nil && len(prose) == 0 {
			continue
		}

		var parts []string
		if info, found := reverseIndex[attr.TFSchemaName]; found {
			// The root prefix is kept even when the description is nil so attributes
			// carrying nested-condition prose stay grouped under their parent type in
			// the published docs (the doc post-processor strips leading prefixes).
			if prefix := buildPrefix(info, discriminatorPropName, isDataSource); prefix != "" {
				parts = append(parts, prefix)
			}
		}
		parts = append(parts, prose...)
		if attr.Description != nil {
			parts = append(parts, *attr.Description)
		}
		enhanced := strings.Join(parts, " ")
		attr.Description = &enhanced
	}
}

// buildNestedConditionProse returns, per attribute TF schema name, the plain-prose sentences
// describing when the attribute is required or allowed by variant-scoped nested discriminators
// (a variant of a discriminator carrying its own discriminator), e.g.
// `Must be set when type is "OTEL" and auth_type is "HEADER".` for resources and
// `Applies when ...` for data sources. Attributes only allowed by a nested variant get
// `Optional when ...` (or `Applies when ...` for data sources), except when they are governed
// by an even deeper discriminator, which emits the sentences itself with the full ancestor
// conditions. Sentences are sorted for deterministic output.
func buildNestedConditionProse(disc *Discriminator, isDataSource bool) map[string][]string {
	prose := make(map[string][]string)
	for _, typeName := range slices.Sorted(maps.Keys(disc.Mapping)) {
		variant := disc.Mapping[typeName]
		if variant.Discriminator == nil {
			continue
		}
		condition := fmt.Sprintf("%s is %q", disc.PropertyName.TFSchemaName, typeName)
		collectNestedConditionProse(prose, variant.Discriminator, condition, isDataSource)
	}
	for name := range prose {
		slices.Sort(prose[name])
	}
	return prose
}

// collectNestedConditionProse walks a nested discriminator tree, appending prose sentences for
// each attribute governed by its variants. ancestorCond carries the accumulated parent
// conditions, e.g. `type is "OTEL"`.
func collectNestedConditionProse(prose map[string][]string, nested *Discriminator, ancestorCond string, isDataSource bool) {
	for _, typeName := range slices.Sorted(maps.Keys(nested.Mapping)) {
		variant := nested.Mapping[typeName]
		condition := fmt.Sprintf("%s and %s is %q", ancestorCond, nested.PropertyName.TFSchemaName, typeName)
		for _, attrName := range variant.Allowed {
			if attrName.TFSchemaName == nested.PropertyName.TFSchemaName {
				continue
			}
			required := slices.ContainsFunc(variant.Required, func(r DiscriminatorAttrName) bool {
				return r.TFSchemaName == attrName.TFSchemaName
			})
			switch {
			case required:
				prose[attrName.TFSchemaName] = append(prose[attrName.TFSchemaName], nestedConditionSentence(condition, isDataSource, true))
			case !governedByDeeperVariant(variant.Discriminator, attrName.TFSchemaName):
				// Attributes governed by a deeper discriminator get their sentences from
				// that deeper level, which includes this condition as an ancestor.
				prose[attrName.TFSchemaName] = append(prose[attrName.TFSchemaName], nestedConditionSentence(condition, isDataSource, false))
			}
		}
		if variant.Discriminator != nil {
			collectNestedConditionProse(prose, variant.Discriminator, condition, isDataSource)
		}
	}
}

// nestedConditionSentence words the nested condition like the generated validator errors,
// e.g. `Must be set when type is "OTEL" and auth_type is "HEADER".` Data sources are read-only,
// so they always use `Applies when ...`.
func nestedConditionSentence(condition string, isDataSource, required bool) string {
	switch {
	case isDataSource:
		return fmt.Sprintf("Applies when %s.", condition)
	case required:
		return fmt.Sprintf("Must be set when %s.", condition)
	default:
		return fmt.Sprintf("Optional when %s.", condition)
	}
}

// governedByDeeperVariant reports whether the attribute is among the attributes allowed by any
// variant of a deeper discriminator, in which case the shallower level stays silent about it.
func governedByDeeperVariant(deeper *Discriminator, tfSchemaName string) bool {
	if deeper == nil {
		return false
	}
	for _, variant := range deeper.Mapping {
		if slices.ContainsFunc(variant.Allowed, func(a DiscriminatorAttrName) bool {
			return a.TFSchemaName == tfSchemaName
		}) {
			return true
		}
	}
	return false
}

func buildReverseIndex(disc *Discriminator) map[string]*attrTypeInfo {
	index := make(map[string]*attrTypeInfo)

	for typeName, variant := range disc.Mapping {
		requiredSet := make(map[string]bool, len(variant.Required))
		for _, r := range variant.Required {
			requiredSet[r.TFSchemaName] = true
		}

		for _, a := range variant.Allowed {
			info, ok := index[a.TFSchemaName]
			if !ok {
				info = &attrTypeInfo{}
				index[a.TFSchemaName] = info
			}
			if requiredSet[a.TFSchemaName] {
				info.requiredTypes = append(info.requiredTypes, typeName)
			} else {
				info.optionalTypes = append(info.optionalTypes, typeName)
			}
		}
	}

	for _, info := range index {
		slices.Sort(info.requiredTypes)
		slices.Sort(info.optionalTypes)
	}

	return index
}

func buildPrefix(info *attrTypeInfo, discriminatorName string, isDataSource bool) string {
	if isDataSource {
		allTypes := append(slices.Clone(info.requiredTypes), info.optionalTypes...)
		slices.Sort(allTypes)
		return fmt.Sprintf("%s %s: %s.", DescriptionPrefixApplies, discriminatorName, strings.Join(allTypes, ", "))
	}

	var parts []string
	if len(info.requiredTypes) > 0 {
		parts = append(parts, fmt.Sprintf("%s %s: %s.", DescriptionPrefixRequired, discriminatorName, strings.Join(info.requiredTypes, ", ")))
	}
	if len(info.optionalTypes) > 0 {
		parts = append(parts, fmt.Sprintf("%s %s: %s.", DescriptionPrefixOptional, discriminatorName, strings.Join(info.optionalTypes, ", ")))
	}
	return strings.Join(parts, " ")
}
