package streaminboundvpcpeeringconnection

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"strings"
	"time"

	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/mongodb/terraform-provider-mongodbatlas/internal/common/conversion"
	"github.com/mongodb/terraform-provider-mongodbatlas/internal/common/validate"
	"github.com/mongodb/terraform-provider-mongodbatlas/internal/config"
	"go.mongodb.org/atlas-sdk/v20250312029/admin"
)

const resourceName = "stream_inbound_vpc_peering_connection"

var _ resource.ResourceWithConfigure = &rs{}
var _ resource.ResourceWithImportState = &rs{}

func Resource() resource.Resource {
	return &rs{
		ResourceName: resourceName,
	}
}

type rs struct {
	config.RSCommon
}

func (r *rs) Schema(ctx context.Context, req resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = ResourceSchema(ctx)
	conversion.UpdateSchemaDescription(&resp.Schema)
}

// Create waits for the AWS peering request to be discovered by the periodic Atlas scan,
// accepts it and waits for the connection to become active. There is no create endpoint:
// creation is external (the customer-side `aws_vpc_peering_connection` request) and the
// resource only discovers, accepts and tracks the incoming request.
func (r *rs) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var plan TFModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}

	api := r.Client.AtlasV2.StreamsAPI
	projectID := plan.ProjectID.ValueString()
	requesterAccountID := plan.RequesterAccountID.ValueString()
	requesterVpcID := plan.RequesterVpcID.ValueString()
	// An unknown value means the user did not set the attribute, so discovery is not filtered
	// by accepter VPC.
	accepterVpcID := plan.AccepterVpcID.ValueString()
	awsPeeringConnectionID := plan.AWSPeeringConnectionID.ValueString()

	createTimeout, diags := plan.Timeouts.Create(ctx, DefaultCreateTimeout)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}

	// Discovery and activation share the create timeout budget: the activation wait gets
	// the time discovery did not consume.
	start := time.Now()
	conn, err := WaitConnectionDiscovered(ctx, api, projectID, requesterAccountID, requesterVpcID, accepterVpcID, awsPeeringConnectionID, createTimeout, discoveryPollInterval)
	if err != nil {
		resp.Diagnostics.AddError("error waiting for the inbound VPC peering connection request to be discovered", err.Error())
		return
	}

	connectionID := conversion.SafeValue(conn.Name)

	// Atlas only processes the accept action when the connection's local status is NONE: when
	// a previous acceptance attempt failed (e.g. the acceptance plan exhausted its retries),
	// the request stays pending-acceptance but accept silently no-ops, so retrying can never
	// succeed. The only recovery is a new AWS peering request, which Atlas discovers as a new
	// connection with local status NONE.
	if localStatusFailed(conn) {
		resp.Diagnostics.AddError("cannot accept the inbound VPC peering connection",
			fmt.Sprintf("the connection %s has local status %s with status message %q: Atlas will not process the acceptance. Recreate the aws_vpc_peering_connection to send a new request and apply again.",
				connectionID, conversion.SafeValue(conn.LocalStatus), conversion.SafeValue(conn.StatusMessage)))
		return
	}

	_, err = api.AcceptVpcPeeringConnection(ctx, projectID, connectionID, &admin.VPCPeeringActionChallenge{
		RequesterVpcId:     &requesterVpcID,
		RequesterAccountId: &requesterAccountID,
	}).Execute()
	if err != nil {
		resp.Diagnostics.AddError("error accepting the inbound VPC peering connection", err.Error())
		return
	}

	// A 202 response does not guarantee Atlas accepted the connection: the accept action
	// silently no-ops when the challenge values do not match the discovered request.
	// Confirmation comes only from polling until the cloud status is active.
	remainingTimeout := createTimeout - time.Since(start)
	if remainingTimeout <= 0 {
		resp.Diagnostics.AddError("error waiting for the inbound VPC peering connection to become active",
			fmt.Sprintf("the create timeout of %s was already consumed while waiting for the connection request to be discovered", createTimeout))
		return
	}
	conn, err = WaitConnectionActive(ctx, api, projectID, requesterAccountID, connectionID, remainingTimeout, activePollInterval)
	if err != nil {
		resp.Diagnostics.AddError("error waiting for the inbound VPC peering connection to become active", err.Error())
		return
	}

	resp.Diagnostics.Append(resp.State.Set(ctx, NewTFModel(projectID, conn, &plan.Timeouts, awsPeeringConnectionID))...)
}

func (r *rs) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var state TFModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	api := r.Client.AtlasV2.StreamsAPI
	projectID := state.ProjectID.ValueString()
	requesterAccountID := state.RequesterAccountID.ValueString()
	connectionID := state.ID.ValueString()

	conn, err := FindConnection(ctx, api, projectID, requesterAccountID, connectionID)
	if err != nil {
		resp.Diagnostics.AddError("error fetching the inbound VPC peering connection", err.Error())
		return
	}
	if conn == nil {
		resp.State.RemoveResource(ctx)
		return
	}
	resp.Diagnostics.Append(resp.State.Set(ctx, NewTFModel(projectID, conn, &state.Timeouts, state.AWSPeeringConnectionID.ValueString()))...)
}

// Update is a no-op: every configurable attribute is create-only and marked
// RequiresReplace, so Terraform never plans an update for this resource.
func (r *rs) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	var state TFModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}
	var plan TFModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}
	// Only copy Terraform-managed fields (Timeouts) from plan into prior state.
	// Writing the full plan would hide API-owned attribute drift from future plans.
	state.Timeouts = plan.Timeouts
	resp.Diagnostics.Append(resp.State.Set(ctx, &state)...)
}

func (r *rs) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	var state TFModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	api := r.Client.AtlasV2.StreamsAPI
	projectID := state.ProjectID.ValueString()
	requesterAccountID := state.RequesterAccountID.ValueString()
	connectionID := state.ID.ValueString()

	deleteTimeout, diags := state.Timeouts.Delete(ctx, DefaultDeleteTimeout)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}

	deleteResp, err := api.DeleteVpcPeeringConnection(ctx, projectID, connectionID).Execute()
	if err != nil && !validate.StatusNotFound(deleteResp) {
		resp.Diagnostics.AddError("error deleting the inbound VPC peering connection", err.Error())
		return
	}

	// Atlas removes the record asynchronously once its scan observes the peering gone in AWS,
	// so the delete is only complete once the connection disappears from the list.
	if err := WaitConnectionDeleted(ctx, api, projectID, requesterAccountID, connectionID, deleteTimeout, deletePollInterval); err != nil {
		resp.Diagnostics.AddError("error deleting the inbound VPC peering connection", err.Error())
		return
	}
}

func (r *rs) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	projectID, requesterAccountID, connectionID, legacy, err := SplitInboundVpcPeeringConnectionImportID(req.ID)
	if err != nil {
		resp.Diagnostics.AddError("error splitting inbound VPC peering connection import ID", err.Error())
		return
	}
	if legacy {
		resp.Diagnostics.AddWarning(conversion.LegacyImportFormatWarningSummary,
			conversion.LegacyImportFormatWarningDetail("{project_id}-{requester_account_id}-{connection_id}", "{project_id}/{requester_account_id}/{connection_id}"))
	}
	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("project_id"), projectID)...)
	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("requester_account_id"), requesterAccountID)...)
	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("id"), connectionID)...)
}

// SplitInboundVpcPeeringConnectionImportID parses the import ID. The requester account ID
// is part of the ID because the list endpoint only returns connections filtered by that
// account, so reads cannot locate the connection without it. Both formats validate the
// project ID (24 hexadecimal digits) and the requester account ID (12 digits); in the
// legacy dash format the 12 digits also disambiguate the account ID from the hyphenated
// `pcx-...` connection ID.
func SplitInboundVpcPeeringConnectionImportID(id string) (projectID, requesterAccountID, connectionID string, legacy bool, err error) {
	if ok, parts := conversion.ImportSplit(id, 3); ok {
		if conversion.ValidateProjectID(parts[0]) != nil || !awsAccountIDRegex.MatchString(parts[1]) {
			err = errInvalidImportID
			return
		}
		return parts[0], parts[1], parts[2], false, nil
	}

	legacy = true
	parts := strings.SplitN(id, "-", 3)
	if len(parts) != 3 || conversion.ValidateProjectID(parts[0]) != nil || !awsAccountIDRegex.MatchString(parts[1]) {
		legacy = false
		err = errInvalidImportID
		return
	}
	return parts[0], parts[1], parts[2], legacy, nil
}

var awsAccountIDRegex = regexp.MustCompile(`^\d{12}$`)

var errInvalidImportID = errors.New("use the format {project_id}/{requester_account_id}/{connection_id} or the legacy format {project_id}-{requester_account_id}-{connection_id}, where project_id is a 24-hexadecimal digit string and requester_account_id is a 12-digit AWS account ID")
