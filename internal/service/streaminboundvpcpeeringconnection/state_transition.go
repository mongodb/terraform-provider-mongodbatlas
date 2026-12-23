package streaminboundvpcpeeringconnection

import (
	"context"
	"fmt"
	"net/http"
	"time"

	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/retry"
	"github.com/mongodb/terraform-provider-mongodbatlas/internal/common/conversion"
	"github.com/mongodb/terraform-provider-mongodbatlas/internal/common/dsschema"
	"github.com/mongodb/terraform-provider-mongodbatlas/internal/common/validate"
	"go.mongodb.org/atlas-sdk/v20250312029/admin"
)

// Cloud status values reported by the API for an incoming VPC peering connection.
const (
	CloudStatusPendingAcceptance = "pending-acceptance"
	CloudStatusActive            = "active"
	CloudStatusFailed            = "failed"
	CloudStatusExpired           = "expired"
	CloudStatusRejected          = "rejected"
	CloudStatusDeleted           = "deleted"
)

// Local status values reported by the API when the Atlas-side processing of the
// connection failed, e.g. when the acceptance plan exhausted its retries.
const (
	LocalStatusScanFailed   = "SCAN_FAILED"
	LocalStatusUpdateFailed = "UPDATE_FAILED"
)

// Virtual states used by the pollers.
const (
	StateNotFound = "NOT_FOUND" // connection is absent from the list of incoming connections
	StateFound    = "FOUND"     // connection is present in the list of incoming connections
	StatePending  = "PENDING"   // connection exists but has not reached a terminal cloud status yet
)

// Poll intervals used by the resource's pollers. Discovery and deletion only progress
// with the periodic Atlas scan (about every 5 minutes), so faster polling would add API
// load without speeding anything up. Activation is confirmed quickly once Atlas
// schedules the accept move, so it polls more often to fail fast on errors.
const (
	discoveryPollInterval = 30 * time.Second
	activePollInterval    = 10 * time.Second
	deletePollInterval    = 30 * time.Second
)

// listConnections returns all incoming VPC peering connections that the given requester
// AWS account sent toward the project's Atlas VPC, iterating all pages. The HTTP response
// of the first page is returned so callers can distinguish list-level failures (e.g. a
// 404 when the project no longer exists) from an empty list.
func listConnections(ctx context.Context, api admin.StreamsAPI, projectID, requesterAccountID string) ([]admin.VPCPeeringConnection, *http.Response, error) {
	var firstResp *http.Response
	connections, err := dsschema.AllPages(ctx, func(ctx context.Context, pageNum int) (dsschema.PaginateResponse[admin.VPCPeeringConnection], *http.Response, error) {
		resp, httpResp, pageErr := api.ListVpcPeeringConnectionsWithParams(ctx, &admin.ListVpcPeeringConnectionsApiParams{
			GroupId:            projectID,
			RequesterAccountId: &requesterAccountID,
		}).PageNum(pageNum).Execute()
		if pageNum == 1 {
			firstResp = httpResp
		}
		return resp, httpResp, pageErr
	})
	return connections, firstResp, err
}

// FindConnection returns the incoming connection with the given name (the AWS `pcx-...`
// peering connection ID), or nil when it is absent from the list. A project that no longer
// exists fails the list with a 404, which also counts as absent, so Read and Delete treat
// it like any other missing connection instead of failing; other list errors are propagated.
func FindConnection(ctx context.Context, api admin.StreamsAPI, projectID, requesterAccountID, connectionID string) (*admin.VPCPeeringConnection, error) {
	connections, listResp, err := listConnections(ctx, api, projectID, requesterAccountID)
	if err != nil {
		if validate.StatusNotFound(listResp) {
			return nil, nil
		}
		return nil, err
	}
	return findConnectionByName(connections, connectionID), nil
}

// findConnectionByName returns the connection whose name matches, or nil when absent.
func findConnectionByName(connections []admin.VPCPeeringConnection, name string) *admin.VPCPeeringConnection {
	for i := range connections {
		if conversion.SafeValue(connections[i].Name) == name {
			return &connections[i]
		}
	}
	return nil
}

// findConnectionByVpc returns the connection whose requester VPC matches and that the
// resource can act on: a pending-acceptance request (the normal case), or an already
// active one (e.g. a previous run accepted the request but did not record the state, and
// AWS blocks a second request between the same VPC pair). Older connections with
// terminal cloud statuses are ignored, so a stale record cannot be mistaken for the new
// request while the Atlas scan has not discovered it yet. When accepterVpcID is not
// empty, only connections accepted by that Atlas VPC match, so a requester VPC that peers
// with several Atlas stream processing regions cannot pick the wrong connection.
func findConnectionByVpc(connections []admin.VPCPeeringConnection, requesterVpcID, accepterVpcID string) *admin.VPCPeeringConnection {
	var activeMatch *admin.VPCPeeringConnection
	for i := range connections {
		if conversion.SafeValue(connections[i].RequesterVpcId) != requesterVpcID {
			continue
		}
		if accepterVpcID != "" && conversion.SafeValue(connections[i].AccepterVpcId) != accepterVpcID {
			continue
		}
		switch conversion.SafeValue(connections[i].CloudStatus) {
		case CloudStatusPendingAcceptance:
			return &connections[i]
		case CloudStatusActive:
			if activeMatch == nil {
				activeMatch = &connections[i]
			}
		}
	}
	return activeMatch
}

// errAmbiguousActiveConnection is returned when discovery, without an exact
// aws_peering_connection_id to bind to, would fall back to adopting an already active
// connection. Adopting it silently can track the wrong request (e.g. a stale record left
// behind by an out-of-band deletion and recreation of the AWS peering request for the same
// VPC pair), so the user decides: import the connection or retry once Atlas discovers the
// new request.
func errAmbiguousActiveConnection(connectionID string) error {
	return fmt.Errorf("found the already active inbound VPC peering connection %s while waiting for the request to be discovered: if this is the connection you intend to track, import it (terraform import); otherwise wait for Atlas to discover the new request (its periodic scan runs about every 5 minutes) and apply again, or bind the request by setting aws_peering_connection_id", connectionID)
}

// validateBoundConnection checks that a connection found by its aws_peering_connection_id
// targets the configured VPC pair. The AWS peering connection ID is unique and its VPC
// pair never changes, so a populated field that differs from the configuration is a
// permanent mismatch: accepting the connection would peer an unintended VPC pair, and
// waiting longer cannot fix it, so the caller fails fast before acceptance. Fields the
// API has not populated yet carry no information, so they are not validated and
// discovery keeps waiting for a later poll instead of failing on missing data.
func validateBoundConnection(conn *admin.VPCPeeringConnection, requesterVpcID, accepterVpcID string) error {
	connRequesterVpcID := conversion.SafeValue(conn.RequesterVpcId)
	if connRequesterVpcID != "" && connRequesterVpcID != requesterVpcID {
		return fmt.Errorf("the inbound VPC peering connection %s has requester VPC %s, but requester_vpc_id is %s: correct requester_vpc_id or aws_peering_connection_id; the connection was not accepted",
			conversion.SafeValue(conn.Name), connRequesterVpcID, requesterVpcID)
	}
	connAccepterVpcID := conversion.SafeValue(conn.AccepterVpcId)
	if accepterVpcID != "" && connAccepterVpcID != "" && connAccepterVpcID != accepterVpcID {
		return fmt.Errorf("the inbound VPC peering connection %s has accepter VPC %s, but accepter_vpc_id is %s: correct accepter_vpc_id or aws_peering_connection_id; the connection was not accepted",
			conversion.SafeValue(conn.Name), connAccepterVpcID, accepterVpcID)
	}
	return nil
}

// WaitConnectionDiscovered polls the list of incoming connections until the peering
// request from the given requester VPC appears. Atlas merges discovered AWS requests
// into the list with a periodic server-side scan, so the request only shows up
// asynchronously after AWS created it. When awsPeeringConnectionID is set, discovery is
// bound to that exact request: a pending or already active record for the ID counts as
// discovered (safe, because AWS never reuses peering connection IDs), a terminal
// status for the ID fails immediately since the request can never be accepted again,
// and a record whose populated VPC fields differ from the configuration fails
// immediately because its VPC pair can never become the configured one (see
// validateBoundConnection). When it is not set, requests are matched by VPC pair
// (narrowed by accepterVpcID when set): a pending request is adopted, while an already
// active one returns errAmbiguousActiveConnection instead of being adopted silently.
func WaitConnectionDiscovered(ctx context.Context, api admin.StreamsAPI, projectID, requesterAccountID, requesterVpcID, accepterVpcID, awsPeeringConnectionID string, timeout, pollInterval time.Duration) (*admin.VPCPeeringConnection, error) {
	stateConf := &retry.StateChangeConf{
		Pending: []string{StateNotFound},
		Target:  []string{StateFound},
		Refresh: func() (any, string, error) {
			connections, _, err := listConnections(ctx, api, projectID, requesterAccountID)
			if err != nil {
				return nil, "", err
			}
			if awsPeeringConnectionID != "" {
				conn := findConnectionByName(connections, awsPeeringConnectionID)
				if conn == nil {
					return struct{}{}, StateNotFound, nil
				}
				// A mismatch between the bound request's VPC pair and the configuration is
				// permanent: accepting the connection would peer an unintended VPC pair, so
				// fail fast instead of polling until the timeout or accepting it.
				if err := validateBoundConnection(conn, requesterVpcID, accepterVpcID); err != nil {
					return nil, "", err
				}
				// A terminal status other than active means the bound request is dead
				// (e.g. it expired): waiting longer is pointless because a new request
				// gets a new ID. An active status counts as discovered (recovery of a
				// previously accepted request).
				if state, terminal := connectionState(conn); terminal && conversion.SafeValue(conn.CloudStatus) != CloudStatusActive {
					return conn, state, terminalStateError(projectID, conn)
				}
				return conn, StateFound, nil
			}
			if conn := findConnectionByVpc(connections, requesterVpcID, accepterVpcID); conn != nil {
				if conversion.SafeValue(conn.CloudStatus) == CloudStatusActive {
					return nil, "", errAmbiguousActiveConnection(conversion.SafeValue(conn.Name))
				}
				return conn, StateFound, nil
			}
			// The marker result must be non-nil: retry.StateChangeConf ignores the state
			// string for nil results and instead counts "not found" ticks, failing after
			// 20 consecutive ones. Discovery can take longer than that, so absence has to
			// be expressed as a pending state.
			return struct{}{}, StateNotFound, nil
		},
		Timeout:      timeout,
		PollInterval: pollInterval,
	}
	result, err := stateConf.WaitForStateContext(ctx)
	if err != nil {
		return nil, err
	}
	conn, ok := result.(*admin.VPCPeeringConnection)
	if !ok {
		return nil, fmt.Errorf("did not obtain a valid result when waiting for the inbound VPC peering connection request to be discovered")
	}
	return conn, nil
}

// WaitConnectionActive polls the connection until its cloud status is active. Terminal
// cloud statuses and failed Atlas-side local statuses also end the wait and are reported
// as errors including the API's status message and expiration time so failures are
// debuggable.
func WaitConnectionActive(ctx context.Context, api admin.StreamsAPI, projectID, requesterAccountID, connectionID string, timeout, pollInterval time.Duration) (*admin.VPCPeeringConnection, error) {
	stateConf := &retry.StateChangeConf{
		Pending: []string{StatePending},
		Target: []string{
			CloudStatusActive,
			CloudStatusFailed,
			CloudStatusExpired,
			CloudStatusRejected,
			CloudStatusDeleted,
			LocalStatusScanFailed,
			LocalStatusUpdateFailed,
		},
		Refresh: func() (any, string, error) {
			conn, err := FindConnection(ctx, api, projectID, requesterAccountID, connectionID)
			if err != nil {
				return nil, "", err
			}
			if conn == nil {
				return nil, "", fmt.Errorf("inbound VPC peering connection %s (project %s) not found while waiting for it to become active", connectionID, projectID)
			}
			state, terminal := connectionState(conn)
			if terminal {
				return conn, state, nil
			}
			return conn, StatePending, nil
		},
		Timeout:      timeout,
		PollInterval: pollInterval,
	}
	result, err := stateConf.WaitForStateContext(ctx)
	if err != nil {
		return nil, err
	}
	conn, _ := result.(*admin.VPCPeeringConnection)
	// A failed local status is reported as failure even when the cloud status is already
	// active: the Atlas-side failure and its status message must not be suppressed.
	if conn == nil || conversion.SafeValue(conn.CloudStatus) != CloudStatusActive || localStatusFailed(conn) {
		return nil, terminalStateError(projectID, conn)
	}
	return conn, nil
}

// localStatusFailed reports whether the connection has an Atlas-side failed local status
// (e.g. when the acceptance plan exhausts its retries, localStatus becomes UPDATE_FAILED
// with a status message). Success must never suppress it, regardless of the cloud status.
func localStatusFailed(conn *admin.VPCPeeringConnection) bool {
	switch conversion.SafeValue(conn.LocalStatus) {
	case LocalStatusScanFailed, LocalStatusUpdateFailed:
		return true
	}
	return false
}

// connectionState maps the connection's statuses to the state used by the pollers and
// reports whether the status is terminal. A failed Atlas-side local status is terminal
// regardless of the cloud status. Otherwise a terminal cloud status is any value other
// than active and the AWS in-progress values (pending-acceptance, provisioning, and any
// status the API has not reported yet).
func connectionState(conn *admin.VPCPeeringConnection) (string, bool) {
	if localStatusFailed(conn) {
		return conversion.SafeValue(conn.LocalStatus), true
	}
	switch cloudStatus := conversion.SafeValue(conn.CloudStatus); cloudStatus {
	case CloudStatusActive, CloudStatusFailed, CloudStatusExpired, CloudStatusRejected, CloudStatusDeleted:
		return cloudStatus, true
	}
	return StatePending, false
}

// terminalStateError describes a connection that ended the wait without becoming active.
func terminalStateError(projectID string, conn *admin.VPCPeeringConnection) error {
	if conn == nil {
		return fmt.Errorf("inbound VPC peering connection (project %s) did not become active", projectID)
	}
	expirationTime := "unknown"
	if conn.ExpirationTime != nil {
		expirationTime = conversion.TimeToString(*conn.ExpirationTime)
	}
	return fmt.Errorf("inbound VPC peering connection %s (project %s) did not become active: cloud status %q, local status %q, status message %q, expiration time %s",
		conversion.SafeValue(conn.Name), projectID,
		conversion.SafeValue(conn.CloudStatus), conversion.SafeValue(conn.LocalStatus), conversion.SafeValue(conn.StatusMessage), expirationTime)
}

// WaitConnectionDeleted polls until the connection disappears from the list of incoming
// connections. Atlas removes the record asynchronously once its scan observes the peering gone
// in AWS, so a successful DELETE response alone does not mean the connection is gone.
func WaitConnectionDeleted(ctx context.Context, api admin.StreamsAPI, projectID, requesterAccountID, connectionID string, timeout, pollInterval time.Duration) error {
	stateConf := &retry.StateChangeConf{
		Pending: []string{StateFound},
		Target:  []string{}, // absence of the connection is the target: a nil refresh result completes the wait
		Refresh: func() (any, string, error) {
			conn, err := FindConnection(ctx, api, projectID, requesterAccountID, connectionID)
			if err != nil {
				return nil, "", err
			}
			if conn != nil {
				return conn, StateFound, nil
			}
			return nil, "", nil
		},
		Timeout:      timeout,
		PollInterval: pollInterval,
	}
	_, err := stateConf.WaitForStateContext(ctx)
	return err
}
