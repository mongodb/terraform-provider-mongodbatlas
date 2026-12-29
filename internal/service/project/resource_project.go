package project

import (
	"cmp"
	"context"
	"fmt"
	"log"
	"reflect"
	"slices"
	"time"

	"go.mongodb.org/atlas-sdk/v20261209001/admin"

	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-log/tflog"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/retry"

	"github.com/mongodb/terraform-provider-mongodbatlas/internal/common/conversion"
	"github.com/mongodb/terraform-provider-mongodbatlas/internal/common/deletenotfound"
	"github.com/mongodb/terraform-provider-mongodbatlas/internal/common/validate"
	"github.com/mongodb/terraform-provider-mongodbatlas/internal/config"
)

const (
	ErrorProjectRead               = "error getting project (%s): %s"
	errorProjectDelete             = "error deleting project (%s): %s"
	errorProjectUpdate             = "error updating project (%s): %s"
	errorProjectCreate             = "error creating project: %s"
	projectDependentsStateIdle     = "IDLE"
	projectDependentsStateDeleting = "DELETING"
	projectDependentsStateRetry    = "RETRY"
	projectResourceName            = "project"
)

var _ resource.ResourceWithConfigure = &projectRS{}
var _ resource.ResourceWithImportState = &projectRS{}

func Resource() resource.Resource {
	return &projectRS{
		ResourceName: projectResourceName,
	}
}

type projectRS struct {
	config.RSCommon
}

func (r *projectRS) Schema(ctx context.Context, req resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = ResourceSchema()
	conversion.UpdateSchemaDescription(&resp.Schema)
}

func (r *projectRS) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var projectPlan TFProjectRSModel
	var teams []TFTeamModel
	var limits []TFLimitModel

	connV2 := r.Client.AtlasV2

	diags := req.Plan.Get(ctx, &projectPlan)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}
	projectGroup := &admin.Group{
		OrgId:                     projectPlan.OrgID.ValueString(),
		Name:                      projectPlan.Name.ValueString(),
		WithDefaultAlertsSettings: projectPlan.WithDefaultAlertsSettings.ValueBoolPointer(),
		RegionUsageRestrictions:   conversion.StringNullIfEmpty(projectPlan.RegionUsageRestrictions.ValueString()).ValueStringPointer(),
		Tags:                      conversion.NewResourceTags(ctx, projectPlan.Tags),
	}

	projectAPIParams := &admin.CreateGroupApiParams{
		Group:          projectGroup,
		ProjectOwnerId: conversion.StringNullIfEmpty(projectPlan.ProjectOwnerID.ValueString()).ValueStringPointer(),
	}

	// create project
	project, _, err := connV2.ProjectsAPI.CreateGroupWithParams(ctx, projectAPIParams).Execute()
	if err != nil {
		resp.Diagnostics.AddError(fmt.Sprintf(errorProjectCreate, projectPlan.Name.ValueString()), err.Error())
		return
	}

	// add teams
	if len(projectPlan.Teams.Elements()) > 0 {
		_ = projectPlan.Teams.ElementsAs(ctx, &teams, false)

		_, _, err := connV2.TeamsAPI.AddGroupTeams(ctx, project.GetId(), NewTeamRoleList(ctx, teams)).Execute()
		if err != nil {
			errd := deleteProject(ctx, connV2.ClustersAPI, connV2.ProjectsAPI, project.GetId())
			if errd != nil {
				resp.Diagnostics.AddError("error during project deletion when adding teams", fmt.Sprintf(errorProjectDelete, project.GetId(), err.Error()))
				return
			}
			resp.Diagnostics.AddError("error adding teams into the project", err.Error())
			return
		}
	}

	// add limits
	if len(projectPlan.Limits.Elements()) > 0 {
		_ = projectPlan.Limits.ElementsAs(ctx, &limits, false)

		for _, limit := range limits {
			dataFederationLimit := &admin.DataFederationLimit{
				Name:  limit.Name.ValueString(),
				Value: limit.Value.ValueInt64(),
			}
			_, _, err := connV2.ProjectsAPI.SetGroupLimit(ctx, limit.Name.ValueString(), project.GetId(), dataFederationLimit).Execute()
			if err != nil {
				errd := deleteProject(ctx, connV2.ClustersAPI, connV2.ProjectsAPI, project.GetId())
				if errd != nil {
					resp.Diagnostics.AddError("error during project deletion when adding limits", fmt.Sprintf(errorProjectDelete, project.GetId(), err.Error()))
					return
				}
				resp.Diagnostics.AddError("error adding limits into the project", err.Error())
				return
			}
		}
	}

	// add settings
	projectSettings, _, err := connV2.ProjectsAPI.GetGroupSettings(ctx, *project.Id).Execute()
	if err != nil {
		errd := deleteProject(ctx, connV2.ClustersAPI, connV2.ProjectsAPI, project.GetId())
		if errd != nil {
			resp.Diagnostics.AddError("error during project deletion when getting project settings", fmt.Sprintf(errorProjectDelete, project.GetId(), err.Error()))
			return
		}
		resp.Diagnostics.AddError(fmt.Sprintf("error getting project's settings assigned (%s):", project.GetId()), err.Error())
		return
	}

	SetProjectBool(projectPlan.IsCollectDatabaseSpecificsStatisticsEnabled, &projectSettings.IsCollectDatabaseSpecificsStatisticsEnabled)
	SetProjectBool(projectPlan.IsDataExplorerEnabled, &projectSettings.IsDataExplorerEnabled)
	SetProjectBool(projectPlan.IsExtendedStorageSizesEnabled, &projectSettings.IsExtendedStorageSizesEnabled)
	SetProjectBool(projectPlan.IsPerformanceAdvisorEnabled, &projectSettings.IsPerformanceAdvisorEnabled)
	SetProjectBool(projectPlan.IsRealtimePerformancePanelEnabled, &projectSettings.IsRealtimePerformancePanelEnabled)
	SetProjectBool(projectPlan.IsSchemaAdvisorEnabled, &projectSettings.IsSchemaAdvisorEnabled)
	SetProjectBool(projectPlan.IsDataExplorerGenAIFeaturesEnabled, &projectSettings.IsDataExplorerGenAIFeaturesEnabled)
	SetProjectBool(projectPlan.IsDataExplorerGenAISampleDocumentPassingEnabled, &projectSettings.IsDataExplorerGenAISampleDocumentPassingEnabled)
	SetProjectBool(projectPlan.IsClusterAiAssistantEnabled, &projectSettings.IsClusterAiAssistantEnabled)
	SetProjectBool(projectPlan.IsAtlasHomePageAiAssistantEnabled, &projectSettings.IsAtlasHomePageAiAssistantEnabled)
	SetProjectBool(projectPlan.IsNativeRerankingEnabled, &projectSettings.IsNativeRerankingEnabled)
	SetProjectBool(projectPlan.OperationsContactAlertsEnabled, &projectSettings.OperationsContactAlertsEnabled)
	if !projectPlan.OperationsContacts.IsNull() {
		setOperationsContacts(ctx, projectPlan.OperationsContacts, projectSettings)
	}

	if _, _, err = connV2.ProjectsAPI.UpdateGroupSettings(ctx, project.GetId(), projectSettings).Execute(); err != nil {
		errd := deleteProject(ctx, connV2.ClustersAPI, connV2.ProjectsAPI, project.GetId())
		if errd != nil {
			resp.Diagnostics.AddError("error during project deletion when updating project settings", fmt.Sprintf(errorProjectDelete, project.GetId(), err.Error()))
			return
		}
		resp.Diagnostics.AddError(fmt.Sprintf("error updating project's settings assigned (%s):", project.GetId()), err.Error())
		return
	}

	projectID := project.GetId()
	projectRes, _, err := connV2.ProjectsAPI.GetGroup(ctx, projectID).Execute()
	if err != nil {
		resp.Diagnostics.AddError("error when getting project after create", fmt.Sprintf(ErrorProjectRead, projectID, err.Error()))
		return
	}
	err = SetSlowOperationThresholding(ctx, connV2.PerformanceAdvisorAPI, projectID, projectPlan.IsSlowOperationThresholdingEnabled)
	if err != nil {
		resp.Diagnostics.AddError(fmt.Sprintf("error when setting slow operation thresholding after create (%s): %s", projectID, err.Error()), "")
		return
	}

	projectPropsParams := &PropsParams{
		ProjectID:             projectID,
		IsDataSource:          false,
		ProjectsAPI:           connV2.ProjectsAPI,
		TeamsAPI:              connV2.TeamsAPI,
		PerformanceAdvisorAPI: connV2.PerformanceAdvisorAPI,
		MongoDBCloudUsersAPI:  connV2.MongoDBCloudUsersAPI,
	}

	// get project props
	projectProps, err := GetProjectPropsFromAPI(ctx, projectPropsParams)
	if err != nil {
		resp.Diagnostics.AddError("error when getting project properties after create", fmt.Sprintf(ErrorProjectRead, projectID, err.Error()))
		return
	}

	filteredLimits := FilterUserDefinedLimits(projectProps.Limits, limits)
	projectProps.Limits = filteredLimits

	projectPlanNew, diags := NewTFProjectResourceModel(ctx, projectRes, projectProps)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}
	updatePlanFromConfig(projectPlanNew, &projectPlan)

	// set state to fully populated data
	diags = resp.State.Set(ctx, projectPlanNew)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}
}

func (r *projectRS) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var projectState TFProjectRSModel
	var limits []TFLimitModel
	connV2 := r.Client.AtlasV2

	// get current state
	resp.Diagnostics.Append(req.State.Get(ctx, &projectState)...)
	if resp.Diagnostics.HasError() {
		return
	}

	projectID := projectState.ID.ValueString()
	if len(projectState.Limits.Elements()) > 0 {
		_ = projectState.Limits.ElementsAs(ctx, &limits, false)
	}

	// get project
	projectRes, atlasResp, err := connV2.ProjectsAPI.GetGroup(ctx, projectID).Execute()
	if err != nil {
		if validate.StatusNotFound(atlasResp) {
			resp.State.RemoveResource(ctx)
			return
		}
		resp.Diagnostics.AddError("error when getting project from Atlas", fmt.Sprintf(ErrorProjectRead, projectID, err.Error()))
		return
	}

	projectPropsParams := &PropsParams{
		ProjectID:             projectID,
		IsDataSource:          false,
		ProjectsAPI:           connV2.ProjectsAPI,
		TeamsAPI:              connV2.TeamsAPI,
		PerformanceAdvisorAPI: connV2.PerformanceAdvisorAPI,
		MongoDBCloudUsersAPI:  connV2.MongoDBCloudUsersAPI,
	}

	// get project props
	projectProps, err := GetProjectPropsFromAPI(ctx, projectPropsParams)
	if err != nil {
		resp.Diagnostics.AddError("error when getting project properties after create", fmt.Sprintf(ErrorProjectRead, projectID, err.Error()))
		return
	}

	filteredLimits := FilterUserDefinedLimits(projectProps.Limits, limits)
	projectProps.Limits = filteredLimits

	projectStateNew, diags := NewTFProjectResourceModel(ctx, projectRes, projectProps)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}
	updatePlanFromConfig(projectStateNew, &projectState)

	// save read data into Terraform state
	resp.Diagnostics.Append(resp.State.Set(ctx, &projectStateNew)...)
	if resp.Diagnostics.HasError() {
		return
	}
}

func (r *projectRS) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	var projectState TFProjectRSModel
	var projectPlan TFProjectRSModel
	connV2 := r.Client.AtlasV2

	// get current state
	resp.Diagnostics.Append(req.State.Get(ctx, &projectState)...)
	if resp.Diagnostics.HasError() {
		return
	}
	// get current plan
	resp.Diagnostics.Append(req.Plan.Get(ctx, &projectPlan)...)
	if resp.Diagnostics.HasError() {
		return
	}
	projectID := projectState.ID.ValueString()

	err := UpdateProject(ctx, connV2.ProjectsAPI, &projectState, &projectPlan)
	if err != nil {
		resp.Diagnostics.AddError("error in project update", fmt.Sprintf(errorProjectUpdate, projectID, err.Error()))
		return
	}

	err = UpdateProjectTeams(ctx, connV2.TeamsAPI, &projectState, &projectPlan)
	if err != nil {
		resp.Diagnostics.AddError("error in project teams update", fmt.Sprintf(errorProjectUpdate, projectID, err.Error()))
		return
	}

	err = UpdateProjectLimits(ctx, connV2.ProjectsAPI, &projectState, &projectPlan)
	if err != nil {
		resp.Diagnostics.AddError("error in project limits update", fmt.Sprintf(errorProjectUpdate, projectID, err.Error()))
		return
	}

	err = updateProjectSettings(ctx, connV2.ProjectsAPI, connV2.PerformanceAdvisorAPI, &projectState, &projectPlan)
	if err != nil {
		resp.Diagnostics.AddError("error in project settings update", fmt.Sprintf(errorProjectUpdate, projectID, err.Error()))
		return
	}

	projectRes, _, err := connV2.ProjectsAPI.GetGroup(ctx, projectID).Execute()
	if err != nil {
		resp.Diagnostics.AddError("error when getting project after create", fmt.Sprintf(ErrorProjectRead, projectID, err.Error()))
		return
	}

	projectPropsParams := &PropsParams{
		ProjectID:             projectID,
		IsDataSource:          false,
		ProjectsAPI:           connV2.ProjectsAPI,
		TeamsAPI:              connV2.TeamsAPI,
		PerformanceAdvisorAPI: connV2.PerformanceAdvisorAPI,
		MongoDBCloudUsersAPI:  connV2.MongoDBCloudUsersAPI,
	}

	// get project props
	projectProps, err := GetProjectPropsFromAPI(ctx, projectPropsParams)
	if err != nil {
		resp.Diagnostics.AddError("error when getting project properties after create", fmt.Sprintf(ErrorProjectRead, projectID, err.Error()))
		return
	}
	var planLimits []TFLimitModel
	_ = projectPlan.Limits.ElementsAs(ctx, &planLimits, false)

	filteredLimits := FilterUserDefinedLimits(projectProps.Limits, planLimits)
	projectProps.Limits = filteredLimits

	projectPlanNew, diags := NewTFProjectResourceModel(ctx, projectRes, projectProps)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}
	updatePlanFromConfig(projectPlanNew, &projectPlan)

	// save updated data into Terraform state
	resp.Diagnostics.Append(resp.State.Set(ctx, &projectPlanNew)...)
}

func (r *projectRS) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	var project *TFProjectRSModel

	// read Terraform prior state data into the model
	resp.Diagnostics.Append(req.State.Get(ctx, &project)...)
	if resp.Diagnostics.HasError() {
		return
	}

	projectID := project.ID.ValueString()
	err := deleteProject(ctx, r.Client.AtlasV2.ClustersAPI, r.Client.AtlasV2.ProjectsAPI, projectID)

	if err != nil {
		resp.Diagnostics.AddError("error when destroying resource", fmt.Sprintf(errorProjectDelete, projectID, err.Error()))
		return
	}
}

func (r *projectRS) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	resource.ImportStatePassthroughID(ctx, path.Root("id"), req, resp)
}

func updatePlanFromConfig(projectPlanNewPtr, projectPlan *TFProjectRSModel) {
	// we need to reset defaults from what was previously in the state:
	// https://discuss.hashicorp.com/t/boolean-optional-default-value-migration-to-framework/55932
	projectPlanNewPtr.ProjectOwnerID = projectPlan.ProjectOwnerID
	if projectPlan.Tags.IsNull() && len(projectPlanNewPtr.Tags.Elements()) == 0 {
		projectPlanNewPtr.Tags = types.MapNull(types.StringType)
	}
}

func FilterUserDefinedLimits(allAtlasLimits []admin.DataFederationLimit, tflimits []TFLimitModel) []admin.DataFederationLimit {
	filteredLimits := []admin.DataFederationLimit{}
	allLimitsMap := make(map[string]admin.DataFederationLimit)

	for _, limit := range allAtlasLimits {
		allLimitsMap[limit.Name] = limit
	}

	for _, definedTfLimit := range tflimits {
		if limit, ok := allLimitsMap[definedTfLimit.Name.ValueString()]; ok {
			filteredLimits = append(filteredLimits, limit)
		}
	}

	return filteredLimits
}

type AdditionalProperties struct {
	Teams                              *admin.PaginatedTeamRole
	Settings                           *admin.GroupSettings
	IPAddresses                        *admin.GroupIPAddresses
	Limits                             []admin.DataFederationLimit
	Users                              []admin.GroupUserResponse
	IsSlowOperationThresholdingEnabled bool
}

type PropsParams struct {
	ProjectsAPI           admin.ProjectsAPI
	TeamsAPI              admin.TeamsAPI
	PerformanceAdvisorAPI admin.PerformanceAdvisorAPI
	MongoDBCloudUsersAPI  admin.MongoDBCloudUsersAPI
	ProjectID             string
	IsDataSource          bool
}

// GetProjectPropsFromAPI fetches properties obtained from complementary endpoints associated with a project.
func GetProjectPropsFromAPI(ctx context.Context, params *PropsParams) (*AdditionalProperties, error) {
	teams, _, err := params.TeamsAPI.ListGroupTeams(ctx, params.ProjectID).Execute()
	if err != nil {
		return nil, fmt.Errorf("error getting project's teams assigned (%s): %w", params.ProjectID, err)
	}

	limits, _, err := params.ProjectsAPI.ListGroupLimits(ctx, params.ProjectID).Execute()
	if err != nil {
		return nil, fmt.Errorf("error getting project's limits (%s): %w", params.ProjectID, err)
	}

	projectSettings, _, err := params.ProjectsAPI.GetGroupSettings(ctx, params.ProjectID).Execute()
	if err != nil {
		return nil, fmt.Errorf("error getting project's settings assigned (%s): %w", params.ProjectID, err)
	}

	ipAddresses, _, err := params.ProjectsAPI.GetGroupIpAddresses(ctx, params.ProjectID).Execute()
	if err != nil {
		return nil, fmt.Errorf("error getting project's IP addresses (%s): %w", params.ProjectID, err)
	}
	isSlowOperationThresholdingEnabled, err := ReadIsSlowMsThresholdingEnabled(ctx, params.PerformanceAdvisorAPI, params.ProjectID)
	if err != nil {
		return nil, fmt.Errorf("error getting project's slow operation thresholding enabled (%s): %w", params.ProjectID, err)
	}

	var users []admin.GroupUserResponse
	if params.IsDataSource {
		users, err = ListAllProjectUsers(ctx, params.ProjectID, params.MongoDBCloudUsersAPI)
		if err != nil {
			return nil, fmt.Errorf("error getting project's users (%s): %w", params.ProjectID, err)
		}
	}
	return &AdditionalProperties{
		Teams:                              teams,
		Limits:                             limits,
		Settings:                           projectSettings,
		IPAddresses:                        ipAddresses,
		IsSlowOperationThresholdingEnabled: isSlowOperationThresholdingEnabled,
		Users:                              users,
	}, nil
}

func SetSlowOperationThresholding(ctx context.Context, performanceAdvisorAPI admin.PerformanceAdvisorAPI, projectID string, enabledPlan types.Bool) error {
	if enabledPlan.IsNull() || enabledPlan.IsUnknown() {
		return nil
	}
	enabled := enabledPlan.ValueBool()
	var err error
	if enabled {
		_, err = performanceAdvisorAPI.EnableManagedSlowMs(ctx, projectID).Execute()
	} else {
		_, err = performanceAdvisorAPI.DisableManagedSlowMs(ctx, projectID).Execute()
	}
	return err
}

func ReadIsSlowMsThresholdingEnabled(ctx context.Context, api admin.PerformanceAdvisorAPI, projectID string) (bool, error) {
	isEnabled, _, err := api.GetManagedSlowMs(ctx, projectID).Execute()
	if err != nil {
		return false, err
	}
	return isEnabled, nil
}

func updateProjectSettings(ctx context.Context, projectsAPI admin.ProjectsAPI, performanceAdvisorAPI admin.PerformanceAdvisorAPI, state, plan *TFProjectRSModel) error {
	projectID := state.ID.ValueString()
	settings, _, err := projectsAPI.GetGroupSettings(ctx, projectID).Execute()
	if err != nil {
		return fmt.Errorf("error getting project's settings assigned: %v", err.Error())
	}

	hasChanged := UpdateProjectBool(plan.IsCollectDatabaseSpecificsStatisticsEnabled, state.IsCollectDatabaseSpecificsStatisticsEnabled, &settings.IsCollectDatabaseSpecificsStatisticsEnabled)
	hasChanged = UpdateProjectBool(plan.IsDataExplorerEnabled, state.IsDataExplorerEnabled, &settings.IsDataExplorerEnabled) || hasChanged
	hasChanged = UpdateProjectBool(plan.IsExtendedStorageSizesEnabled, state.IsExtendedStorageSizesEnabled, &settings.IsExtendedStorageSizesEnabled) || hasChanged
	hasChanged = UpdateProjectBool(plan.IsPerformanceAdvisorEnabled, state.IsPerformanceAdvisorEnabled, &settings.IsPerformanceAdvisorEnabled) || hasChanged
	hasChanged = UpdateProjectBool(plan.IsRealtimePerformancePanelEnabled, state.IsRealtimePerformancePanelEnabled, &settings.IsRealtimePerformancePanelEnabled) || hasChanged
	hasChanged = UpdateProjectBool(plan.IsSchemaAdvisorEnabled, state.IsSchemaAdvisorEnabled, &settings.IsSchemaAdvisorEnabled) || hasChanged
	hasChanged = UpdateProjectBool(plan.IsDataExplorerGenAIFeaturesEnabled, state.IsDataExplorerGenAIFeaturesEnabled, &settings.IsDataExplorerGenAIFeaturesEnabled) || hasChanged
	hasChanged = UpdateProjectBool(plan.IsDataExplorerGenAISampleDocumentPassingEnabled, state.IsDataExplorerGenAISampleDocumentPassingEnabled, &settings.IsDataExplorerGenAISampleDocumentPassingEnabled) || hasChanged
	hasChanged = UpdateProjectBool(plan.IsClusterAiAssistantEnabled, state.IsClusterAiAssistantEnabled, &settings.IsClusterAiAssistantEnabled) || hasChanged
	hasChanged = UpdateProjectBool(plan.IsAtlasHomePageAiAssistantEnabled, state.IsAtlasHomePageAiAssistantEnabled, &settings.IsAtlasHomePageAiAssistantEnabled) || hasChanged
	hasChanged = UpdateProjectBool(plan.IsNativeRerankingEnabled, state.IsNativeRerankingEnabled, &settings.IsNativeRerankingEnabled) || hasChanged
	hasChanged = UpdateProjectBool(plan.OperationsContactAlertsEnabled, state.OperationsContactAlertsEnabled, &settings.OperationsContactAlertsEnabled) || hasChanged
	if !plan.OperationsContacts.Equal(state.OperationsContacts) {
		setOperationsContacts(ctx, plan.OperationsContacts, settings)
		hasChanged = true
	}

	if hasChanged {
		_, _, err = projectsAPI.UpdateGroupSettings(ctx, projectID, settings).Execute()
		if err != nil {
			return fmt.Errorf("error updating project's settings assigned: %v", err.Error())
		}
	}
	err = SetSlowOperationThresholding(ctx, performanceAdvisorAPI, projectID, plan.IsSlowOperationThresholdingEnabled)
	if err != nil {
		return fmt.Errorf("error updating project's slow operation thresholding: %v", err.Error())
	}
	return nil
}

func UpdateProjectLimits(ctx context.Context, projectsAPI admin.ProjectsAPI, projectState, projectPlan *TFProjectRSModel) error {
	var planLimits []TFLimitModel
	var stateLimits []TFLimitModel
	_ = projectPlan.Limits.ElementsAs(ctx, &planLimits, false)
	_ = projectState.Limits.ElementsAs(ctx, &stateLimits, false)

	if !hasLimitsChanged(planLimits, stateLimits) {
		return nil
	}

	projectID := projectState.ID.ValueString()
	newLimits, changedLimits, removedLimits := getChangesInLimitsSet(planLimits, stateLimits)

	// removing limits from the project
	for _, limit := range removedLimits {
		limitName := limit.Name.ValueString()
		if _, err := projectsAPI.DeleteGroupLimit(ctx, limitName, projectID).Execute(); err != nil {
			return fmt.Errorf("error removing limit %s from the project(%s) during update: %s", limitName, projectID, err)
		}
	}

	// updating values for changed limits
	if len(changedLimits) > 0 {
		if err := setProjectLimits(ctx, projectsAPI, projectID, changedLimits); err != nil {
			return fmt.Errorf("error adding modified limits into the project during update: %v", err.Error())
		}
	}

	// adding new limits into the project
	if len(newLimits) > 0 {
		if err := setProjectLimits(ctx, projectsAPI, projectID, newLimits); err != nil {
			return fmt.Errorf("error adding limits into the project during update: %v", err.Error())
		}
	}

	return nil
}

func setProjectLimits(ctx context.Context, projectsAPI admin.ProjectsAPI, projectID string, tfLimits []TFLimitModel) error {
	for _, limit := range tfLimits {
		dataFederationLimit := &admin.DataFederationLimit{
			Name:  limit.Name.ValueString(),
			Value: limit.Value.ValueInt64(),
		}
		_, _, err := projectsAPI.SetGroupLimit(ctx, limit.Name.ValueString(), projectID, dataFederationLimit).Execute()
		if err != nil {
			return fmt.Errorf("error adding limits into the project: %v", err.Error())
		}
	}
	return nil
}

func UpdateProjectTeams(ctx context.Context, teamsAPI admin.TeamsAPI, projectState, projectPlan *TFProjectRSModel) error {
	var planTeams []TFTeamModel
	var stateTeams []TFTeamModel
	_ = projectPlan.Teams.ElementsAs(ctx, &planTeams, false)
	_ = projectState.Teams.ElementsAs(ctx, &stateTeams, false)

	if !hasTeamsChanged(planTeams, stateTeams) {
		return nil
	}

	projectID := projectState.ID.ValueString()
	newTeams, changedTeams, removedTeams := getChangesInTeamsSet(planTeams, stateTeams)

	// removing teams from the project
	for _, team := range removedTeams {
		teamID := team.TeamID.ValueString()
		_, err := teamsAPI.RemoveGroupTeam(ctx, projectID, teamID).Execute()
		if err != nil {
			if !admin.IsErrorCode(err, "USER_UNAUTHORIZED") {
				return fmt.Errorf("error removing team(%s) from the project(%s): %s", teamID, projectID, err)
			}
			log.Printf("[WARN] error removing team(%s) from the project(%s): %s", teamID, projectID, err)
		}
	}

	// updating the role names for a team
	for _, team := range changedTeams {
		teamID := team.TeamID.ValueString()
		roleNames := conversion.TypesSetToString(ctx, team.RoleNames)
		_, _, err := teamsAPI.UpdateGroupTeam(ctx, projectID, teamID,
			&admin.TeamRole{
				TeamId:    teamID,
				RoleNames: roleNames,
			},
		).Execute()
		if err != nil {
			return fmt.Errorf("error updating role names for the team(%s): %s", teamID, err.Error())
		}
	}

	// adding new teams into the project
	if _, _, err := teamsAPI.AddGroupTeams(ctx, projectID, NewTeamRoleList(ctx, newTeams)).Execute(); err != nil {
		return fmt.Errorf("error adding teams to the project: %v", err.Error())
	}

	return nil
}

func hasTeamsChanged(planTeams, stateTeams []TFTeamModel) bool {
	slices.SortFunc(planTeams, func(a, b TFTeamModel) int {
		return cmp.Compare(a.TeamID.ValueString(), b.TeamID.ValueString())
	})
	slices.SortFunc(stateTeams, func(a, b TFTeamModel) int {
		return cmp.Compare(a.TeamID.ValueString(), b.TeamID.ValueString())
	})
	return !reflect.DeepEqual(planTeams, stateTeams)
}

func hasLimitsChanged(planLimits, stateLimits []TFLimitModel) bool {
	slices.SortFunc(planLimits, func(a, b TFLimitModel) int {
		return cmp.Compare(a.Name.ValueString(), b.Name.ValueString())
	})
	slices.SortFunc(stateLimits, func(a, b TFLimitModel) int {
		return cmp.Compare(a.Name.ValueString(), b.Name.ValueString())
	})
	return !reflect.DeepEqual(planLimits, stateLimits)
}

func UpdateProject(ctx context.Context, projectsAPI admin.ProjectsAPI, projectState, projectPlan *TFProjectRSModel) error {
	tagsBefore := conversion.NewResourceTags(ctx, projectState.Tags)
	tagsAfter := conversion.NewResourceTags(ctx, projectPlan.Tags)
	if projectPlan.Name.Equal(projectState.Name) && reflect.DeepEqual(tagsBefore, tagsAfter) {
		return nil
	}

	projectID := projectState.ID.ValueString()

	if _, _, err := projectsAPI.UpdateGroup(ctx, projectID, NewGroupUpdate(projectPlan, tagsAfter)).Execute(); err != nil {
		return fmt.Errorf("error updating the project(%s): %s", projectID, err)
	}

	return nil
}

func deleteProject(ctx context.Context, clustersAPI admin.ClustersAPI, projectsAPI admin.ProjectsAPI, projectID string) error {
	stateConf := &retry.StateChangeConf{
		Pending:    []string{projectDependentsStateDeleting, projectDependentsStateRetry},
		Target:     []string{projectDependentsStateIdle},
		Refresh:    ResourceProjectDependentsDeletingRefreshFunc(ctx, projectID, clustersAPI),
		Timeout:    30 * time.Minute,
		MinTimeout: 30 * time.Second,
		Delay:      0,
	}

	_, err := stateConf.WaitForStateContext(ctx)

	if err != nil {
		tflog.Info(ctx, fmt.Sprintf("[ERROR] could not determine MongoDB project %s dependents status: %s", projectID, err.Error()))
	}

	httpResp, err := projectsAPI.DeleteGroup(ctx, projectID).Execute()

	if err != nil && !deletenotfound.IsNotFound(ctx, httpResp, err) {
		return err
	}

	return nil
}

/*
resourceProjectDependentsDeletingRefreshFunc assumes the project CRUD outcome will be the same for any non-zero number of dependents

If all dependents are deleting, wait to try and delete
Else consider the aggregate dependents idle.

If we get a defined error response, return that right away
Else retry
*/
func ResourceProjectDependentsDeletingRefreshFunc(ctx context.Context, projectID string, clustersAPI admin.ClustersAPI) retry.StateRefreshFunc {
	return func() (any, string, error) {
		clusters, _, listClustersErr := clustersAPI.ListClusters(ctx, projectID).Execute()
		dependents := AtlasProjectDependants{AdvancedClusters: clusters}

		if listClustersErr != nil {
			return nil, "", listClustersErr
		}

		if *dependents.AdvancedClusters.TotalCount == 0 {
			return dependents, projectDependentsStateIdle, nil
		}

		results := dependents.AdvancedClusters.GetResults()
		for i := range results {
			if *results[i].StateName != projectDependentsStateDeleting {
				return dependents, projectDependentsStateIdle, nil
			}
		}

		log.Printf("[DEBUG] status for MongoDB project %s dependents: %s", projectID, projectDependentsStateDeleting)

		return dependents, projectDependentsStateDeleting, nil
	}
}

func getChangesInTeamsSet(planTeams, stateTeams []TFTeamModel) (newElements, changedElements, removedElements []TFTeamModel) {
	var removedTeams, newTeams, changedTeams []TFTeamModel

	planTeamsMap := NewTfTeamModelMap(planTeams)
	stateTeamsMap := NewTfTeamModelMap(stateTeams)

	for teamID, stateTeam := range stateTeamsMap {
		if plannedTeam, exists := planTeamsMap[teamID]; exists {
			if !reflect.DeepEqual(plannedTeam, stateTeam) {
				changedTeams = append(changedTeams, plannedTeam)
			}
		} else {
			removedTeams = append(removedTeams, stateTeam)
		}
	}

	for teamID, team := range planTeamsMap {
		if _, exists := stateTeamsMap[teamID]; !exists {
			newTeams = append(newTeams, team)
		}
	}
	return newTeams, changedTeams, removedTeams
}

func getChangesInLimitsSet(planLimits, stateLimits []TFLimitModel) (newElements, changedElements, removedElements []TFLimitModel) {
	var removedLimits, newLimits, changedLimits []TFLimitModel

	planLimitsMap := NewTfLimitModelMap(planLimits)
	stateTeamsMap := NewTfLimitModelMap(stateLimits)

	for name, stateLimit := range stateTeamsMap {
		if plannedTeam, exists := planLimitsMap[name]; exists {
			if !reflect.DeepEqual(plannedTeam, stateLimit) {
				changedLimits = append(changedLimits, plannedTeam)
			}
		} else {
			removedLimits = append(removedLimits, stateLimit)
		}
	}

	for name, limit := range planLimitsMap {
		if _, exists := stateTeamsMap[name]; !exists {
			newLimits = append(newLimits, limit)
		}
	}
	return newLimits, changedLimits, removedLimits
}
