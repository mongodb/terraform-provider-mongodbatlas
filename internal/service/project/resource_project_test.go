package project_test

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"os"
	"reflect"
	"regexp"
	"strings"
	"testing"

	"go.mongodb.org/atlas-sdk/v20261209001/admin"
	"go.mongodb.org/atlas-sdk/v20261209001/mockadmin"

	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/knownvalue"
	"github.com/hashicorp/terraform-plugin-testing/statecheck"
	"github.com/hashicorp/terraform-plugin-testing/terraform"
	"github.com/stretchr/testify/mock"

	"github.com/mongodb/terraform-provider-mongodbatlas/internal/common/conversion"
	"github.com/mongodb/terraform-provider-mongodbatlas/internal/service/project"
	"github.com/mongodb/terraform-provider-mongodbatlas/internal/testutil/acc"
)

var (
	name             = types.StringValue("sameName")
	diffName         = types.StringValue("diffName")
	projectStateName = project.TFProjectRSModel{
		Name: name,
	}
	projectStateNameDiff = project.TFProjectRSModel{
		Name: diffName,
	}
	dummyProjectID = "6575af27f93c7a6a4b50b239"
)

func TestGetProjectPropsFromAPI(t *testing.T) {
	successfulTeamRoleResponse := TeamRoleResponse{
		TeamRole: &admin.PaginatedTeamRole{},
		Err:      nil,
	}
	successfulLimitsResponse := LimitsResponse{
		Limits: []admin.DataFederationLimit{},
		Err:    nil,
	}
	successfulGroupSettingsResponse := GroupSettingsResponse{
		GroupSettings: &admin.GroupSettings{},
		Err:           nil,
	}
	testCases := []struct {
		teamRoleReponse     TeamRoleResponse
		groupResponse       GroupSettingsResponse
		ipAddressesResponse IPAddressesResponse
		name                string
		limitResponse       LimitsResponse
		expectedError       bool
	}{
		{
			name:            "Successful",
			teamRoleReponse: successfulTeamRoleResponse,
			limitResponse:   successfulLimitsResponse,
			groupResponse:   successfulGroupSettingsResponse,
			expectedError:   false,
		},
		{
			name: "Fail to get project's teams assigned ",
			teamRoleReponse: TeamRoleResponse{
				TeamRole:     nil,
				HTTPResponse: &http.Response{StatusCode: http.StatusServiceUnavailable},
				Err:          errors.New("Service Unavailable"),
			},
			expectedError: true,
		},
		{
			name:            "Fail to get project's limits",
			teamRoleReponse: successfulTeamRoleResponse,
			limitResponse: LimitsResponse{
				Limits:       nil,
				HTTPResponse: &http.Response{StatusCode: http.StatusServiceUnavailable},
				Err:          errors.New("Service Unavailable"),
			},
			expectedError: true,
		},
		{
			name:            "Fail to get project's settings",
			teamRoleReponse: successfulTeamRoleResponse,
			limitResponse:   successfulLimitsResponse,
			groupResponse: GroupSettingsResponse{
				GroupSettings: nil,
				HTTPResponse:  &http.Response{StatusCode: http.StatusServiceUnavailable},
				Err:           errors.New("Service Unavailable"),
			},
			expectedError: true,
		},
		{
			name:            "Fail to get project's ip addresses",
			teamRoleReponse: successfulTeamRoleResponse,
			limitResponse:   successfulLimitsResponse,
			groupResponse:   successfulGroupSettingsResponse,
			ipAddressesResponse: IPAddressesResponse{
				IPAddresses:  nil,
				HTTPResponse: &http.Response{StatusCode: http.StatusServiceUnavailable},
				Err:          errors.New("Service Unavailable"),
			},
			expectedError: true,
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			teamsMock := mockadmin.NewTeamsAPI(t)
			projectsMock := mockadmin.NewProjectsAPI(t)
			perfMock := mockadmin.NewPerformanceAdvisorAPI(t)
			cloudUsersMock := mockadmin.NewMongoDBCloudUsersAPI(t)

			teamsMock.EXPECT().ListGroupTeams(mock.Anything, mock.Anything).Return(admin.ListGroupTeamsApiRequest{ApiService: teamsMock})
			teamsMock.EXPECT().ListGroupTeamsExecute(mock.Anything).Return(tc.teamRoleReponse.TeamRole, tc.teamRoleReponse.HTTPResponse, tc.teamRoleReponse.Err)

			projectsMock.EXPECT().ListGroupLimits(mock.Anything, mock.Anything).Return(admin.ListGroupLimitsApiRequest{ApiService: projectsMock}).Maybe()
			projectsMock.EXPECT().ListGroupLimitsExecute(mock.Anything).Return(tc.limitResponse.Limits, tc.limitResponse.HTTPResponse, tc.limitResponse.Err).Maybe()

			projectsMock.EXPECT().GetGroupSettings(mock.Anything, mock.Anything).Return(admin.GetGroupSettingsApiRequest{ApiService: projectsMock}).Maybe()
			projectsMock.EXPECT().GetGroupSettingsExecute(mock.Anything).Return(tc.groupResponse.GroupSettings, tc.groupResponse.HTTPResponse, tc.groupResponse.Err).Maybe()

			projectsMock.EXPECT().GetGroupIpAddresses(mock.Anything, mock.Anything).Return(admin.GetGroupIpAddressesApiRequest{ApiService: projectsMock}).Maybe()
			projectsMock.EXPECT().GetGroupIpAddressesExecute(mock.Anything).Return(tc.ipAddressesResponse.IPAddresses, tc.ipAddressesResponse.HTTPResponse, tc.ipAddressesResponse.Err).Maybe()

			perfMock.EXPECT().GetManagedSlowMs(mock.Anything, mock.Anything).Return(admin.GetManagedSlowMsApiRequest{ApiService: perfMock}).Maybe()
			perfMock.EXPECT().GetManagedSlowMsExecute(mock.Anything).Return(true, nil, nil).Maybe()

			projectPropsParams := &project.PropsParams{
				ProjectID:             dummyProjectID,
				IsDataSource:          false,
				ProjectsAPI:           projectsMock,
				TeamsAPI:              teamsMock,
				PerformanceAdvisorAPI: perfMock,
				MongoDBCloudUsersAPI:  cloudUsersMock,
			}

			_, err := project.GetProjectPropsFromAPI(t.Context(), projectPropsParams)

			if (err != nil) != tc.expectedError {
				t.Errorf("Case %s: Received unexpected error: %v", tc.name, err)
			}
		})
	}
}

func TestPopulateProjectsDataSourceModelPropsError(t *testing.T) {
	groupNotFoundErr := admin.GenericOpenAPIError{}
	groupNotFoundErr.SetError("404 Not Found")
	groupNotFoundErr.SetModel(admin.ApiError{ErrorCode: "GROUP_NOT_FOUND", Error: http.StatusNotFound})
	resourceNotFoundErr := admin.GenericOpenAPIError{}
	resourceNotFoundErr.SetError("404 Not Found")
	resourceNotFoundErr.SetModel(admin.ApiError{ErrorCode: "RESOURCE_NOT_FOUND", Error: http.StatusNotFound})
	testCases := []struct {
		teamsErr      error
		name          string
		expectedError bool
	}{
		{
			name:          "Project deleted after listing is skipped",
			teamsErr:      &groupNotFoundErr,
			expectedError: false,
		},
		{
			name:          "Any other error fails the read",
			teamsErr:      errors.New("EOF"),
			expectedError: true,
		},
		{
			name:          "404 for a project that still exists fails the read",
			teamsErr:      &resourceNotFoundErr,
			expectedError: true,
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			teamsMock := mockadmin.NewTeamsAPI(t)
			teamsMock.EXPECT().ListGroupTeams(mock.Anything, dummyProjectID).Return(admin.ListGroupTeamsApiRequest{ApiService: teamsMock})
			teamsMock.EXPECT().ListGroupTeamsExecute(mock.Anything).Return(nil, nil, tc.teamsErr)

			projectsRes := &admin.PaginatedAtlasGroup{
				Results:    []admin.Group{{Id: conversion.StringPtr(dummyProjectID)}},
				TotalCount: conversion.IntPtr(1),
			}
			results, diags := project.PopulateProjectsDataSourceModelForTest(t.Context(), &admin.APIClient{TeamsAPI: teamsMock}, projectsRes)

			if diags.HasError() != tc.expectedError {
				t.Errorf("Case %s: Received unexpected diagnostics: %v", tc.name, diags)
			}
			if len(results) != 0 {
				t.Errorf("Case %s: Expected no results, got %d", tc.name, len(results))
			}
		})
	}
}

func TestFilterUserDefinedLimits(t *testing.T) {
	testCases := []struct {
		name           string
		allAtlasLimits []admin.DataFederationLimit
		tfLimits       []project.TFLimitModel
		expectedResult []admin.DataFederationLimit
	}{
		{
			name: "FilterUserDefinedLimits",
			allAtlasLimits: []admin.DataFederationLimit{
				createDataFederationLimit("1"),
				createDataFederationLimit("2"),
				createDataFederationLimit("3"),
			},
			tfLimits: []project.TFLimitModel{
				{
					Name: types.StringValue("1"),
				},
				{
					Name: types.StringValue("2"),
				},
			},
			expectedResult: []admin.DataFederationLimit{
				createDataFederationLimit("1"),
				createDataFederationLimit("2"),
			},
		},
		{
			name: "FilterUserDefinedLimits",
			allAtlasLimits: []admin.DataFederationLimit{
				createDataFederationLimit("1"),
			},
			tfLimits:       []project.TFLimitModel{},
			expectedResult: []admin.DataFederationLimit{},
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			resultModel := project.FilterUserDefinedLimits(tc.allAtlasLimits, tc.tfLimits)
			if !reflect.DeepEqual(resultModel, tc.expectedResult) {
				t.Errorf("Filtered DataFederationlimit did not match expected output")
			}
		})
	}
}

func TestUpdateProject(t *testing.T) {
	testCases := []struct {
		name          string
		mockResponses ProjectResponse
		projectState  project.TFProjectRSModel
		projectPlan   project.TFProjectRSModel
		expectedError bool
	}{
		{
			name:         "Successful update",
			projectState: projectStateName,
			projectPlan:  projectStateNameDiff,
			mockResponses: ProjectResponse{
				Err: nil,
			},
			expectedError: false,
		},
		{
			name:         "Same project names; No update",
			projectState: projectStateName,
			projectPlan:  projectStateName,
			mockResponses: ProjectResponse{
				Err: nil,
			},
			expectedError: false,
		},
		{
			name:         "Failed API call; Failed update",
			projectState: projectStateName,
			projectPlan:  projectStateNameDiff,
			mockResponses: ProjectResponse{
				Project:      nil,
				HTTPResponse: &http.Response{StatusCode: http.StatusServiceUnavailable},
				Err:          errors.New("Service Unavailable"),
			},
			expectedError: true,
		},
	}

	for i, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			svc := mockadmin.NewProjectsAPI(t)
			svc.EXPECT().UpdateGroup(mock.Anything, mock.Anything, mock.Anything).Return(admin.UpdateGroupApiRequest{ApiService: svc}).Maybe()

			svc.EXPECT().UpdateGroupExecute(mock.Anything).Return(tc.mockResponses.Project, tc.mockResponses.HTTPResponse, tc.mockResponses.Err).Maybe()

			err := project.UpdateProject(t.Context(), svc, &testCases[i].projectState, &testCases[i].projectPlan)

			if (err != nil) != tc.expectedError {
				t.Errorf("Case %s: Received unexpected error: %v", tc.name, err)
			}
		})
	}
}

func TestUpdateProjectLimits(t *testing.T) {
	twoLimits := []project.TFLimitModel{
		{
			Name: types.StringValue("limit1"),
		},
		{
			Name: types.StringValue("limit2"),
		},
	}
	oneLimit := []project.TFLimitModel{
		{
			Name: types.StringValue("limit1"),
		},
	}
	updatedLimit := []project.TFLimitModel{
		{
			Name:  types.StringValue("limit1"),
			Value: types.Int64Value(6),
		},
	}
	singleLimitSet, _ := types.SetValueFrom(t.Context(), project.TfLimitObjectType, oneLimit)
	updatedLimitSet, _ := types.SetValueFrom(t.Context(), project.TfLimitObjectType, updatedLimit)
	twoLimitSet, _ := types.SetValueFrom(t.Context(), project.TfLimitObjectType, twoLimits)
	testCases := []struct {
		name          string
		mockResponses DeleteProjectLimitResponse
		projectState  project.TFProjectRSModel
		projectPlan   project.TFProjectRSModel
		expectedError bool
	}{
		{
			name: "Limits has not changed",
			projectState: project.TFProjectRSModel{
				Name:   name,
				Limits: singleLimitSet,
			},
			projectPlan: project.TFProjectRSModel{
				Name:   name,
				Limits: singleLimitSet,
			},
			mockResponses: DeleteProjectLimitResponse{},
			expectedError: false,
		},
		{
			name: "Adding limits",
			projectState: project.TFProjectRSModel{
				Name:   name,
				Limits: singleLimitSet,
			},
			projectPlan: project.TFProjectRSModel{
				Name:   name,
				Limits: twoLimitSet,
			},
			mockResponses: DeleteProjectLimitResponse{
				Err: nil,
			},
			expectedError: false,
		},
		{
			name: "Removing limits",
			projectState: project.TFProjectRSModel{
				Name:   name,
				Limits: twoLimitSet,
			},
			projectPlan: project.TFProjectRSModel{
				Name:   name,
				Limits: singleLimitSet,
			},
			mockResponses: DeleteProjectLimitResponse{
				Err: nil,
			},
			expectedError: false,
		},
		{
			name: "Updating limits",
			projectState: project.TFProjectRSModel{
				Name:   name,
				Limits: singleLimitSet,
			},
			projectPlan: project.TFProjectRSModel{
				Name:   name,
				Limits: updatedLimitSet,
			},
			mockResponses: DeleteProjectLimitResponse{
				Err: nil,
			},
			expectedError: false,
		},
	}

	for i, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			svc := mockadmin.NewProjectsAPI(t)

			svc.EXPECT().DeleteGroupLimit(mock.Anything, mock.Anything, mock.Anything).Return(admin.DeleteGroupLimitApiRequest{ApiService: svc}).Maybe()
			svc.EXPECT().DeleteGroupLimitExecute(mock.Anything).Return(tc.mockResponses.HTTPResponse, tc.mockResponses.Err).Maybe()

			svc.EXPECT().SetGroupLimit(mock.Anything, mock.Anything, mock.Anything, mock.Anything).Return(admin.SetGroupLimitApiRequest{ApiService: svc}).Maybe()
			svc.EXPECT().SetGroupLimitExecute(mock.Anything).Return(nil, nil, nil).Maybe()

			err := project.UpdateProjectLimits(t.Context(), svc, &testCases[i].projectState, &testCases[i].projectPlan)

			if (err != nil) != tc.expectedError {
				t.Errorf("Case %s: Received unexpected error: %v", tc.name, err)
			}
		})
	}
}

func TestUpdateProjectTeams(t *testing.T) {
	teamRoles, _ := types.SetValueFrom(t.Context(), types.StringType, []string{"BASIC_PERMISSION"})
	teamOne := project.TFTeamModel{
		TeamID:    types.StringValue("team1"),
		RoleNames: teamRoles,
	}
	teamTwo := project.TFTeamModel{
		TeamID: types.StringValue("team2"),
	}
	teamRolesUpdated, _ := types.SetValueFrom(t.Context(), types.StringType, []string{"ADMIN_PERMISSION"})
	updatedTeam := project.TFTeamModel{
		TeamID:    types.StringValue("team1"),
		RoleNames: teamRolesUpdated,
	}
	singleTeamSet, _ := types.SetValueFrom(t.Context(), project.TfTeamObjectType, []project.TFTeamModel{teamOne})
	twoTeamSet, _ := types.SetValueFrom(t.Context(), project.TfTeamObjectType, []project.TFTeamModel{teamOne, teamTwo})
	updatedTeamSet, _ := types.SetValueFrom(t.Context(), project.TfTeamObjectType, []project.TFTeamModel{updatedTeam})

	testCases := []struct {
		name          string
		projectState  project.TFProjectRSModel
		projectPlan   project.TFProjectRSModel
		expectedError bool
	}{
		{
			name: "Teams has not changed",
			projectState: project.TFProjectRSModel{
				Name:  name,
				Teams: singleTeamSet,
			},
			projectPlan: project.TFProjectRSModel{
				Name:  name,
				Teams: singleTeamSet,
			},
			expectedError: false,
		},
		{
			name: "Add teams",
			projectState: project.TFProjectRSModel{
				Name:  name,
				Teams: singleTeamSet,
			},
			projectPlan: project.TFProjectRSModel{
				Name:  name,
				Teams: twoTeamSet,
			},
			expectedError: false,
		},
		{
			name: "Remove teams",
			projectState: project.TFProjectRSModel{
				Name:  name,
				Teams: twoTeamSet,
			},
			projectPlan: project.TFProjectRSModel{
				Name:  name,
				Teams: singleTeamSet,
			},
			expectedError: false,
		},
		{
			name: "Update teams",
			projectState: project.TFProjectRSModel{
				Name:  name,
				Teams: singleTeamSet,
			},
			projectPlan: project.TFProjectRSModel{
				Name:  name,
				Teams: updatedTeamSet,
			},
			expectedError: false,
		},
	}

	for i, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			svc := mockadmin.NewTeamsAPI(t)

			svc.EXPECT().AddGroupTeams(mock.Anything, mock.Anything, mock.Anything).Return(admin.AddGroupTeamsApiRequest{ApiService: svc}).Maybe()
			svc.EXPECT().AddGroupTeamsExecute(mock.Anything).Return(nil, nil, nil).Maybe()

			svc.EXPECT().RemoveGroupTeam(mock.Anything, mock.Anything, mock.Anything).Return(admin.RemoveGroupTeamApiRequest{ApiService: svc}).Maybe()
			svc.EXPECT().RemoveGroupTeamExecute(mock.Anything).Return(nil, nil).Maybe()

			svc.EXPECT().UpdateGroupTeam(mock.Anything, mock.Anything, mock.Anything, mock.Anything).Return(admin.UpdateGroupTeamApiRequest{ApiService: svc}).Maybe()
			svc.EXPECT().UpdateGroupTeamExecute(mock.Anything).Return(nil, nil, nil).Maybe()

			err := project.UpdateProjectTeams(t.Context(), svc, &testCases[i].projectState, &testCases[i].projectPlan)

			if (err != nil) != tc.expectedError {
				t.Errorf("Case %s: Received unexpected error: %v", tc.name, err)
			}
		})
	}
}

func TestResourceProjectDependentsDeletingRefreshFunc(t *testing.T) {
	testCases := []struct {
		mockResponses AdvancedClusterDescriptionResponse
		name          string
		expectedError bool
	}{
		{
			name: "Error not from the API",
			mockResponses: AdvancedClusterDescriptionResponse{
				AdvancedClusterDescription: &admin.PaginatedClusterDescription20240805{},
				Err:                        errors.New("Non-API error"),
			},
			expectedError: true,
		},
		{
			name: "Error from the API",
			mockResponses: AdvancedClusterDescriptionResponse{
				AdvancedClusterDescription: &admin.PaginatedClusterDescription20240805{},
				Err:                        &admin.GenericOpenAPIError{},
			},
			expectedError: true,
		},
		{
			name: "Successful API call",
			mockResponses: AdvancedClusterDescriptionResponse{
				AdvancedClusterDescription: &admin.PaginatedClusterDescription20240805{
					TotalCount: conversion.IntPtr(2),
					Results: []admin.ClusterDescription20240805{
						{StateName: conversion.StringPtr("IDLE")},
						{StateName: conversion.StringPtr("DELETING")},
					},
				},
				Err: nil,
			},
			expectedError: false,
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			svc := mockadmin.NewClustersAPI(t)

			svc.EXPECT().ListClusters(mock.Anything, dummyProjectID).Return(admin.ListClustersApiRequest{ApiService: svc})
			svc.EXPECT().ListClustersExecute(mock.Anything).Return(tc.mockResponses.AdvancedClusterDescription, tc.mockResponses.HTTPResponse, tc.mockResponses.Err)

			_, _, err := project.ResourceProjectDependentsDeletingRefreshFunc(t.Context(), dummyProjectID, svc)()

			if (err != nil) != tc.expectedError {
				t.Errorf("Case %s: Received unexpected error: %v", tc.name, err)
			}
		})
	}
}

const (
	resourceName         = "mongodbatlas_project.test"
	dataSourceNameByID   = "data.mongodbatlas_project.test"
	dataSourceNameByName = "data.mongodbatlas_project.test2"
	dataSourcePluralName = "data.mongodbatlas_projects.test"
)

func TestAccProject_basic(t *testing.T) {
	var (
		orgID          = os.Getenv("MONGODB_ATLAS_ORG_ID")
		projectName    = acc.RandomProjectName()
		projectOwnerID = os.Getenv("MONGODB_ATLAS_PROJECT_OWNER_ID")
	)
	commonChecks := map[string]string{
		"name":                                   projectName,
		"org_id":                                 orgID,
		"cluster_count":                          "0",
		"teams.#":                                "2",
		"is_slow_operation_thresholding_enabled": "true",
	}
	commonSetChecks := []string{
		"ip_addresses.services.clusters.#",
		"is_collect_database_specifics_statistics_enabled",
		"is_data_explorer_enabled",
		"is_extended_storage_sizes_enabled",
		"is_performance_advisor_enabled",
		"is_realtime_performance_panel_enabled",
		"is_schema_advisor_enabled",
		"is_cluster_ai_assistant_enabled",
		"is_atlas_home_page_ai_assistant_enabled",
		"is_data_explorer_gen_ai_features_enabled",
		"is_data_explorer_gen_ai_sample_document_passing_enabled",
		"is_native_reranking_enabled",
	}

	dataSourceChecks := map[string]string{
		"users.#": "1",
	}

	pluralDSChecks := map[string]knownvalue.Check{
		"users":                                  knownvalue.ListSizeExact(1),
		"is_slow_operation_thresholding_enabled": knownvalue.NotNull(),
	}

	checks := acc.AddAttrChecks(resourceName, nil, commonChecks)
	checks = acc.AddAttrChecks(dataSourceNameByID, checks, commonChecks)
	checks = acc.AddAttrChecks(dataSourceNameByName, checks, commonChecks)
	checks = acc.AddAttrChecks(dataSourceNameByID, checks, dataSourceChecks)
	checks = acc.AddAttrChecks(dataSourceNameByName, checks, dataSourceChecks)
	checks = acc.AddAttrSetChecks(resourceName, checks, commonSetChecks...)
	checks = acc.AddAttrSetChecks(dataSourceNameByID, checks, commonSetChecks...)
	checks = acc.AddAttrSetChecks(dataSourceNameByName, checks, commonSetChecks...)
	checks = append(checks, checkExists(resourceName), checkExists(dataSourceNameByID), checkExists(dataSourceNameByName))
	checks = acc.AddAttrSetChecks(dataSourcePluralName, checks, "total_count", "results.#")

	resource.ParallelTest(t, resource.TestCase{
		PreCheck:                 func() { acc.PreCheckBasic(t); acc.PreCheckProjectTeamsIDsWithMinCount(t, 3) },
		ProtoV6ProviderFactories: acc.TestAccProviderV6Factories,
		CheckDestroy:             acc.CheckDestroyProject,
		Steps: []resource.TestStep{
			{
				Config: configBasic(orgID, projectName, projectOwnerID, true,
					[]*admin.TeamRole{
						{
							TeamId:    acc.GetProjectTeamsIDsWithPos(0),
							RoleNames: []string{"GROUP_READ_ONLY", "GROUP_DATA_ACCESS_ADMIN"},
						},
						{
							TeamId:    acc.GetProjectTeamsIDsWithPos(1),
							RoleNames: []string{"GROUP_DATA_ACCESS_ADMIN", "GROUP_OWNER"},
						},
					},
					new(true),
				),
				Check: resource.ComposeAggregateTestCheckFunc(checks...),
				ConfigStateChecks: []statecheck.StateCheck{
					acc.PluralResultCheck(dataSourcePluralName, "name", knownvalue.StringExact(projectName), pluralDSChecks),
				},
			},
			{
				Config: configBasic(orgID, projectName, projectOwnerID, false,
					[]*admin.TeamRole{
						{
							TeamId:    acc.GetProjectTeamsIDsWithPos(0),
							RoleNames: []string{"GROUP_OWNER"},
						},
						{
							TeamId:    acc.GetProjectTeamsIDsWithPos(1),
							RoleNames: []string{"GROUP_DATA_ACCESS_READ_WRITE"},
						},
						{
							TeamId:    acc.GetProjectTeamsIDsWithPos(2),
							RoleNames: []string{"GROUP_READ_ONLY", "GROUP_DATA_ACCESS_ADMIN"},
						},
					},
					new(false),
				),
				Check: resource.ComposeAggregateTestCheckFunc(
					checkExists(resourceName),
					resource.TestCheckResourceAttr(resourceName, "name", projectName),
					resource.TestCheckResourceAttr(resourceName, "org_id", orgID),
					resource.TestCheckResourceAttr(resourceName, "cluster_count", "0"),
					resource.TestCheckResourceAttr(resourceName, "teams.#", "3"),
					resource.TestCheckResourceAttr(resourceName, "is_slow_operation_thresholding_enabled", "false"),
				),
			},
			{
				Config: configBasic(orgID, projectName, projectOwnerID, false,
					[]*admin.TeamRole{
						{
							TeamId:    acc.GetProjectTeamsIDsWithPos(0),
							RoleNames: []string{"GROUP_READ_ONLY", "GROUP_READ_ONLY"},
						},
						{
							TeamId:    acc.GetProjectTeamsIDsWithPos(1),
							RoleNames: []string{"GROUP_OWNER", "GROUP_DATA_ACCESS_ADMIN"},
						},
					},
					nil,
				),
				Check: resource.ComposeAggregateTestCheckFunc(
					checkExists(resourceName),
					resource.TestCheckResourceAttr(resourceName, "name", projectName),
					resource.TestCheckResourceAttr(resourceName, "org_id", orgID),
					resource.TestCheckResourceAttr(resourceName, "cluster_count", "0"),
					resource.TestCheckResourceAttr(resourceName, "teams.#", "2"),
					resource.TestCheckResourceAttr(resourceName, "is_slow_operation_thresholding_enabled", "false"),
				),
			},
			{
				ResourceName:            resourceName,
				ImportStateIdFunc:       acc.ImportStateProjectIDFunc(resourceName),
				ImportState:             true,
				ImportStateVerify:       true,
				ImportStateVerifyIgnore: []string{"with_default_alerts_settings", "project_owner_id"},
			},
		},
	})
}

func TestAccGovProject_withProjectOwner(t *testing.T) {
	acc.SkipInSA(t, "SA not supported in Gov tests yet")
	acc.SkipInAccessToken(t, "SA not supported in Gov tests yet")
	var (
		orgID          = os.Getenv("MONGODB_ATLAS_GOV_ORG_ID")
		projectOwnerID = os.Getenv("MONGODB_ATLAS_GOV_PROJECT_OWNER_ID")
		projectName    = acc.RandomProjectName()
	)

	resource.ParallelTest(t, resource.TestCase{
		PreCheck:                 func() { acc.PreCheckGovBasic(t) },
		ProtoV6ProviderFactories: acc.TestAccProviderV6Factories,
		CheckDestroy:             acc.CheckDestroyProjectGov,
		Steps: []resource.TestStep{
			{
				Config: configGovWithOwner(orgID, projectName, projectOwnerID),
				Check: resource.ComposeAggregateTestCheckFunc(
					checkExistsGov(resourceName),
					resource.TestCheckResourceAttr(resourceName, "name", projectName),
					resource.TestCheckResourceAttr(resourceName, "org_id", orgID),
					resource.TestCheckResourceAttr(resourceName, "project_owner_id", projectOwnerID),
					resource.TestCheckResourceAttr(resourceName, "region_usage_restrictions", "GOV_REGIONS_ONLY"),
				),
			},
		},
	})
}

func TestAccProject_withFalseDefaultSettings(t *testing.T) {
	var (
		orgID               = os.Getenv("MONGODB_ATLAS_ORG_ID")
		projectOwnerID      = os.Getenv("MONGODB_ATLAS_PROJECT_OWNER_ID")
		projectName         = acc.RandomProjectName()
		importResourceName  = resourceName + "2"
		alertSettingsFalse  = configWithDefaultAlertSettings(orgID, projectName, projectOwnerID, false)
		alertSettingsTrue   = configWithDefaultAlertSettings(orgID, projectName, projectOwnerID, true)
		alertSettingsAbsent = configBasic(orgID, projectName, "", false, nil, nil)
		// To test plan behavior after import it is necessary to use a different resource name, otherwise we get:
		// Terraform is already managing a remote object for mongodbatlas_project.test. To import to this address you must first remove the existing object from the state.
		// This happens because `ImportStatePersist` uses the previous WorkingDirectory where the state from previous steps are saved
		// resource "mongodbatlas_project" "test"  --> resource "mongodbatlas_project" "test2"
		alertSettingsFalseImport = strings.Replace(alertSettingsFalse, "test", "test2", 1)
		// Need BOTH  mongodbatlas_project.test and mongodbatlas_project.test2, otherwise we get:
		// expected empty plan, but mongodbatlas_project.test has planned action(s): [delete]
		alertSettingsAbsentImport = alertSettingsFalse + strings.Replace(alertSettingsAbsent, "test", "test2", 1)
	)

	resource.ParallelTest(t, resource.TestCase{
		PreCheck:                 func() { acc.PreCheckBasicOwnerID(t) },
		ProtoV6ProviderFactories: acc.TestAccProviderV6Factories,
		CheckDestroy:             acc.CheckDestroyProject,
		Steps: []resource.TestStep{
			{
				Config: alertSettingsFalse,
				Check: resource.ComposeAggregateTestCheckFunc(
					checkExists(resourceName),
					resource.TestCheckResourceAttr(resourceName, "name", projectName),
					resource.TestCheckResourceAttr(resourceName, "org_id", orgID),
				),
			},
			{
				Config:      alertSettingsTrue,
				ExpectError: regexp.MustCompile("with_default_alerts_settings cannot be updated or set after import, remove it from the configuration or use the state value"),
			},
			{
				Config:             alertSettingsFalseImport,
				ResourceName:       importResourceName,
				ImportStateIdFunc:  acc.ImportStateProjectIDFunc(resourceName),
				ImportState:        true,
				ImportStatePersist: true, // save the state to use it in the next plan
			},
			acc.TestStepCheckEmptyPlan(alertSettingsAbsentImport),
		},
	})
}

func TestAccProject_withUpdatedSettings(t *testing.T) {
	var (
		orgID          = os.Getenv("MONGODB_ATLAS_ORG_ID")
		projectOwnerID = os.Getenv("MONGODB_ATLAS_PROJECT_OWNER_ID")
		projectName    = acc.RandomProjectName()
	)

	resource.ParallelTest(t, resource.TestCase{
		PreCheck:                 func() { acc.PreCheckBasicOwnerID(t) },
		ProtoV6ProviderFactories: acc.TestAccProviderV6Factories,
		CheckDestroy:             acc.CheckDestroyProject,
		Steps: []resource.TestStep{
			{
				Config: configProjectWithSettings(projectName, orgID, projectOwnerID, false),
				Check:  projectSettingsChecks(orgID, projectOwnerID, projectName, false),
			},
			{
				Config: configProjectWithSettings(projectName, orgID, projectOwnerID, true),
				Check:  projectSettingsChecks(orgID, projectOwnerID, projectName, true),
			},
			{
				Config: configProjectWithSettings(projectName, orgID, projectOwnerID, false),
				Check:  projectSettingsChecks(orgID, projectOwnerID, projectName, false),
			},
			{
				Config: configProjectBasic(projectName, orgID, projectOwnerID),
				Check:  projectSettingsChecks(orgID, projectOwnerID, projectName, false),
			},
		},
	})
}

func configProjectBasic(projectName, orgID, projectOwnerID string) string {
	return fmt.Sprintf(`
		resource "mongodbatlas_project" "test" {
			name             = %[1]q
			org_id           = %[2]q
			project_owner_id = %[3]q
		}

		data "mongodbatlas_project" "test" {
			project_id = mongodbatlas_project.test.id
		}
	`, projectName, orgID, projectOwnerID)
}

func configProjectWithSettings(projectName, orgID, projectOwnerID string, value bool) string {
	return fmt.Sprintf(`
		resource "mongodbatlas_project" "test" {
			name             = %[1]q
			org_id           = %[2]q
			project_owner_id = %[3]q
			is_collect_database_specifics_statistics_enabled = %[4]t
			is_data_explorer_enabled = %[4]t
			is_extended_storage_sizes_enabled = %[4]t
			is_performance_advisor_enabled = %[4]t
			is_realtime_performance_panel_enabled = %[4]t
			is_schema_advisor_enabled = %[4]t
			is_cluster_ai_assistant_enabled = %[4]t
			is_atlas_home_page_ai_assistant_enabled = %[4]t
			is_data_explorer_gen_ai_features_enabled = %[4]t
			is_data_explorer_gen_ai_sample_document_passing_enabled = %[4]t
			is_native_reranking_enabled = %[4]t
		}

		data "mongodbatlas_project" "test" {
			project_id = mongodbatlas_project.test.id
		}
	`, projectName, orgID, projectOwnerID, value)
}

func projectSettingsChecks(orgID, projectOwnerID, projectName string, value bool) resource.TestCheckFunc {
	v := fmt.Sprintf("%t", value)
	settingAttrs := []string{
		"is_collect_database_specifics_statistics_enabled",
		"is_data_explorer_enabled",
		"is_extended_storage_sizes_enabled",
		"is_performance_advisor_enabled",
		"is_realtime_performance_panel_enabled",
		"is_schema_advisor_enabled",
		"is_cluster_ai_assistant_enabled",
		"is_atlas_home_page_ai_assistant_enabled",
		"is_data_explorer_gen_ai_features_enabled",
		"is_data_explorer_gen_ai_sample_document_passing_enabled",
		"is_native_reranking_enabled",
	}
	checks := []resource.TestCheckFunc{
		checkExists(resourceName),
		resource.TestCheckResourceAttr(resourceName, "name", projectName),
		resource.TestCheckResourceAttr(resourceName, "org_id", orgID),
		resource.TestCheckResourceAttr(resourceName, "project_owner_id", projectOwnerID),
		resource.TestCheckResourceAttr(resourceName, "with_default_alerts_settings", "true"),
	}
	for _, attr := range settingAttrs {
		checks = append(checks,
			resource.TestCheckResourceAttr(resourceName, attr, v),
			resource.TestCheckResourceAttr(dataSourceNameByID, attr, v),
		)
	}
	return resource.ComposeAggregateTestCheckFunc(checks...)
}

func TestAccProject_withUpdatedRole(t *testing.T) {
	var (
		orgID           = os.Getenv("MONGODB_ATLAS_ORG_ID")
		projectName     = acc.RandomProjectName()
		roleName        = "GROUP_DATA_ACCESS_ADMIN"
		roleNameUpdated = "GROUP_READ_ONLY"
		clusterCount    = "0"
	)
	resource.ParallelTest(t, resource.TestCase{
		PreCheck:                 func() { acc.PreCheckBasic(t); acc.PreCheckProjectTeamsIDsWithMinCount(t, 1) },
		ProtoV6ProviderFactories: acc.TestAccProviderV6Factories,
		CheckDestroy:             acc.CheckDestroyProject,
		Steps: []resource.TestStep{
			{
				Config: configWithUpdatedRole(orgID, projectName, acc.GetProjectTeamsIDsWithPos(0), roleName),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr(resourceName, "name", projectName),
					resource.TestCheckResourceAttr(resourceName, "org_id", orgID),
					resource.TestCheckResourceAttr(resourceName, "cluster_count", clusterCount),
				),
			},
			{
				Config: configWithUpdatedRole(orgID, projectName, acc.GetProjectTeamsIDsWithPos(0), roleNameUpdated),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr(resourceName, "name", projectName),
					resource.TestCheckResourceAttr(resourceName, "org_id", orgID),
					resource.TestCheckResourceAttr(resourceName, "cluster_count", clusterCount),
				),
			},
		},
	})
}

func TestAccProject_updatedToEmptyRoles(t *testing.T) {
	var (
		projectName = acc.RandomProjectName()
		orgID       = os.Getenv("MONGODB_ATLAS_ORG_ID")
	)
	resource.ParallelTest(t, resource.TestCase{
		PreCheck:                 func() { acc.PreCheckBasic(t); acc.PreCheckProjectTeamsIDsWithMinCount(t, 1) },
		ProtoV6ProviderFactories: acc.TestAccProviderV6Factories,
		CheckDestroy:             acc.CheckDestroyProject,
		Steps: []resource.TestStep{
			{
				Config: configBasic(orgID, projectName, "", false,
					[]*admin.TeamRole{
						{
							TeamId:    acc.GetProjectTeamsIDsWithPos(0),
							RoleNames: []string{"GROUP_OWNER", "GROUP_READ_ONLY"},
						},
					},
					nil,
				),
				Check: resource.ComposeAggregateTestCheckFunc(
					checkExists(resourceName),
					resource.TestCheckResourceAttr(resourceName, "teams.#", "1"),
					resource.TestCheckResourceAttr(resourceName, "teams.0.team_id", acc.GetProjectTeamsIDsWithPos(0)),
					resource.TestCheckResourceAttr(resourceName, "teams.0.role_names.#", "2"),
					resource.TestCheckTypeSetElemAttr(resourceName, "teams.0.role_names.*", "GROUP_OWNER"),
					resource.TestCheckTypeSetElemAttr(resourceName, "teams.0.role_names.*", "GROUP_READ_ONLY"),
				),
			},
			{
				Config: configBasic(orgID, projectName, "", false, nil, nil),
				Check: resource.ComposeAggregateTestCheckFunc(
					checkExists(resourceName),
					resource.TestCheckResourceAttr(resourceName, "teams.#", "0"),
				),
			},
		},
	})
}

func TestAccProject_withUpdatedLimits(t *testing.T) {
	var (
		orgID       = os.Getenv("MONGODB_ATLAS_ORG_ID")
		projectName = acc.RandomProjectName()
		limitChecks = []map[string]string{
			{
				"name":  "atlas.project.deployment.clusters",
				"value": "1",
			},
			{
				"name":  "atlas.project.deployment.nodesPerPrivateLinkRegion",
				"value": "1",
			},
		}
	)
	checks := []resource.TestCheckFunc{checkExists(resourceName), checkExists(dataSourceNameByID)}
	for _, check := range limitChecks {
		checks = append(checks,
			resource.TestCheckTypeSetElemNestedAttrs(resourceName, "limits.*", check),
			resource.TestCheckTypeSetElemNestedAttrs(dataSourceNameByID, "limits.*", check),
		)
	}
	resource.ParallelTest(t, resource.TestCase{
		PreCheck:                 func() { acc.PreCheckBasic(t) },
		ProtoV6ProviderFactories: acc.TestAccProviderV6Factories,
		CheckDestroy:             acc.CheckDestroyProject,
		Steps: []resource.TestStep{
			{
				Config: configWithLimits(orgID, projectName, []*admin.DataFederationLimit{
					{
						Name:  "atlas.project.deployment.clusters",
						Value: 1,
					},
					{
						Name:  "atlas.project.deployment.nodesPerPrivateLinkRegion",
						Value: 1,
					},
				}),
				Check: resource.ComposeAggregateTestCheckFunc(checks...),
			},
			{
				Config: configWithLimits(orgID, projectName, []*admin.DataFederationLimit{
					{
						Name:  "atlas.project.deployment.nodesPerPrivateLinkRegion",
						Value: 2,
					},
				}),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr(resourceName, "name", projectName),
					resource.TestCheckResourceAttr(resourceName, "org_id", orgID),
					resource.TestCheckResourceAttr(resourceName, "limits.0.name", "atlas.project.deployment.nodesPerPrivateLinkRegion"),
					resource.TestCheckResourceAttr(resourceName, "limits.0.value", "2"),
				),
			},
			{
				Config: configWithLimits(orgID, projectName, []*admin.DataFederationLimit{
					{
						Name:  "atlas.project.deployment.nodesPerPrivateLinkRegion",
						Value: 3,
					},
					{
						Name:  "atlas.project.security.databaseAccess.customRoles",
						Value: 110,
					},
					{
						Name:  "atlas.project.security.databaseAccess.users",
						Value: 30,
					},
				}),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr(resourceName, "name", projectName),
					resource.TestCheckResourceAttr(resourceName, "org_id", orgID),
					resource.TestCheckTypeSetElemNestedAttrs(
						resourceName,
						"limits.*",
						map[string]string{
							"name":  "atlas.project.deployment.nodesPerPrivateLinkRegion",
							"value": "3",
						},
					),
					resource.TestCheckTypeSetElemNestedAttrs(
						resourceName,
						"limits.*",
						map[string]string{
							"name":  "atlas.project.security.databaseAccess.customRoles",
							"value": "110",
						},
					),
					resource.TestCheckTypeSetElemNestedAttrs(
						resourceName,
						"limits.*",
						map[string]string{
							"name":  "atlas.project.security.databaseAccess.users",
							"value": "30",
						},
					),
				),
			},
		},
	})
}

func TestAccProject_updatedToEmptyLimits(t *testing.T) {
	var (
		orgID       = os.Getenv("MONGODB_ATLAS_ORG_ID")
		projectName = acc.RandomProjectName()
	)
	resource.ParallelTest(t, resource.TestCase{
		PreCheck:                 func() { acc.PreCheckBasic(t) },
		ProtoV6ProviderFactories: acc.TestAccProviderV6Factories,
		CheckDestroy:             acc.CheckDestroyProject,
		Steps: []resource.TestStep{
			{
				Config: configWithLimits(orgID, projectName, []*admin.DataFederationLimit{
					{
						Name:  "atlas.project.deployment.clusters",
						Value: 1,
					},
				}),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr(resourceName, "limits.#", "1"),
					resource.TestCheckResourceAttr(resourceName, "limits.0.name", "atlas.project.deployment.clusters"),
					resource.TestCheckResourceAttr(resourceName, "limits.0.value", "1"),
				),
			},
			{
				Config: configWithLimits(orgID, projectName, nil),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr(resourceName, "limits.#", "0"),
				),
			},
		},
	})
}

func TestAccProject_withInvalidLimitName(t *testing.T) {
	var (
		orgID       = os.Getenv("MONGODB_ATLAS_ORG_ID")
		projectName = acc.RandomProjectName()
	)

	resource.ParallelTest(t, resource.TestCase{
		PreCheck:                 func() { acc.PreCheckBasic(t) },
		ProtoV6ProviderFactories: acc.TestAccProviderV6Factories,
		CheckDestroy:             acc.CheckDestroyProject,
		Steps: []resource.TestStep{
			{
				Config: configWithLimits(orgID, projectName, []*admin.DataFederationLimit{
					{
						Name:  "incorrect.name",
						Value: 1,
					},
				}),
				ExpectError: regexp.MustCompile("Not Found"),
			},
		},
	})
}

func TestAccProject_withInvalidLimitNameOnUpdate(t *testing.T) {
	var (
		orgID       = os.Getenv("MONGODB_ATLAS_ORG_ID")
		projectName = acc.RandomProjectName()
	)

	resource.ParallelTest(t, resource.TestCase{
		PreCheck:                 func() { acc.PreCheckBasic(t) },
		ProtoV6ProviderFactories: acc.TestAccProviderV6Factories,
		CheckDestroy:             acc.CheckDestroyProject,
		Steps: []resource.TestStep{
			{
				Config: configWithLimits(orgID, projectName, []*admin.DataFederationLimit{}),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr(resourceName, "name", projectName),
					resource.TestCheckResourceAttr(resourceName, "org_id", orgID),
				),
			},
			{
				Config: configWithLimits(orgID, projectName, []*admin.DataFederationLimit{
					{
						Name:  "incorrect.name",
						Value: 1,
					},
				}),
				ExpectError: regexp.MustCompile("Not Found"),
			},
		},
	})
}

func TestAccProject_withTags(t *testing.T) {
	var (
		orgID        = os.Getenv("MONGODB_ATLAS_ORG_ID")
		projectName  = acc.RandomProjectName()
		nameUpdated  = "my-tag-name-updated"
		envUnchanged = "unchanged"
		tagsEmpty    = map[string]string{}
		tags1        = map[string]string{
			"Name":        "my-tag-name",
			"Environment": envUnchanged,
			"Deleted":     "short-lived",
		}
		tagsOneUpdatedOneDeleted = map[string]string{
			"Name":        nameUpdated,
			"Environment": envUnchanged,
			"NewKey":      "new-value",
		}
		tagsOnlyIgnored = map[string]string{
			"Name": nameUpdated,
		}
		longTagValue = strings.Repeat("a", 257)
	)

	resource.ParallelTest(t, resource.TestCase{
		PreCheck:                 func() { acc.PreCheckBasic(t) },
		ProtoV6ProviderFactories: acc.TestAccProviderV6Factories,
		CheckDestroy:             acc.CheckDestroyProject,
		Steps: []resource.TestStep{
			{
				Config: configWithTags(orgID, projectName, nil),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr(resourceName, "name", projectName),
					resource.TestCheckResourceAttr(resourceName, "org_id", orgID),
					resource.TestCheckResourceAttr(resourceName, "tags.#", "0"),
					resource.TestCheckResourceAttr(dataSourceNameByID, "tags.#", "0"),
				),
			},
			{
				Config:      configWithTags(orgID, projectName, map[string]string{"invalid-tag-value": "test?test"}),
				ExpectError: regexp.MustCompile(`contains invalid characters\W+Allowable characters include`),
			},
			{
				Config:      configWithTags(orgID, projectName, map[string]string{"long-tag": longTagValue}),
				ExpectError: regexp.MustCompile(`exceeded the maximum allowed length of \d+ characters`),
			},
			{
				Config: configWithTags(orgID, projectName, tagsEmpty),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr(resourceName, "tags.#", "0"),
					resource.TestCheckResourceAttr(dataSourceNameByID, "tags.#", "0"),
				),
			},
			{
				Config: configWithTags(orgID, projectName, tags1),
				Check:  tagChecks(tags1),
			},
			{
				Config: configWithTags(orgID, projectName, tagsOneUpdatedOneDeleted),
				Check:  tagChecks(tagsOneUpdatedOneDeleted, "Deleted"),
			},
			{
				Config: configWithTags(orgID, projectName, map[string]string{}, `tags["Name"]`),
				Check:  tagChecks(tagsOnlyIgnored, "Environment", "NewKey"),
			},
			{
				ResourceName:            resourceName,
				ImportStateIdFunc:       acc.ImportStateProjectIDFunc(resourceName),
				ImportState:             true,
				ImportStateVerify:       true,
				ImportStateVerifyIgnore: []string{"with_default_alerts_settings"},
			},
		},
	})
}

func TestAccProject_slowOperationReadOnly(t *testing.T) {
	var (
		orgID                  = os.Getenv("MONGODB_ATLAS_ORG_ID")
		projectName            = acc.RandomProjectName()
		config                 = configBasic(orgID, projectName, "", false, nil, new(false))
		providerConfigReadOnly = acc.ConfigOrgMemberProvider()
	)
	resource.ParallelTest(t, resource.TestCase{
		PreCheck:                 func() { acc.PreCheckBasic(t); acc.PreCheckPublicKey2(t) },
		ProtoV6ProviderFactories: acc.TestAccProviderV6Factories,
		CheckDestroy:             acc.CheckDestroyProject,
		Steps: []resource.TestStep{
			{
				Config: config,
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr(resourceName, "is_slow_operation_thresholding_enabled", "false"),
				),
			},
			{
				PreConfig: func() { changeRoles(t, orgID, projectName, "GROUP_READ_ONLY") },
				Config:    providerConfigReadOnly + config,
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr(resourceName, "is_slow_operation_thresholding_enabled", "false"),
				),
			},
			// Validate the API Key has a different role
			{
				Config:      providerConfigReadOnly + configBasic(orgID, projectName, "", false, nil, new(true)),
				ExpectError: regexp.MustCompile("error in project settings update"),
			},
			// read back again to ensure no changes, and allow deletion to work
			{
				Config: config,
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr(resourceName, "is_slow_operation_thresholding_enabled", "false"),
				),
			},
		},
	})
}

func changeRoles(t *testing.T, orgID, projectName, roleName string) {
	t.Helper()
	respProject, _, err := acc.ConnV2().ProjectsAPI.GetGroupByName(t.Context(), projectName).Execute()
	if err != nil {
		t.Fatalf("PreConfig: error finding project %s: %s", projectName, err)
	}
	projectID := respProject.GetId()
	if projectID == "" {
		t.Fatalf("PreConfig: error finding project %s", projectName)
	}
	api := acc.ConnV2().ProgrammaticAPIKeysAPI
	respList, _, err := api.ListOrgApiKeys(t.Context(), orgID).Execute()
	if err != nil {
		t.Fatalf("PreConfig: error listing org API keys for org %s: %s", orgID, err)
	}
	publicKey := os.Getenv("MONGODB_ATLAS_PUBLIC_KEY_READ_ONLY")
	keys := respList.GetResults()
	for _, result := range keys {
		if result.GetPublicKey() != publicKey {
			continue
		}
		apiKeyID := result.GetId()
		// The project must have the key assigned before its roles can be used.
		assignment := []admin.UserAccessRoleAssignment{{Roles: &[]string{roleName}}}
		_, err := api.AddGroupApiKey(t.Context(), projectID, apiKeyID, &assignment).Execute()
		if err != nil {
			t.Fatalf("PreConfig: error assigning key %s to project %s: %s", apiKeyID, projectID, err)
		}
		return
	}
	t.Fatal("PreConfig: key not found")
}

func createDataFederationLimit(limitName string) admin.DataFederationLimit {
	return admin.DataFederationLimit{
		Name: limitName,
	}
}

func tagChecks(tags map[string]string, notFoundKeys ...string) resource.TestCheckFunc {
	tagChecksValues := map[string]string{}
	for k, v := range tags {
		tagChecksValues[fmt.Sprintf("tags.%s", k)] = v
	}
	checks := []resource.TestCheckFunc{checkExists(resourceName)}
	checks = acc.AddAttrChecks(resourceName, checks, tagChecksValues)
	checks = acc.AddAttrChecks(dataSourceNameByID, checks, tagChecksValues)
	checks = acc.AddNoAttrSetChecks(resourceName, checks, notFoundKeys...)
	checks = acc.AddNoAttrSetChecks(dataSourceNameByID, checks, notFoundKeys...)
	return resource.ComposeAggregateTestCheckFunc(checks...)
}

func checkExists(resourceName string) resource.TestCheckFunc {
	return checkExistsWithConn(resourceName, acc.ConnV2())
}

func checkExistsGov(resourceName string) resource.TestCheckFunc {
	return checkExistsWithConn(resourceName, acc.ConnV2UsingGov())
}

func checkExistsWithConn(resourceName string, conn *admin.APIClient) resource.TestCheckFunc {
	return func(s *terraform.State) error {
		rs, ok := s.RootModule().Resources[resourceName]
		if !ok {
			return fmt.Errorf("not found: %s", resourceName)
		}
		if rs.Primary.ID == "" {
			return fmt.Errorf("no ID is set")
		}
		if _, _, err := conn.ProjectsAPI.GetGroupByName(context.Background(), rs.Primary.Attributes["name"]).Execute(); err == nil {
			return nil
		}
		return fmt.Errorf("project (%s) does not exist", rs.Primary.ID)
	}
}

func configBasic(orgID, projectName, projectOwnerID string, includeDataSource bool, teams []*admin.TeamRole, includeIsSlowOperationThresholdingEnabled *bool) string {
	var dataSourceStr string
	if includeDataSource {
		dataSourceStr = `
			data "mongodbatlas_project" "test" {
				project_id = mongodbatlas_project.test.id
			}

			data "mongodbatlas_project" "test2" {
				name = mongodbatlas_project.test.name
			}
			data "mongodbatlas_projects" "test" {
				depends_on = [mongodbatlas_project.test]
				items_per_page = 250
			}
		`
	}

	var additionalStr string
	if projectOwnerID != "" {
		additionalStr = fmt.Sprintf("project_owner_id = %q\n", projectOwnerID)
	}
	if includeIsSlowOperationThresholdingEnabled != nil {
		additionalStr += fmt.Sprintf("is_slow_operation_thresholding_enabled = %t\n", *includeIsSlowOperationThresholdingEnabled)
	}

	for _, t := range teams {
		additionalStr += fmt.Sprintf(`
		teams {
			team_id = %q
			role_names = %s
		}
		`, t.GetTeamId(), strings.ReplaceAll(fmt.Sprintf("%+q", t.RoleNames), " ", ","))
	}

	return fmt.Sprintf(`
		resource "mongodbatlas_project" "test" {
			org_id 			 = %[1]q
			name  			 = %[2]q

			%[3]s
		}

		%[4]s
	`, orgID, projectName, additionalStr, dataSourceStr)
}

func configGovWithOwner(orgID, projectName, projectOwnerID string) string {
	return acc.ConfigGovProvider() + fmt.Sprintf(`
		resource "mongodbatlas_project" "test" {
			org_id 			 = %[1]q
			name   			 = %[2]q
			project_owner_id = %[3]q
			region_usage_restrictions = "GOV_REGIONS_ONLY"
		}
	`, orgID, projectName, projectOwnerID)
}

func configWithDefaultAlertSettings(orgID, projectName, projectOwnerID string, withDefaultAlertsSettings bool) string {
	return fmt.Sprintf(`
		resource "mongodbatlas_project" "test" {
			org_id 			 = %[1]q
			name   			 = %[2]q
			project_owner_id = %[3]q
			with_default_alerts_settings = %[4]t
		}
	`, orgID, projectName, projectOwnerID, withDefaultAlertsSettings)
}

func configWithLimits(orgID, projectName string, limits []*admin.DataFederationLimit) string {
	var limitsString strings.Builder

	for _, limit := range limits {
		fmt.Fprintf(&limitsString, `
		limits {
			name = %[1]q
			value = %[2]d
		}
		`, limit.Name, limit.Value)
	}

	return fmt.Sprintf(`
		resource "mongodbatlas_project" "test" {
			org_id 			 = %[1]q
			name   			 = %[2]q

			%[3]s
		}

		data "mongodbatlas_project" "test" {
			project_id = mongodbatlas_project.test.id
		}
	`, orgID, projectName, limitsString.String())
}

func configWithUpdatedRole(orgID, projectName, teamID, roleName string) string {
	return fmt.Sprintf(`
		resource "mongodbatlas_project" "test" {
			org_id = %[1]q
			name   = %[2]q

			teams {
				team_id = %[3]q
				role_names = [ %[4]q ]
			}
		}
	`, orgID, projectName, teamID, roleName)
}

func configWithTags(orgID, projectName string, tags map[string]string, ignoreKeys ...string) string {
	return fmt.Sprintf(`
resource "mongodbatlas_project" "test" {
	org_id 			 = %[1]q
	name   			 = %[2]q
%[3]s
%[4]s
}
data "mongodbatlas_project" "test" {
	project_id = mongodbatlas_project.test.id
}
`, orgID, projectName, acc.FormatToHCLMap(tags, "\t", "tags"), acc.FormatToHCLLifecycleIgnore(ignoreKeys...))
}

type TeamRoleResponse struct {
	TeamRole     *admin.PaginatedTeamRole
	HTTPResponse *http.Response
	Err          error
}
type LimitsResponse struct {
	Err          error
	HTTPResponse *http.Response
	Limits       []admin.DataFederationLimit
}
type GroupSettingsResponse struct {
	GroupSettings *admin.GroupSettings
	HTTPResponse  *http.Response
	Err           error
}

type IPAddressesResponse struct {
	IPAddresses  *admin.GroupIPAddresses
	HTTPResponse *http.Response
	Err          error
}
type ProjectResponse struct {
	Project      *admin.Group
	HTTPResponse *http.Response
	Err          error
}
type DeleteProjectLimitResponse struct {
	HTTPResponse *http.Response
	Err          error
}
type AdvancedClusterDescriptionResponse struct {
	AdvancedClusterDescription *admin.PaginatedClusterDescription20240805
	HTTPResponse               *http.Response
	Err                        error
}

func TestAccProject_operationsContacts(t *testing.T) {
	var (
		orgID        = os.Getenv("MONGODB_ATLAS_ORG_ID")
		projectName  = acc.RandomProjectName()
		resourceName = "mongodbatlas_project.test"
		dsName       = "data.mongodbatlas_project.test"
	)
	cfg := func(attrs string) string {
		return fmt.Sprintf(`
			resource "mongodbatlas_project" "test" {
				org_id = %[1]q
				name   = %[2]q
				%[3]s
			}
			data "mongodbatlas_project" "test" {
				project_id = mongodbatlas_project.test.id
			}`, orgID, projectName, attrs)
	}
	step := func(attrs string, alerts string, contacts ...string) resource.TestStep {
		checks := []resource.TestCheckFunc{
			resource.TestCheckResourceAttr(resourceName, "operations_contacts.#", fmt.Sprint(len(contacts))),
			resource.TestCheckResourceAttr(dsName, "operations_contacts.#", fmt.Sprint(len(contacts))),
			resource.TestCheckResourceAttr(resourceName, "operations_contact_alerts_enabled", alerts),
			resource.TestCheckResourceAttr(dsName, "operations_contact_alerts_enabled", alerts),
		}
		for _, c := range contacts {
			checks = append(checks, resource.TestCheckTypeSetElemAttr(resourceName, "operations_contacts.*", c))
		}
		return resource.TestStep{Config: cfg(attrs), Check: resource.ComposeAggregateTestCheckFunc(checks...)}
	}

	resource.ParallelTest(t, resource.TestCase{
		PreCheck:                 func() { acc.PreCheckBasic(t) },
		ProtoV6ProviderFactories: acc.TestAccProviderV6Factories,
		CheckDestroy:             acc.CheckDestroyProject,
		Steps: []resource.TestStep{
			// A null element would otherwise be sent as an explicit null, clearing all contacts.
			{Config: cfg(`operations_contacts = ["a@example.com", null]`), PlanOnly: true, ExpectError: regexp.MustCompile("Null Set Value")},
			step(`operations_contacts = ["a@example.com"]
				operations_contact_alerts_enabled = true`, "true", "a@example.com"),
			step(`operations_contacts = ["a@example.com", "b@example.com"]
				operations_contact_alerts_enabled = true`, "true", "a@example.com", "b@example.com"),
			// Removing the contacts clears them and keeps the alerts preference.
			step(`operations_contact_alerts_enabled = true`, "true"),
			step(`operations_contacts = ["a@example.com"]`, "true", "a@example.com"),
			step(`operations_contacts = ["a@example.com"]
				is_data_explorer_enabled = false`, "true", "a@example.com"),
			step(``, "true"),
			{Config: cfg(``), ResourceName: resourceName, ImportState: true, ImportStateVerify: true, ImportStateVerifyIgnore: []string{"with_default_alerts_settings", "project_owner_id"}},
		},
	})
}
