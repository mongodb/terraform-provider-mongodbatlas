package clean

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"

	"go.mongodb.org/atlas-sdk/v20250312029/admin"

	"github.com/mongodb/terraform-provider-mongodbatlas/internal/common/dsschema"
	"github.com/mongodb/terraform-provider-mongodbatlas/internal/common/validate"
)

const ErrorCodeResourceNotFound = "RESOURCE_NOT_FOUND"

// ErrUnauthorized signals a transient HTTP 401 while accessing a project's resources (e.g. a
// project a concurrent run is creating or tearing down). Callers skip the project and retry next run.
var ErrUnauthorized = errors.New("unauthorized accessing project resources, skipping for this run")

// SkipUnauthorizedErr maps a transient 401 to ErrUnauthorized so the caller can skip the project;
// any other error is returned unchanged.
func SkipUnauthorizedErr(resp *http.Response, err error) error {
	if validate.StatusUnauthorized(resp) {
		return ErrUnauthorized
	}
	return err
}

// HasAnyPrefix reports whether value starts with one of the given prefixes.
func HasAnyPrefix(value string, prefixes []string) bool {
	for _, prefix := range prefixes {
		if strings.HasPrefix(value, prefix) {
			return true
		}
	}
	return false
}

// RemoveOrgServiceAccounts deletes the organization-level service accounts whose name starts with one of the given
// prefixes. Service accounts created at or after createdBefore are kept, so a cleanup run does not delete the account a
// running test is using. It returns the number of service accounts removed.
func RemoveOrgServiceAccounts(ctx context.Context, logf func(format string, args ...any), dryRun bool, client *admin.APIClient, orgID string, prefixes []string, createdBefore time.Time) (int, error) {
	serviceAccounts, err := dsschema.AllPages(ctx, func(ctx context.Context, pageNum int) (dsschema.PaginateResponse[admin.OrgServiceAccount], *http.Response, error) {
		serviceAccounts, resp, err := client.ServiceAccountsAPI.ListOrgServiceAccounts(ctx, orgID).ItemsPerPage(itemsPerPage).PageNum(pageNum).Execute()
		if err != nil {
			return nil, resp, SkipUnauthorizedErr(resp, err)
		}
		return serviceAccounts, resp, nil
	})
	if err != nil {
		return 0, err
	}
	removed := 0
	deleteErrors := make([]error, 0, len(serviceAccounts))
	for _, serviceAccount := range serviceAccounts {
		name := serviceAccount.GetName()
		if !HasAnyPrefix(name, prefixes) {
			continue
		}
		clientID := serviceAccount.GetClientId()
		if serviceAccount.GetCreatedAt().After(createdBefore) {
			logf("skip service account %s (%s), created after %s", name, clientID, createdBefore.Format(time.RFC3339))
			continue
		}
		if dryRun {
			logf("would remove service account %s (%s)", name, clientID)
			removed++
			continue
		}
		resp, err := client.ServiceAccountsAPI.DeleteOrgServiceAccount(ctx, clientID, orgID).Execute()
		if err != nil {
			if validate.StatusNotFound(resp) || admin.IsErrorCode(err, ErrorCodeResourceNotFound) {
				continue // already removed by a concurrent run
			}
			deleteErrors = append(deleteErrors, fmt.Errorf("delete service account %s (%s): %w", name, clientID, err))
			continue
		}
		logf("removed service account %s (%s)", name, clientID)
		removed++
	}
	return removed, errors.Join(deleteErrors...)
}

// RemoveStreamInstances deletes all stream instances in the project.
// It will also remove all stream processors associated with the stream instance.
func RemoveStreamInstances(ctx context.Context, dryRun bool, client *admin.APIClient, projectID string) (int, error) {
	streamInstances, resp, err := client.StreamsAPI.ListStreamWorkspaces(ctx, projectID).Execute()
	if err != nil {
		return 0, SkipUnauthorizedErr(resp, err)
	}

	for _, instance := range streamInstances.GetResults() {
		if !dryRun {
			if err := RemoveStreamInstance(ctx, client, projectID, instance.GetName()); err != nil {
				return 0, err
			}
		}
	}
	return len(streamInstances.GetResults()), nil
}

// RemoveStreamInstance deletes one stream instance and any processors that block its deletion. An instance that is
// already gone is not an error.
func RemoveStreamInstance(ctx context.Context, client *admin.APIClient, projectID, instanceName string) error {
	resp, err := client.StreamsAPI.DeleteStreamWorkspace(ctx, projectID, instanceName).Execute()
	if err == nil || validate.StatusNotFound(resp) {
		return nil
	}
	if !admin.IsErrorCode(err, "STREAM_TENANT_HAS_STREAM_PROCESSORS") {
		return err
	}
	streamProcessors, resp, err := client.StreamsAPI.GetStreamProcessors(ctx, projectID, instanceName).Execute()
	if err != nil {
		return SkipUnauthorizedErr(resp, err)
	}
	processors := streamProcessors.GetResults()
	for i := range processors {
		if _, err := client.StreamsAPI.DeleteStreamProcessor(ctx, projectID, instanceName, processors[i].Name).Execute(); err != nil {
			return err
		}
	}
	resp, err = client.StreamsAPI.DeleteStreamWorkspace(ctx, projectID, instanceName).Execute()
	if err != nil && !validate.StatusNotFound(resp) {
		return err
	}
	return nil
}

// RemovePrivateLinkConnections deletes all Stream Processing Private Link connections in the project;
// left behind, they block project deletion with CANNOT_CLOSE_GROUP_ACTIVE_STREAMS_RESOURCE.
func RemovePrivateLinkConnections(ctx context.Context, dryRun bool, client *admin.APIClient, projectID string) (int, error) {
	connections, resp, err := client.StreamsAPI.ListPrivateLinkConnections(ctx, projectID).Execute()
	if err != nil {
		return 0, SkipUnauthorizedErr(resp, err)
	}
	results := connections.GetResults()
	for i := range results {
		if !dryRun {
			_, err = client.StreamsAPI.DeletePrivateLinkConnection(ctx, projectID, results[i].GetId()).Execute()
			if admin.IsErrorCode(err, "STREAM_PRIVATE_LINK_IN_USE") {
				continue // still referenced by a stream connection, leave it for the next run
			}
			if err != nil {
				return 0, err
			}
		}
	}
	return len(results), nil
}
