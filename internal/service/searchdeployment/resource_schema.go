package searchdeployment

import (
	"context"

	"github.com/hashicorp/terraform-plugin-framework-timeouts/resource/timeouts"
	"github.com/hashicorp/terraform-plugin-framework-validators/listvalidator"
	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/objectplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/mongodb/terraform-provider-mongodbatlas/internal/common/constant"
	"github.com/mongodb/terraform-provider-mongodbatlas/internal/common/customplanmodifier"
)

func ResourceSchema(ctx context.Context) schema.Schema {
	return schema.Schema{
		Attributes: map[string]schema.Attribute{
			"id": schema.StringAttribute{
				Computed:            true,
				MarkdownDescription: "Unique 24-hexadecimal digit string that identifies the search deployment.",
			},
			"cluster_name": schema.StringAttribute{
				Required: true,
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.RequiresReplace(),
				},
				MarkdownDescription: "Label that identifies the cluster to return the search nodes for.",
			},
			"project_id": schema.StringAttribute{
				Required: true,
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.RequiresReplace(),
				},
				MarkdownDescription: "Unique 24-hexadecimal digit string that identifies your project, also known as `groupId` in the official documentation.",
			},
			"specs": schema.ListNestedAttribute{
				Validators: []validator.List{
					listvalidator.SizeAtMost(1),
					listvalidator.SizeAtLeast(1),
				},
				Required: true,
				NestedObject: schema.NestedAttributeObject{
					Attributes: map[string]schema.Attribute{
						"instance_size": schema.StringAttribute{
							Required:            true,
							MarkdownDescription: "Hardware specification for the search node instance sizes. The [MongoDB Atlas API](https://www.mongodb.com/docs/atlas/reference/api-resources-spec/#tag/Atlas-Search/operation/createAtlasSearchDeployment) describes the valid values. More details can also be found in the [Search Node Documentation](https://www.mongodb.com/docs/atlas/cluster-config/multi-cloud-distribution/#search-tier).",
						},
						"node_count": schema.Int64Attribute{
							Required:            true,
							MarkdownDescription: "Number of search nodes in the cluster.",
						},
					},
				},
				MarkdownDescription: "List of settings that configure the search nodes for your cluster. This list is currently limited to defining a single element. This is the baseline size of the search deployment: when `auto_scaling` is enabled, Atlas may run a different tier, shown in `effective_specs`.",
			},
			"auto_scaling": schema.SingleNestedAttribute{
				Optional: true,
				Computed: true,
				PlanModifiers: []planmodifier.Object{
					objectplanmodifier.UseStateForUnknown(),
				},
				MarkdownDescription: "Settings that let Atlas change the Search Node tier of this search deployment on its own. Bounds apply to the whole deployment and Atlas scales each region and shard independently within them.",
				Attributes: map[string]schema.Attribute{
					"compute": schema.SingleNestedAttribute{
						Optional: true,
						Computed: true,
						PlanModifiers: []planmodifier.Object{
							objectplanmodifier.UseStateForUnknown(),
						},
						MarkdownDescription: "Settings that control Search Node tier scaling based on load.",
						Attributes: map[string]schema.Attribute{
							"enabled": schema.BoolAttribute{
								Optional:            true,
								Computed:            true,
								MarkdownDescription: "Flag that indicates whether Atlas raises the Search Node tier when the nodes are under sustained load. If set to `true`, you must also set `max_instance_tier`.",
							},
							"max_instance_tier": schema.StringAttribute{
								Optional:            true,
								Computed:            true,
								MarkdownDescription: "Highest Search Node tier that Atlas can scale up to, such as `S30` or `S140`. Required when `enabled` is `true`. These tier names (`S10` through `S140`) differ from the `instance_size` values used in `specs` (e.g. `S30_HIGHCPU_NVME`).",
							},
							"min_instance_tier": schema.StringAttribute{
								Optional:            true,
								Computed:            true,
								MarkdownDescription: "Lowest Search Node tier that Atlas can scale down to, such as `S30`. Required when `scale_down_enabled` is `true`. The Atlas API does not support scaling down yet, so setting this value currently returns an error. These tier names (`S10` through `S140`) differ from the `instance_size` values used in `specs`.",
							},
							"scale_down_enabled": schema.BoolAttribute{
								Optional:            true,
								Computed:            true,
								MarkdownDescription: "Flag that indicates whether Atlas lowers the Search Node tier when load drops. Takes effect only when `enabled` is `true`. If set to `true`, you must also set `min_instance_tier`. The Atlas API does not support scaling down yet, so setting this to `true` currently returns an error. Default is `false`.",
							},
						},
					},
				},
			},
			"effective_specs": schema.ListNestedAttribute{
				Computed:            true,
				MarkdownDescription: "Current sizes that the search deployment is actually running. When `auto_scaling` is enabled, Atlas scales each region and shard independently, so these values can differ from the baseline configured in `specs`.",
				NestedObject: schema.NestedAttributeObject{
					Attributes: map[string]schema.Attribute{
						"cloud_provider": schema.StringAttribute{
							Computed:            true,
							MarkdownDescription: "Cloud service provider on which the Search Nodes are provisioned.",
						},
						"instance_size": schema.StringAttribute{
							Computed:            true,
							MarkdownDescription: "Hardware specification (instance size) that the Search Nodes currently run.",
						},
						"node_count": schema.Int64Attribute{
							Computed:            true,
							MarkdownDescription: "Number of Search Nodes currently running for this configuration.",
						},
						"region_name": schema.StringAttribute{
							Computed:            true,
							MarkdownDescription: "Cloud provider region where the Search Nodes are provisioned.",
						},
						"shard_id": schema.StringAttribute{
							Computed:            true,
							MarkdownDescription: "Shard that owns this Search Node configuration.",
						},
					},
				},
			},
			"state_name": schema.StringAttribute{
				Computed:            true,
				MarkdownDescription: "Human-readable label that indicates the current operating condition of this search deployment.",
			},
			"timeouts": timeouts.Attributes(ctx, timeouts.Opts{
				Create:            true,
				Update:            true,
				Delete:            true,
				CreateDescription: constant.TimeoutDescriptionCreateUpdate(constant.DefaultTimeoutDocumentation),
				UpdateDescription: constant.TimeoutDescriptionCreateUpdate(constant.DefaultTimeoutDocumentation),
				DeleteDescription: constant.TimeoutDescriptionDelete(constant.DefaultTimeoutDocumentation),
			}),
			"skip_wait_on_update": schema.BoolAttribute{
				Description: "If true, the resource update is executed without waiting until the state is `IDLE`, making the operation faster. This might cause update errors to go unnoticed and lead to non-empty plans at the next terraform execution.",
				Optional:    true,
			},
			"delete_on_create_timeout": schema.BoolAttribute{
				Computed: true,
				Optional: true,
				PlanModifiers: []planmodifier.Bool{
					customplanmodifier.CreateOnlyBoolWithDefault(true),
				},
				MarkdownDescription: "Indicates whether to delete the resource being created if a timeout is reached when waiting for completion. When set to `true` and timeout occurs, it triggers the deletion and returns immediately without waiting for deletion to complete. When set to `false`, the timeout will not trigger resource deletion. If you suspect a transient error when the value is `true`, wait before retrying to allow resource deletion to finish. Default is `true`.",
			},
			"encryption_at_rest_provider": schema.StringAttribute{
				Computed:            true,
				MarkdownDescription: "Cloud service provider that manages your customer keys to provide an additional layer of Encryption At Rest for the cluster.",
			},
		},
	}
}

type TFSearchDeploymentRSModel struct {
	Specs                    types.List     `tfsdk:"specs"`
	AutoScaling              types.Object   `tfsdk:"auto_scaling"`
	EffectiveSpecs           types.List     `tfsdk:"effective_specs"`
	ID                       types.String   `tfsdk:"id"`
	ClusterName              types.String   `tfsdk:"cluster_name"`
	ProjectID                types.String   `tfsdk:"project_id"`
	StateName                types.String   `tfsdk:"state_name"`
	Timeouts                 timeouts.Value `tfsdk:"timeouts"`
	EncryptionAtRestProvider types.String   `tfsdk:"encryption_at_rest_provider"`
	SkipWaitOnUpdate         types.Bool     `tfsdk:"skip_wait_on_update"`
	DeleteOnCreateTimeout    types.Bool     `tfsdk:"delete_on_create_timeout"`
}

type TFSearchNodeSpecModel struct {
	InstanceSize types.String `tfsdk:"instance_size"`
	NodeCount    types.Int64  `tfsdk:"node_count"`
}

var SpecObjectType = types.ObjectType{AttrTypes: map[string]attr.Type{
	"instance_size": types.StringType,
	"node_count":    types.Int64Type,
}}

type TFAutoScalingModel struct {
	Compute types.Object `tfsdk:"compute"`
}

type TFComputeAutoScalingModel struct {
	MaxInstanceTier  types.String `tfsdk:"max_instance_tier"`
	MinInstanceTier  types.String `tfsdk:"min_instance_tier"`
	Enabled          types.Bool   `tfsdk:"enabled"`
	ScaleDownEnabled types.Bool   `tfsdk:"scale_down_enabled"`
}

type TFEffectiveSpecModel struct {
	CloudProvider types.String `tfsdk:"cloud_provider"`
	InstanceSize  types.String `tfsdk:"instance_size"`
	RegionName    types.String `tfsdk:"region_name"`
	ShardID       types.String `tfsdk:"shard_id"`
	NodeCount     types.Int64  `tfsdk:"node_count"`
}

var AutoScalingObjectType = types.ObjectType{AttrTypes: map[string]attr.Type{
	"compute": ComputeAutoScalingObjectType,
}}

var ComputeAutoScalingObjectType = types.ObjectType{AttrTypes: map[string]attr.Type{
	"enabled":            types.BoolType,
	"max_instance_tier":  types.StringType,
	"min_instance_tier":  types.StringType,
	"scale_down_enabled": types.BoolType,
}}

var EffectiveSpecObjectType = types.ObjectType{AttrTypes: map[string]attr.Type{
	"cloud_provider": types.StringType,
	"instance_size":  types.StringType,
	"node_count":     types.Int64Type,
	"region_name":    types.StringType,
	"shard_id":       types.StringType,
}}
