package schema

import (
	"fmt"
	"maps"
	"slices"
	"strings"

	"github.com/mongodb/terraform-provider-mongodbatlas/tools/codegen/codespec"
)

const (
	importCustomValidator  = "github.com/mongodb/terraform-provider-mongodbatlas/internal/common/autogen/customvalidator"
	customValidatorPkgName = "customvalidator"
)

// discriminatorValidatorProperty generates a single ValidateDiscriminator call for a discriminator string attribute.
// It returns just the validator entry; the wrapping Validators: []validator.String{...} block is handled by commonProperties.
func discriminatorValidatorProperty(disc *codespec.Discriminator) CodeStatement {
	code := fmt.Sprintf("%s.ValidateDiscriminator(%s)", customValidatorPkgName, discriminatorDefinitionCode(disc))
	return CodeStatement{
		Code:    code,
		Imports: []string{importCustomValidator},
	}
}

// discriminatorDefinitionCode generates a DiscriminatorDefinition literal. It is recursive because
// a variant can carry a nested discriminator (see variantDefinitionCode).
func discriminatorDefinitionCode(disc *codespec.Discriminator) string {
	var mappingEntries []string
	for _, key := range sortedDiscriminatorKeys(disc.Mapping) {
		mappingEntries = append(mappingEntries, variantDefinitionCode(key, disc.Mapping[key]))
	}

	if disc.DefaultMapping != "" {
		return fmt.Sprintf(`%[1]s.DiscriminatorDefinition{
			Mapping: map[string]%[1]s.VariantDefinition{
				%[2]s
			},
			DefaultVariant: %[3]q,
		}`, customValidatorPkgName, strings.Join(mappingEntries, "\n"), disc.DefaultMapping)
	}

	return fmt.Sprintf(`%[1]s.DiscriminatorDefinition{
			Mapping: map[string]%[1]s.VariantDefinition{
				%[2]s
			},
		}`, customValidatorPkgName, strings.Join(mappingEntries, "\n"))
}

func variantDefinitionCode(key string, variant codespec.DiscriminatorType) string {
	nested := variant.Discriminator
	if nested != nil && nested.SkipValidation {
		nested = nil
	}
	if len(variant.Allowed) == 0 && len(variant.Required) == 0 && nested == nil {
		return fmt.Sprintf(`%q: {},`, key)
	}

	allowed := tfSchemaNames(variant.Allowed)
	required := tfSchemaNames(variant.Required)
	var fields []string
	if len(allowed) > 0 {
		fields = append(fields, fmt.Sprintf("Allowed: []string{%s}", `"`+strings.Join(allowed, `", "`)+`"`))
	}
	if len(required) > 0 {
		fields = append(fields, fmt.Sprintf("Required: []string{%s}", `"`+strings.Join(required, `", "`)+`"`))
	}
	if nested != nil {
		fields = append(fields, fmt.Sprintf("Nested: &%[1]s.NestedDiscriminator{\nProperty: %[2]q,\nDefinition: %[3]s,\n}",
			customValidatorPkgName, nested.PropertyName.TFSchemaName, discriminatorDefinitionCode(nested)))
	}

	return fmt.Sprintf("%q: {\n%s,\n},", key, strings.Join(fields, ",\n"))
}

func sortedDiscriminatorKeys(mapping map[string]codespec.DiscriminatorType) []string {
	return slices.Sorted(maps.Keys(mapping))
}

func tfSchemaNames(names []codespec.DiscriminatorAttrName) []string {
	result := make([]string, len(names))
	for i, n := range names {
		result[i] = n.TFSchemaName
	}
	return result
}
