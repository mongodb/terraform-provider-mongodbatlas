package streaminboundvpcpeeringconnection

import (
	"context"
	"regexp"
	"time"

	"github.com/hashicorp/terraform-plugin-framework-timeouts/resource/timeouts"
	"github.com/hashicorp/terraform-plugin-framework-validators/stringvalidator"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/mongodb/terraform-provider-mongodbatlas/internal/common/constant"
)

const (
	DefaultCreateTimeout    = 1 * time.Hour
	DefaultDeleteTimeout    = 30 * time.Minute
	defaultCreateTimeoutDoc = "1h"
	defaultDeleteTimeoutDoc = "30m"
)

// awsVpcIDRegex matches AWS VPC IDs (`vpc-` plus either 8 or 17 hexadecimal characters,
// the only lengths AWS issues; lengths in between would never match a real VPC and would
// silently burn the discovery timeout).
var awsVpcIDRegex = regexp.MustCompile(`^vpc-(?:[0-9a-f]{8}|[0-9a-f]{17})$`)

// awsPeeringConnectionIDRegex matches AWS peering connection IDs (`pcx-` plus either 8 or
// 17 hexadecimal characters, the only lengths AWS issues).
var awsPeeringConnectionIDRegex = regexp.MustCompile(`^pcx-(?:[0-9a-f]{8}|[0-9a-f]{17})$`)

func ResourceSchema(ctx context.Context) schema.Schema {
	return schema.Schema{
		Attributes: map[string]schema.Attribute{
			"id": schema.StringAttribute{
				Computed: true,
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.UseStateForUnknown(),
				},
				MarkdownDescription: "Unique ID of the inbound VPC peering connection. This is the AWS peering connection ID (`pcx-...`) that identifies the connection in the Atlas API and corresponds to `aws_vpc_peering_connection.id`.",
			},
			"project_id": schema.StringAttribute{
				Required: true,
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.RequiresReplace(),
				},
				MarkdownDescription: "Unique 24-hexadecimal digit string that identifies your project, also known as `groupId` in the official documentation.",
			},
			"requester_account_id": schema.StringAttribute{
				Required: true,
				Validators: []validator.String{
					// A wrong account ID makes the list API return no connections, which create
					// would otherwise poll on until the discovery timeout.
					stringvalidator.RegexMatches(awsAccountIDRegex, "must be a 12-digit AWS account ID"),
				},
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.RequiresReplace(),
				},
				MarkdownDescription: "AWS account ID that sent the peering request toward the Atlas VPC. Atlas only returns incoming connections requested by this account, so it also filters the plural data source.",
			},
			"requester_vpc_id": schema.StringAttribute{
				Required: true,
				Validators: []validator.String{
					stringvalidator.RegexMatches(awsVpcIDRegex, "must be an AWS VPC ID in the format `vpc-...`"),
				},
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.RequiresReplace(),
				},
				MarkdownDescription: "AWS VPC that sent the peering request. The incoming request is matched by this VPC and the value is part of the accept challenge sent to Atlas. Only one pending request per VPC is expected.",
			},
			"aws_peering_connection_id": schema.StringAttribute{
				Optional: true,
				Computed: true,
				Validators: []validator.String{
					stringvalidator.RegexMatches(awsPeeringConnectionIDRegex, "must be an AWS peering connection ID in the format `pcx-...`"),
				},
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.UseStateForUnknown(),
					stringplanmodifier.RequiresReplace(),
				},
				MarkdownDescription: "AWS peering connection ID (`pcx-...`) of the request to track, for example the `id` attribute of the companion `aws_vpc_peering_connection` resource. When set, discovery matches only this exact request, so it is deterministic even when the requester VPC has other peering requests toward several Atlas stream processing regions; changing it forces replacement. Leave it unset for requests created outside Terraform (for example, Confluent) and use `accepter_vpc_id` to disambiguate those instead.",
			},
			"accepter_vpc_id": schema.StringAttribute{
				Optional: true,
				Computed: true,
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.UseStateForUnknown(),
					stringplanmodifier.RequiresReplace(),
				},
				MarkdownDescription: "Atlas AWS VPC that accepts the request. Set it to disambiguate when the requester VPC could peer with several Atlas stream processing regions, for example the regions of a multi-region workspace; the value is the `vpc_id` attribute of the `mongodbatlas_stream_account_details` data source for the region.",
			},
			"accepter_account_id": schema.StringAttribute{
				Computed:            true,
				MarkdownDescription: "Atlas AWS account ID that accepts the request.",
			},
			"accepter_cidr": schema.StringAttribute{
				Computed:            true,
				MarkdownDescription: "CIDR block of the Atlas AWS VPC that accepts the request.",
			},
			"requester_cidr": schema.StringAttribute{
				Computed:            true,
				MarkdownDescription: "CIDR block of the requesting AWS VPC.",
			},
			"cloud_status": schema.StringAttribute{
				Computed:            true,
				MarkdownDescription: "Status of the connection in AWS, for example `pending-acceptance` while waiting for acceptance or `active` once accepted. Terminal failure values are `failed`, `expired`, `rejected` and `deleted`.",
			},
			"local_status": schema.StringAttribute{
				Computed:            true,
				MarkdownDescription: "Atlas-side status of the connection, for example `REQUEST_ACCEPT` or `ACCEPT_REQUESTED` while acceptance is in progress and `ACTIVE` once the connection is usable.",
			},
			"status_message": schema.StringAttribute{
				Computed:            true,
				MarkdownDescription: "Message describing the current status, populated when the connection fails.",
			},
			"expiration_time": schema.StringAttribute{
				Computed:            true,
				MarkdownDescription: "Time when the peering request expires in AWS, in ISO 8601 format in UTC. The request must be accepted before this time, otherwise the `aws_vpc_peering_connection` must be recreated.",
			},
			"timeouts": timeouts.Attributes(ctx, timeouts.Opts{
				Create:            true,
				Delete:            true,
				CreateDescription: constant.TimeoutDescriptionCreateUpdate(defaultCreateTimeoutDoc),
				DeleteDescription: constant.TimeoutDescriptionDelete(defaultDeleteTimeoutDoc),
			}),
		},
	}
}

// TFModelDS is the model of a single inbound VPC peering connection as exposed by the plural data source.
type TFModelDS struct {
	ID                 types.String `tfsdk:"id"`
	ProjectID          types.String `tfsdk:"project_id"`
	RequesterAccountID types.String `tfsdk:"requester_account_id"`
	RequesterVpcID     types.String `tfsdk:"requester_vpc_id"`
	AccepterVpcID      types.String `tfsdk:"accepter_vpc_id"`
	AccepterAccountID  types.String `tfsdk:"accepter_account_id"`
	AccepterCidr       types.String `tfsdk:"accepter_cidr"`
	RequesterCidr      types.String `tfsdk:"requester_cidr"`
	CloudStatus        types.String `tfsdk:"cloud_status"`
	LocalStatus        types.String `tfsdk:"local_status"`
	StatusMessage      types.String `tfsdk:"status_message"`
	ExpirationTime     types.String `tfsdk:"expiration_time"`
}

// TFModel is the resource model; it adds the timeouts block and the optional
// aws_peering_connection_id on top of the data source model. The connection ID is not part
// of TFModelDS because the plural data source does not expose it: it is a matching input
// at create time and derived from the API (the connection's name) afterwards.
type TFModel struct {
	TFModelDS
	Timeouts               timeouts.Value `tfsdk:"timeouts"`
	AWSPeeringConnectionID types.String   `tfsdk:"aws_peering_connection_id"`
}

// TFModelDSP is the root model of the plural data source.
type TFModelDSP struct {
	ProjectID          types.String `tfsdk:"project_id"`
	RequesterAccountID types.String `tfsdk:"requester_account_id"`
	Results            []TFModelDS  `tfsdk:"results"`
}
