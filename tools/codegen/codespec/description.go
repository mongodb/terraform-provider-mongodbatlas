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
	nestedConditions := buildNestedConditions(disc, attrs, isDataSource)
	defaultSentences := buildDefaultSentences(disc, attrs, isDataSource)

	discriminatorPropName := disc.PropertyName.TFSchemaName
	for i := range attrs {
		attr := &attrs[i]
		isDiscriminatorProp := attr.TFSchemaName == discriminatorPropName
		conditions := nestedConditions[attr.TFSchemaName]
		defaults := defaultSentences[attr.TFSchemaName]
		if attr.Description == nil && len(conditions) == 0 && len(defaults) == 0 {
			continue
		}

		var parts []string
		if !isDiscriminatorProp {
			if info, found := reverseIndex[attr.TFSchemaName]; found {
				// The root prefix is kept even when the description is nil so attributes
				// carrying nested-condition prose stay grouped under their parent type in
				// the published docs (the doc post-processor strips leading prefixes).
				if prefix := buildPrefix(info, discriminatorPropName, isDataSource); prefix != "" {
					parts = append(parts, prefix)
				}
			}
			parts = append(parts, nestedConditionSentences(conditions, isDataSource || attr.ComputedOptionalRequired == Computed)...)
		}
		// The default sentence goes after the root prefix (so the selector stays grouped under its
		// parent type) and before the original description.
		parts = append(parts, defaults...)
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
func buildNestedConditions(disc *Discriminator, attrs Attributes, isDataSource bool) map[string][]nestedCondition {
	conditions := make(map[string][]nestedCondition)
	for _, typeName := range slices.Sorted(maps.Keys(disc.Mapping)) {
		variant := disc.Mapping[typeName]
		if variant.Discriminator == nil {
			continue
		}
		condition := fmt.Sprintf("%s is %q", disc.PropertyName.TFSchemaName, typeName)
		if conditionClaimsOmission(disc, typeName, nil, attrs, isDataSource) {
			condition += omissionSuffix
		}
		collectNestedConditions(conditions, variant.Discriminator, condition, &variant, attrs, isDataSource)
	}
	for name := range conditions {
		slices.SortFunc(conditions[name], func(a, b nestedCondition) int {
			return strings.Compare(a.condition, b.condition)
		})
	}
	return conditions
}

// omissionSuffix mirrors the generated validator wording, which falls back to the default variant
// when the selector is omitted, e.g. `type is "OTEL" and auth_type is "HEADER" (or omitted)`.
const omissionSuffix = " (or omitted)"

// conditionClaimsOmission reports whether the condition clause for variant typeName of disc may
// claim the omission fallback: the declared default variant only, resources only, the selector
// writable (not computed-only read-only output, not required — which can never be omitted), and the
// selector not itself required by the parent variant, in which case the parent validator rejects
// omission. Uses DefaultMapping (or the discriminator_default config override feeding it) — never
// inferred from names.
func conditionClaimsOmission(disc *Discriminator, typeName string, parentVariant *DiscriminatorType, attrs Attributes, isDataSource bool) bool {
	if isDataSource || disc.DefaultMapping == "" || disc.DefaultMapping != typeName {
		return false
	}
	selector, found := findAttrByTFSchemaName(attrs, disc.PropertyName.TFSchemaName)
	if !found {
		return false
	}
	if selector.ComputedOptionalRequired == Computed || selector.ComputedOptionalRequired == Required {
		return false
	}
	return parentVariant == nil || !variantRequiresAttr(parentVariant, disc.PropertyName.TFSchemaName)
}

// variantRequiresAttr reports whether the variant's required list contains the attribute.
func variantRequiresAttr(variant *DiscriminatorType, tfSchemaName string) bool {
	return slices.ContainsFunc(variant.Required, func(r DiscriminatorAttrName) bool {
		return r.TFSchemaName == tfSchemaName
	})
}

// collectNestedConditions walks a nested discriminator tree, appending condition entries for each
// attribute governed by its variants. ancestorCond carries the accumulated parent conditions,
// e.g. `type is "OTEL"`; parentVariant is the variant of the parent discriminator that governs the
// nested selector's omission claim.
func collectNestedConditions(conditions map[string][]nestedCondition, nested *Discriminator, ancestorCond string, parentVariant *DiscriminatorType, attrs Attributes, isDataSource bool) {
	for _, typeName := range slices.Sorted(maps.Keys(nested.Mapping)) {
		variant := nested.Mapping[typeName]
		condition := fmt.Sprintf("%s and %s is %q", ancestorCond, nested.PropertyName.TFSchemaName, typeName)
		if conditionClaimsOmission(nested, typeName, parentVariant, attrs, isDataSource) {
			condition += omissionSuffix
		}
		for _, attrName := range variant.Allowed {
			if attrName.TFSchemaName == nested.PropertyName.TFSchemaName {
				continue
			}
			required := slices.ContainsFunc(variant.Required, func(r DiscriminatorAttrName) bool {
				return r.TFSchemaName == attrName.TFSchemaName
			})
			if required || !governedByDeeperVariant(variant.Discriminator, attrName.TFSchemaName) {
				// Attributes governed by a deeper discriminator get their entries from
				// that deeper level, which includes this condition as an ancestor.
				conditions[attrName.TFSchemaName] = append(conditions[attrName.TFSchemaName], nestedCondition{
					condition: condition,
					required:  required,
				})
			}
		}
		if variant.Discriminator != nil {
			collectNestedConditions(conditions, variant.Discriminator, condition, &variant, attrs, isDataSource)
		}
	}
}

// buildDefaultSentences returns, per selector attribute TF schema name, the sentence describing the
// discriminator's effective default (model default_mapping; a discriminator_default config override
// wins over the spec defaultMapping with a warning), e.g. `Defaults to "HEADER" when omitted.`
// Every context in which the selector can be omitted is tracked: if any allowed use declares no
// default, or the defaults differ across uses, each claim is qualified by its parent condition.
// No sentence for data sources or for read-only/required selectors, which can never be omitted.
func buildDefaultSentences(disc *Discriminator, attrs Attributes, isDataSource bool) map[string][]string {
	uses := map[string][]defaultUse{}
	collectDefaultUses(uses, disc, "", nil, attrs, isDataSource)

	sentences := make(map[string][]string, len(uses))
	for name, selectorUses := range uses {
		defs := make([]string, 0, len(selectorUses))
		hasUngovernedUse := false
		for _, u := range selectorUses {
			if u.def == "" {
				// An allowed use that declares no default: an unconditional claim would overreach.
				hasUngovernedUse = true
				continue
			}
			defs = append(defs, u.def)
		}
		slices.Sort(defs)
		defs = slices.Compact(defs)
		if len(defs) == 1 && !hasUngovernedUse {
			sentences[name] = []string{fmt.Sprintf("Defaults to %q when omitted.", defs[0])}
			continue
		}
		qualified := make([]string, 0, len(selectorUses))
		for _, u := range selectorUses {
			if u.def == "" {
				continue
			}
			qualified = append(qualified, fmt.Sprintf("When %s, defaults to %q when omitted.", u.qualifier, u.def))
		}
		slices.Sort(qualified)
		sentences[name] = slices.Compact(qualified)
	}
	return sentences
}

// defaultUse is one context in which a selector can be omitted: its effective default (empty when
// the context declares none) and the parent condition naming the context.
type defaultUse struct {
	def       string
	qualifier string
}

// collectDefaultUses records every omission context of a discriminator's selector. A nested
// selector's contexts are the parent variants that allow it: variants carrying a nested
// discriminator for it contribute their default; variants allowing it without one (or without any
// nested selector) contribute an ungoverned use, which forces per-parent qualification. Uses where
// the parent variant itself requires the selector are skipped — omission is impossible there.
func collectDefaultUses(uses map[string][]defaultUse, disc *Discriminator, qualifier string, parentVariant *DiscriminatorType, attrs Attributes, isDataSource bool) {
	name := disc.PropertyName.TFSchemaName
	selector, found := findAttrByTFSchemaName(attrs, name)
	if found && !isDataSource &&
		selector.ComputedOptionalRequired != Computed && selector.ComputedOptionalRequired != Required {
		if parentVariant != nil && variantRequiresAttr(parentVariant, name) {
			// The parent variant requires the selector, so omission is impossible on this path and
			// it claims nothing — but it still counts as an ungoverned use, forcing the default
			// claims of the other paths to be qualified by their parents.
			uses[name] = append(uses[name], defaultUse{qualifier: qualifier})
		} else {
			uses[name] = append(uses[name], defaultUse{def: disc.DefaultMapping, qualifier: qualifier})
		}
	}
	for _, typeName := range slices.Sorted(maps.Keys(disc.Mapping)) {
		variant := disc.Mapping[typeName]
		if variant.Discriminator == nil {
			continue
		}
		nestedQualifier := qualifier
		if nestedQualifier != "" {
			nestedQualifier += " and "
		}
		nestedQualifier += fmt.Sprintf("%s is %q", disc.PropertyName.TFSchemaName, typeName)
		collectDefaultUses(uses, variant.Discriminator, nestedQualifier, &variant, attrs, isDataSource)
	}
	// Sibling variants that allow a nested selector without declaring its default (or without any
	// nested selector) are ungoverned uses for that selector.
	nestedSelectors := map[string]bool{}
	for _, variant := range disc.Mapping {
		if variant.Discriminator != nil {
			nestedSelectors[variant.Discriminator.PropertyName.TFSchemaName] = true
		}
	}
	for selectorName := range nestedSelectors {
		for _, typeName := range slices.Sorted(maps.Keys(disc.Mapping)) {
			variant := disc.Mapping[typeName]
			if variant.Discriminator != nil && variant.Discriminator.PropertyName.TFSchemaName == selectorName {
				continue // its own use was recorded above
			}
			if !slices.ContainsFunc(variant.Allowed, func(a DiscriminatorAttrName) bool {
				return a.TFSchemaName == selectorName
			}) {
				continue
			}
			selector, found := findAttrByTFSchemaName(attrs, selectorName)
			if !found || isDataSource ||
				selector.ComputedOptionalRequired == Computed || selector.ComputedOptionalRequired == Required {
				continue
			}
			nestedQualifier := qualifier
			if nestedQualifier != "" {
				nestedQualifier += " and "
			}
			nestedQualifier += fmt.Sprintf("%s is %q", disc.PropertyName.TFSchemaName, typeName)
			// A sibling variant requiring the selector makes omission impossible there; like all
			// ungoverned uses it claims nothing but forces qualification of the default claims.
			uses[selectorName] = append(uses[selectorName], defaultUse{qualifier: nestedQualifier})
		}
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

// findAttrByTFSchemaName returns the attribute with the given TF schema name, if present.
func findAttrByTFSchemaName(attrs Attributes, tfSchemaName string) (*Attribute, bool) {
	for i := range attrs {
		if attrs[i].TFSchemaName == tfSchemaName {
			return &attrs[i], true
		}
	}
	return nil, false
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
