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

// nestedCondition pairs a fully-qualified condition with whether the attribute is required by it.
// Wording is chosen at enhancement time, when the attribute's computability is known.
type nestedCondition struct {
	condition string
	required  bool
}

func enhanceCurrentLevel(attrs Attributes, disc *Discriminator, isDataSource bool) {
	if disc == nil {
		return
	}

	reverseIndex := buildReverseIndex(disc)
	nestedConditions := buildNestedConditions(disc)

	discriminatorPropName := disc.PropertyName.TFSchemaName
	for i := range attrs {
		attr := &attrs[i]
		if attr.TFSchemaName == discriminatorPropName {
			continue
		}
		conditions := nestedConditions[attr.TFSchemaName]
		if attr.Description == nil && len(conditions) == 0 {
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
		parts = append(parts, nestedConditionSentences(conditions, isDataSource || attr.ComputedOptionalRequired == Computed)...)
		if attr.Description != nil {
			parts = append(parts, *attr.Description)
		}
		enhanced := strings.Join(parts, " ")
		attr.Description = &enhanced
	}
}

// nestedConditionSentences words each nested condition like the generated validator errors.
// Read-only leaves (computed-only attributes and all data source attributes) are not configurable,
// so every condition on them uses `Applies when ...`; writable ones distinguish
// `Must be set when ...` (required by the nested variant) from `Optional when ...`
// (allowed only). Entries arrive sorted by condition, so output is deterministic.
func nestedConditionSentences(conditions []nestedCondition, readOnly bool) []string {
	sentences := make([]string, 0, len(conditions))
	seen := make(map[string]bool, len(conditions))
	for _, c := range conditions {
		var sentence string
		switch {
		case readOnly:
			sentence = fmt.Sprintf("Applies when %s.", c.condition)
		case c.required:
			sentence = fmt.Sprintf("Must be set when %s.", c.condition)
		default:
			sentence = fmt.Sprintf("Optional when %s.", c.condition)
		}
		if !seen[sentence] {
			seen[sentence] = true
			sentences = append(sentences, sentence)
		}
	}
	return sentences
}

// buildNestedConditions returns, per attribute TF schema name, the conditions under which
// variant-scoped nested discriminators require or allow it (a variant of a discriminator carrying
// its own discriminator), e.g. `type is "OTEL" and auth_type is "HEADER"`. Attributes governed by
// an even deeper discriminator only get entries at that deepest level, with the full ancestor
// conditions. Entries are sorted by condition for deterministic output.
func buildNestedConditions(disc *Discriminator) map[string][]nestedCondition {
	conditions := make(map[string][]nestedCondition)
	for _, typeName := range slices.Sorted(maps.Keys(disc.Mapping)) {
		variant := disc.Mapping[typeName]
		if variant.Discriminator == nil {
			continue
		}
		condition := fmt.Sprintf("%s is %q", disc.PropertyName.TFSchemaName, typeName)
		collectNestedConditions(conditions, variant.Discriminator, condition, requiredSet(&variant))
	}
	for name := range conditions {
		slices.SortFunc(conditions[name], func(a, b nestedCondition) int {
			return strings.Compare(a.condition, b.condition)
		})
	}
	return conditions
}

// collectNestedConditions walks a nested discriminator tree, appending condition entries for each
// attribute governed by its variants. ancestorCond carries the accumulated parent conditions,
// e.g. `type is "OTEL"`.
func collectNestedConditions(conditions map[string][]nestedCondition, nested *Discriminator, ancestorCond string, ancestorRequired map[string]bool) {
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
			// Attributes an ancestor variant requires are covered at the requiring level (the root
			// `Required for type: ...` prefix or a shallower "Must be set when"), so deeper levels skip
			// them: a deeper "Must be set when" would be redundant, and a deeper "Optional when" would
			// contradict the validator, which rejects omission there.
			if !ancestorRequired[attrName.TFSchemaName] && (required || !governedByDeeperVariant(variant.Discriminator, attrName.TFSchemaName)) {
				// Attributes governed by a deeper discriminator get their entries from
				// that deeper level, which includes this condition as an ancestor.
				conditions[attrName.TFSchemaName] = append(conditions[attrName.TFSchemaName], nestedCondition{
					condition: condition,
					required:  required,
				})
			}
		}
		if variant.Discriminator != nil {
			deeperRequired := make(map[string]bool, len(ancestorRequired)+len(variant.Required))
			maps.Copy(deeperRequired, ancestorRequired)
			maps.Copy(deeperRequired, requiredSet(&variant))
			collectNestedConditions(conditions, variant.Discriminator, condition, deeperRequired)
		}
	}
}

// requiredSet returns the variant's required attributes as a set.
func requiredSet(variant *DiscriminatorType) map[string]bool {
	set := make(map[string]bool, len(variant.Required))
	for _, r := range variant.Required {
		set[r.TFSchemaName] = true
	}
	return set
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
