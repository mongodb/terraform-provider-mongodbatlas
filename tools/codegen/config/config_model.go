package config

type Config struct {
	Resources map[string]Resource `yaml:"resources"`
}

type Resource struct {
	Create             *APIOperation `yaml:"create"`
	Read               *APIOperation `yaml:"read"`
	Update             *APIOperation `yaml:"update"`
	Delete             *APIOperation `yaml:"delete"`
	MoveState          *MoveState    `yaml:"move_state"`
	IDAttributes       []string      `yaml:"id_attributes"`
	DeprecationMessage *string       `yaml:"deprecation_message"`
	DataSources        *DataSources  `yaml:"datasources"`    // when defined, data source(s) are generated with independent schema options
	VersionHeader      string        `yaml:"version_header"` // pins the API version; when not defined, each operation uses its newest version in the API Spec (same as for its schema)
	SchemaOptions      SchemaOptions `yaml:"schema"`
}

// DataSources defines the configuration for generating data sources independently from resources
type DataSources struct {
	Read *APIOperation `yaml:"read"` // singular data source read operation
	List *APIOperation `yaml:"list"` // plural data source list operation
	// PluralOverrides apply to the plural data source only, for when it needs different settings than the singular one
	// for an attribute with the same path (e.g. a filter query param sharing its name with an output attribute). A key
	// here replaces the whole entry for the same path in schema.overrides, so an empty entry (`{}`) opts the plural out
	// of a shared override. Keys are exact paths: a key without the `results.` prefix targets a root-level attribute,
	// never the one under `results`.
	PluralOverrides map[string]Override `yaml:"plural_overrides"`
	SchemaOptions   SchemaOptions       `yaml:"schema"` // data source specific schema options (aliases, overrides, ignores), shared by the singular and plural data sources
}

type APIOperation struct {
	Wait              *Wait  `yaml:"wait"`
	Path              string `yaml:"path"`
	Method            string `yaml:"method"`
	StaticRequestBody string `yaml:"static_request_body"`
	SchemaIgnore      bool   `yaml:"schema_ignore"`
	ResetsToDefaults  bool   `yaml:"resets_to_defaults"`
}

type Wait struct {
	StateProperty            string   `yaml:"state_property"`             // defined in camel case as found in API response body, e.g. "stateName"
	ErrorDescriptionProperty string   `yaml:"error_description_property"` // defined in camel case as found in API response body, e.g. "errorMessage"
	PendingStates            []string `yaml:"pending_states"`
	TargetStates             []string `yaml:"target_states"`
	TimeoutSeconds           int      `yaml:"timeout_seconds"`
	MinTimeoutSeconds        int      `yaml:"min_timeout_seconds"`
	DelaySeconds             int      `yaml:"delay_seconds"`
}

type MoveState struct {
	SourceResources []string `yaml:"source_resources"`
}

type SchemaOptions struct {
	Aliases   map[string]string   `yaml:"aliases"` // keys and values use camelCase (e.g., groupId: projectId, nestedObject.innerAttr: renamedAttr). Supports path params and request/response body fields via APIName preservation and apiname tag generation
	Overrides map[string]Override `yaml:"overrides"`
	Ignores   []string            `yaml:"ignores"`
	// DiscriminatorTypes optionally restricts a polymorphic schema's discriminator to the listed type
	// values. Use it when an endpoint reuses a broad shared schema but only supports a subset of its
	// types (e.g. failover connections reuse StreamsConnection but only support Kafka/Cluster). Pruning
	// keeps the generated docs' per-type sections, the "for type:" description prefixes, and the runtime
	// discriminator validation limited to the supported types. Empty means keep every type.
	//
	// LIMITATION: this is a single, schema-wide option, not per-attribute. It is applied to every
	// discriminator in the schema (root and nested) whose mapping contains all listed types, so it
	// assumes the schema has one polymorphic dimension. It cannot target a specific nested discriminator
	// and is unsuitable for a schema with multiple distinct polymorphic dimensions that share type
	// values (an unrelated nested discriminator whose universe is a superset of the listed types would
	// also be pruned). Discriminators that don't contain all listed types are left untouched.
	//
	// It only prunes discriminators at the object level (root and nested objects); a discriminator that is
	// scoped to one variant of another discriminator (DiscriminatorType.Discriminator) is never matched
	// directly, it is only dropped together with a pruned parent variant.
	//
	// This is a stopgap for downstream schemas that over-broadly reuse a shared type; prefer fixing the
	// source spec to expose only the supported types, and remove this option once no schema needs it.
	DiscriminatorTypes []string `yaml:"discriminator_types,omitempty"`
	// SkipRootNestedDiscriminators set to true ignores variant-scoped nested discriminators
	// declared on this resource's root request/response discriminator (a variant of a
	// discriminator carrying its own discriminator, emitted behind the `--nested-discriminators`
	// flatten flag). The root discriminator is then generated exactly as if the spec had no
	// nested entries: flattened variants, no nested runtime validation, and no nested-condition
	// sentences in attribute descriptions. Discriminators on nested objects are unaffected, and
	// so are other resources sharing the schema. Use it while a resource has not yet adopted
	// nested discriminators, so the spec gaining nested entries does not change its generated
	// code. Defaults to false (nested entries are kept).
	SkipRootNestedDiscriminators bool `yaml:"skip_root_nested_discriminators,omitempty"`
	ExpandedModel                bool `yaml:"expanded_model"`
}

type Override struct {
	Computability    *Computability `yaml:"computability,omitempty"`
	Sensitive        *bool          `yaml:"sensitive"`
	RequestBodyUsage *ReqBodyUsage  `yaml:"request_body_usage,omitempty"`
	// DiscriminatorDefault optionally declares, on the selector attribute, the discriminator variant applied
	// when the attribute is omitted (null). The config value wins over a spec-declared defaultMapping
	// (a differing value logs a warning during generation so the override stays visible); generation still
	// fails when the value names no mapping key. The key name is illustrative pending agreement with the
	// API platform team. Resources only: data sources emit no discriminator validation.
	DiscriminatorDefault string         `yaml:"discriminator_default,omitempty"`
	SkipStateListMerge   *bool          `yaml:"skip_state_list_merge"`
	ImmutableComputed    *bool          `yaml:"immutable_computed"` // Generates UseStateForUnknown() plan modifier; only meaningful for computed/computed_optional attributes on resource schemas (not data sources).
	Type                 *Type          `yaml:"type"`
	Description          string         `yaml:"description"`
	PlanModifiers        []PlanModifier `yaml:"plan_modifiers"`
	Validators           []Validator    `yaml:"validators"`
	IgnoreValidators     []string       `yaml:"ignore_validators"`
}

type PlanModifier struct {
	Definition string   `yaml:"definition"`
	Imports    []string `yaml:"imports"`
}

type Validator struct {
	Definition string   `yaml:"definition"`
	Imports    []string `yaml:"imports"`
}

type Computability struct {
	Optional bool `yaml:"optional"`
	Computed bool `yaml:"computed"`
	Required bool `yaml:"required"`
}

type ReqBodyUsage string

const (
	SendNullAsNullOnUpdate  ReqBodyUsage = "send_null_as_null_on_update"  // attributes with null value are sent as null in update request body
	SendNullAsEmptyOnUpdate ReqBodyUsage = "send_null_as_empty_on_update" // attributes with null value are sent as empty in update request body (collections only)
)

type Type string

const (
	List Type = "list"
	Set  Type = "set"
)
