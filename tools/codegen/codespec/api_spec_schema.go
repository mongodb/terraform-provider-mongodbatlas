package codespec

import (
	"errors"
	"fmt"
	"log"
	"slices"
	"strings"

	"github.com/pb33f/go-yaml"
	"github.com/pb33f/libopenapi/datamodel/high/base"
	high "github.com/pb33f/libopenapi/datamodel/high/v3"
)

const discriminatorExtensionKey = "x-xgen-discriminator"

const arraySemanticExtensionKey = "x-xgen-array-semantic"

const (
	arraySemanticList = "list"
	arraySemanticSet  = "set"
)

var ErrInvalidArraySemantic = errors.New("invalid " + arraySemanticExtensionKey + " value")

const serverComputedImmutableExtensionKey = "x-xgen-server-computed-immutable"

const serverComputedWhenClientOmittedExtensionKey = "x-xgen-server-computed-when-client-omitted"

const hiddenEnvExtensionKey = "x-xgen-hidden-env"

// xgenExtensionPrefix matches every x-xgen-* vendor extension key.
const xgenExtensionPrefix = "x-xgen-"

// DefaultTargetEnv is the environment the Terraform provider targets and the default of the
// codegen target-env option: elements hidden in this environment per x-xgen-hidden-env are not
// generated, and generation fails for elements that cannot be dropped (path params, operations).
const DefaultTargetEnv = "prod"

// yamlStrTag is the YAML tag of string scalars, used to reject non-string envs values.
const yamlStrTag = "!!str"

// DiscriminatorExtension represents the raw x-xgen-discriminator extension as declared in the OpenAPI spec.
type DiscriminatorExtension struct {
	Mapping      map[string]DiscriminatorExtensionType `yaml:"mapping"`
	PropertyName string                                `yaml:"propertyName"`
	// DefaultMapping optionally names a Mapping key applied when the selector property is omitted (null),
	// declared as x-xgen-discriminator.defaultMapping in the spec.
	DefaultMapping string `yaml:"defaultMapping,omitempty"`
}

type DiscriminatorExtensionType struct {
	// Discriminator is an optional nested discriminator scoped to this variant, declared as
	// x-xgen-discriminator.mapping.<value>.discriminator in the spec. Its propertyName must be
	// one of Properties because it discriminates a sibling attribute of the same object.
	Discriminator *DiscriminatorExtension `yaml:"discriminator,omitempty"`
	Properties    []string                `yaml:"properties,omitempty"`
	Required      []string                `yaml:"required,omitempty"`
}

type APISpecSchema struct {
	Schema *base.Schema
	Type   string
}

type APISpecResource struct {
	Description        *string
	DeprecationMessage *string
	CreateOp           *high.Operation
	ReadOp             *high.Operation
	UpdateOp           *high.Operation
	DeleteOp           *high.Operation
}

func (s *APISpecSchema) GetComputability(name string) ComputedOptionalRequired {
	if slices.Contains(s.Schema.Required, name) {
		return Required
	}

	return Optional
}

func (s *APISpecSchema) GetDeprecationMessage() *string {
	if s.Schema.Deprecated == nil || !(*s.Schema.Deprecated) {
		return nil
	}

	deprecationMessage := "This attribute has been deprecated"

	return &deprecationMessage
}

func (s *APISpecSchema) GetDescription() *string {
	if s.Schema.Description == "" {
		return nil
	}

	return &s.Schema.Description
}

func (s *APISpecSchema) IsSensitive() bool {
	return s.Schema.Format == OASFormatPassword
}

// GetXGenDiscriminator extracts the raw x-xgen-discriminator extension from the schema.
// Returns nil if the extension is absent or cannot be decoded.
func (s *APISpecSchema) GetXGenDiscriminator() *DiscriminatorExtension {
	if s.Schema.Extensions == nil {
		return nil
	}

	node, ok := s.Schema.Extensions.Get(discriminatorExtensionKey)
	if !ok || node == nil {
		return nil
	}

	var result DiscriminatorExtension
	if err := node.Decode(&result); err != nil {
		log.Printf("[WARN] Failed to decode %s extension: %s", discriminatorExtensionKey, err)
		return nil
	}

	return &result
}

// GetXGenArraySemantic returns the declared array semantic ("list" or "set"), or nil if the
// extension is absent. It returns an error wrapping ErrInvalidArraySemantic when the value is
// malformed or not one of the allowed values, so generation fails wherever the property appears.
func (s *APISpecSchema) GetXGenArraySemantic() (*string, error) {
	if s.Schema.Extensions == nil {
		return nil, nil
	}

	node, ok := s.Schema.Extensions.Get(arraySemanticExtensionKey)
	if !ok || node == nil {
		return nil, nil
	}

	var value string
	if err := node.Decode(&value); err != nil {
		return nil, fmt.Errorf("%w: %s", ErrInvalidArraySemantic, err)
	}

	if value != arraySemanticList && value != arraySemanticSet {
		return nil, fmt.Errorf("%w: %q, expected %q or %q", ErrInvalidArraySemantic, value, arraySemanticList, arraySemanticSet)
	}

	return &value, nil
}

// GetXGenServerComputedImmutable reports whether the property is annotated with the
// x-xgen-server-computed-immutable extension set to true. Returns false if the extension is absent
// or cannot be decoded.
func (s *APISpecSchema) GetXGenServerComputedImmutable() bool {
	if s.Schema.Extensions == nil {
		return false
	}

	node, ok := s.Schema.Extensions.Get(serverComputedImmutableExtensionKey)
	if !ok || node == nil {
		return false
	}

	var value bool
	if err := node.Decode(&value); err != nil {
		log.Printf("[WARN] Failed to decode %s extension: %s", serverComputedImmutableExtensionKey, err)
		return false
	}

	return value
}

// GetXGenServerComputedWhenClientOmitted reports whether the property is annotated with the
// x-xgen-server-computed-when-client-omitted extension set to true. Returns false if the extension
// is absent or cannot be decoded.
func (s *APISpecSchema) GetXGenServerComputedWhenClientOmitted() bool {
	if s.Schema.Extensions == nil {
		return false
	}

	node, ok := s.Schema.Extensions.Get(serverComputedWhenClientOmittedExtensionKey)
	if !ok || node == nil {
		return false
	}

	var value bool
	if err := node.Decode(&value); err != nil {
		log.Printf("[WARN] Failed to decode %s extension: %s", serverComputedWhenClientOmittedExtensionKey, err)
		return false
	}

	return value
}

// GetXGenHiddenEnvs returns the environment tokens declared in the `envs` field of the
// x-xgen-hidden-env extension. `envs` can be a single string (comma-separated values are split) or
// a list of environment names. The second return value is false when the extension is present but
// malformed, so callers can fail closed instead of silently treating the property as visible.
func (s *APISpecSchema) GetXGenHiddenEnvs() ([]string, bool) {
	if s.Schema.Extensions == nil {
		return nil, true
	}

	node, ok := s.Schema.Extensions.Get(hiddenEnvExtensionKey)
	if !ok || node == nil {
		return nil, true
	}

	var ext struct {
		Envs yaml.Node `yaml:"envs"`
	}
	if err := node.Decode(&ext); err != nil {
		log.Printf("[WARN] Failed to decode %s extension: %s", hiddenEnvExtensionKey, err)
		return nil, false
	}

	return envTokensFromNode(&ext.Envs)
}

func envTokensFromNode(node *yaml.Node) ([]string, bool) {
	if node == nil || node.Kind == 0 { // Kind 0 means the `envs` field was absent
		return nil, false
	}
	switch node.Kind {
	case yaml.ScalarNode:
		if node.Tag != yamlStrTag {
			log.Printf("[WARN] Unexpected value for %s extension, expected a string or a list of environment names, got tag %q", hiddenEnvExtensionKey, node.Tag)
			return nil, false
		}
		tokens := splitEnvTokens(node.Value)
		// an empty value (e.g. `envs: ""` or `envs: null`) declares nothing usable, so it is
		// treated as malformed and the caller fails closed
		return tokens, len(tokens) > 0
	case yaml.SequenceNode:
		var tokens []string
		for _, item := range node.Content {
			if item != nil && item.Tag != yamlStrTag {
				log.Printf("[WARN] Unexpected value for %s extension, expected a list of environment names, got tag %q", hiddenEnvExtensionKey, item.Tag)
				return nil, false
			}
			tokens = append(tokens, splitEnvTokens(item.Value)...)
		}
		return tokens, len(tokens) > 0
	case yaml.DocumentNode, yaml.MappingNode, yaml.AliasNode, yaml.StreamNode:
		log.Printf("[WARN] Unexpected structure for %s extension, expected a string or a list of environment names", hiddenEnvExtensionKey)
		return nil, false
	}
	return nil, false
}

func splitEnvTokens(value string) []string {
	var tokens []string
	for token := range strings.SplitSeq(value, ",") {
		if token = strings.TrimSpace(token); token != "" {
			tokens = append(tokens, token)
		}
	}
	return tokens
}

// hiddenEnvTokensMatch reports whether any of the x-xgen-hidden-env tokens hides the given
// environment, so the provider never hides less than the upstream mongodb/openapi filter, which
// matches by substring containment: tokens equal to the environment hide silently, tokens that
// only contain it (e.g. a future `prod-eu`) hide with a [WARN] about the inexact match.
func hiddenEnvTokensMatch(tokens []string, env string) bool {
	// defensive guard: strings.Contains(x, "") is always true, so an empty env would hide every
	// element that carries any marker — a silent partial hide. The target env is defaulted to
	// "prod" in ToCodeSpecModel (the only defaulting point); reaching the matcher empty is a bug
	// and must fail loudly instead.
	if env == "" {
		panic(fmt.Sprintf("empty environment passed to the %s matcher", hiddenEnvExtensionKey))
	}
	for _, token := range tokens {
		if token == env {
			return true
		}
		if strings.Contains(token, env) {
			log.Printf("[WARN] %s token %q matched environment %q only as a substring; hiding the property to avoid leaking a non-public field", hiddenEnvExtensionKey, token, env)
			return true
		}
	}
	return false
}

// IsHiddenForEnv reports whether the property is hidden in the given environment per the
// x-xgen-hidden-env extension. The marker can sit on the property itself or on any schema reached
// through an allOf/oneOf/anyOf composition branch (e.g. a `$ref` wrapper annotated by the upstream
// environment filter), so composition branches are inspected too. A malformed marker fails closed:
// the schema is treated as hidden and a [WARN] is logged. Callers pass the environment being
// generated for (the default target is "prod").
func (s *APISpecSchema) IsHiddenForEnv(env string) bool {
	return schemaIsHiddenForEnv(s.Schema, env, map[*base.Schema]bool{})
}

func schemaIsHiddenForEnv(schema *base.Schema, env string, visited map[*base.Schema]bool) bool {
	if schema == nil || visited[schema] { // visited guards against reference cycles
		return false
	}
	visited[schema] = true

	tokens, ok := (&APISpecSchema{Schema: schema}).GetXGenHiddenEnvs()
	if !ok {
		log.Printf("[WARN] Malformed %s extension, treating the schema as hidden in %q (fail closed)", hiddenEnvExtensionKey, env)
		return true
	}
	if hiddenEnvTokensMatch(tokens, env) {
		return true
	}

	for _, branches := range [][]*base.SchemaProxy{schema.AllOf, schema.OneOf, schema.AnyOf} {
		for i := range branches {
			built, err := branches[i].BuildSchema()
			if err != nil {
				continue
			}
			if schemaIsHiddenForEnv(built, env, visited) {
				return true
			}
		}
	}
	return false
}

// proxyIsHiddenForEnv evaluates hidden-ness on the raw schema proxy, before BuildSchema runs, so a
// hidden property whose shape BuildSchema cannot infer is skipped instead of aborting generation.
// A proxy that cannot be resolved at all returns false: BuildSchema surfaces the real error then.
func proxyIsHiddenForEnv(proxy *base.SchemaProxy, env string) bool {
	raw, err := proxy.BuildSchema()
	if err != nil {
		return false
	}
	return schemaIsHiddenForEnv(raw, env, map[*base.Schema]bool{})
}
