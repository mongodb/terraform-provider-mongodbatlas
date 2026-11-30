package networkcontainer_test

import (
	"context"
	"errors"
	"net/http"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"
	"go.mongodb.org/atlas-sdk/v20250312029/admin"
	"go.mongodb.org/atlas-sdk/v20250312029/mockadmin"

	"github.com/mongodb/terraform-provider-mongodbatlas/internal/service/networkcontainer"
)

const (
	testProjectID   = "project-id"
	testContainerID = "container-id"
)

func atlasAPIError(statusCode int, errorCode, detail string) *admin.GenericOpenAPIError {
	apiErr := &admin.GenericOpenAPIError{}
	apiErr.SetError(detail)
	apiErr.SetModel(admin.ApiError{
		Error:     statusCode,
		ErrorCode: errorCode,
		Detail:    &detail,
	})
	return apiErr
}

func mockGetContainer(api *mockadmin.NetworkPeeringAPI, container *admin.CloudProviderContainer, status int, err error) *mockadmin.NetworkPeeringAPI_GetGroupContainerExecute_Call {
	api.EXPECT().GetGroupContainer(mock.Anything, testProjectID, testContainerID).
		Return(admin.GetGroupContainerApiRequest{ApiService: api})
	return api.EXPECT().GetGroupContainerExecute(mock.Anything).
		Return(container, &http.Response{StatusCode: status}, err)
}

func mockDeleteContainer(api *mockadmin.NetworkPeeringAPI, status int, err error) *mockadmin.NetworkPeeringAPI_DeleteGroupContainerExecute_Call {
	api.EXPECT().DeleteGroupContainer(mock.Anything, testProjectID, testContainerID).
		Return(admin.DeleteGroupContainerApiRequest{ApiService: api})
	return api.EXPECT().DeleteGroupContainerExecute(mock.Anything).
		Return(&http.Response{StatusCode: status}, err)
}

func TestResourceDeleteUsesDeleteWithoutTimeout(t *testing.T) {
	res := networkcontainer.Resource()
	assert.NotNil(t, res.DeleteWithoutTimeout)
	assert.Nil(t, res.DeleteContext)
	assert.Nil(t, res.Timeouts)
}

func TestResourceDeleteRefreshFuncPendingResultNonNil(t *testing.T) {
	for _, tc := range []struct {
		container *admin.CloudProviderContainer
		name      string
	}{
		{name: "populated container", container: &admin.CloudProviderContainer{Id: new(testContainerID), Provisioned: new(true)}},
		{name: "nil container fallback", container: nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			api := mockadmin.NewNetworkPeeringAPI(t)
			inUseErr := atlasAPIError(http.StatusConflict, "CONTAINERS_IN_USE", "Cannot modify in use containers.")
			mockGetContainer(api, tc.container, http.StatusOK, nil).Once()
			mockDeleteContainer(api, http.StatusConflict, inUseErr).Once()

			result, state, err := networkcontainer.NewDeleteRefreshFuncForTest(t.Context(), &admin.APIClient{NetworkPeeringAPI: api}, testProjectID, testContainerID)()
			require.NoError(t, err)
			assert.Equal(t, "provisioned_container", state)
			assert.NotNil(t, result)
		})
	}
}

func TestDeleteContainer(t *testing.T) {
	t.Run("container already gone before delete", func(t *testing.T) {
		api := mockadmin.NewNetworkPeeringAPI(t)
		mockGetContainer(api, nil, http.StatusNotFound, errors.New("not found")).Once()

		err := networkcontainer.DeleteContainerForTest(t.Context(), &admin.APIClient{NetworkPeeringAPI: api}, testProjectID, testContainerID, time.Second, 0, time.Millisecond)
		require.NoError(t, err)
	})

	t.Run("container already gone on delete", func(t *testing.T) {
		api := mockadmin.NewNetworkPeeringAPI(t)
		mockGetContainer(api, &admin.CloudProviderContainer{Id: new(testContainerID)}, http.StatusOK, nil).Once()
		mockDeleteContainer(api, http.StatusNotFound, errors.New("not found")).Once()

		err := networkcontainer.DeleteContainerForTest(t.Context(), &admin.APIClient{NetworkPeeringAPI: api}, testProjectID, testContainerID, time.Second, 0, time.Millisecond)
		require.NoError(t, err)
	})

	t.Run("container deleted immediately", func(t *testing.T) {
		api := mockadmin.NewNetworkPeeringAPI(t)
		mockGetContainer(api, &admin.CloudProviderContainer{Id: new(testContainerID)}, http.StatusOK, nil).Once()
		mockDeleteContainer(api, http.StatusNoContent, nil).Once()

		err := networkcontainer.DeleteContainerForTest(t.Context(), &admin.APIClient{NetworkPeeringAPI: api}, testProjectID, testContainerID, time.Second, 0, time.Millisecond)
		require.NoError(t, err)
	})

	for _, code := range []string{"CONTAINERS_IN_USE", "CANNOT_DELETE_RECENTLY_CREATED_CONTAINER"} {
		t.Run("retries "+code+" until deleted", func(t *testing.T) {
			api := mockadmin.NewNetworkPeeringAPI(t)
			inUseErr := atlasAPIError(http.StatusConflict, code, "HTTP 409 Conflict (Error code: "+code+")")
			mockGetContainer(api, &admin.CloudProviderContainer{Id: new(testContainerID), Provisioned: new(true)}, http.StatusOK, nil).Times(2)
			mockDeleteContainer(api, http.StatusConflict, inUseErr).Once()
			mockDeleteContainer(api, http.StatusNoContent, nil).Once()

			err := networkcontainer.DeleteContainerForTest(t.Context(), &admin.APIClient{NetworkPeeringAPI: api}, testProjectID, testContainerID, time.Second, 0, time.Millisecond)
			require.NoError(t, err)
		})
	}

	t.Run("non-retryable 409 fails immediately", func(t *testing.T) {
		api := mockadmin.NewNetworkPeeringAPI(t)
		otherConflictErr := atlasAPIError(http.StatusConflict, "CONTAINER_ALREADY_EXISTS", "unexpected conflict")
		mockGetContainer(api, &admin.CloudProviderContainer{Id: new(testContainerID)}, http.StatusOK, nil).Once()
		mockDeleteContainer(api, http.StatusConflict, otherConflictErr).Once()

		err := networkcontainer.DeleteContainerForTest(t.Context(), &admin.APIClient{NetworkPeeringAPI: api}, testProjectID, testContainerID, time.Second, 0, time.Millisecond)
		require.ErrorContains(t, err, "unexpected conflict")
		assert.NotContains(t, err.Error(), "last error:")
	})

	t.Run("non-retryable 403 fails immediately", func(t *testing.T) {
		api := mockadmin.NewNetworkPeeringAPI(t)
		mockGetContainer(api, &admin.CloudProviderContainer{Id: new(testContainerID)}, http.StatusOK, nil).Once()
		mockDeleteContainer(api, http.StatusForbidden, errors.New("forbidden")).Once()

		err := networkcontainer.DeleteContainerForTest(t.Context(), &admin.APIClient{NetworkPeeringAPI: api}, testProjectID, testContainerID, time.Second, 0, time.Millisecond)
		require.ErrorContains(t, err, "forbidden")
		assert.NotContains(t, err.Error(), "last error:")
	})

	t.Run("timeout surfaces provisioned state and last retryable 409 error", func(t *testing.T) {
		api := mockadmin.NewNetworkPeeringAPI(t)
		inUseErr := atlasAPIError(http.StatusConflict, "CONTAINERS_IN_USE", "Cannot modify in use containers.")
		mockGetContainer(api, &admin.CloudProviderContainer{Id: new(testContainerID), Provisioned: new(true)}, http.StatusOK, nil).Maybe()
		mockDeleteContainer(api, http.StatusConflict, inUseErr).Maybe()

		err := networkcontainer.DeleteContainerForTest(t.Context(), &admin.APIClient{NetworkPeeringAPI: api}, testProjectID, testContainerID, 250*time.Millisecond, 0, 25*time.Millisecond)
		require.Error(t, err)
		require.ErrorContains(t, err, "timeout while waiting")
		require.ErrorContains(t, err, "provisioned=true")
		require.ErrorContains(t, err, "Cannot modify in use containers.")
		require.ErrorIs(t, err, inUseErr)
	})

	t.Run("context deadline after poll surfaces provisioned=false and last retryable 409 error", func(t *testing.T) {
		api := mockadmin.NewNetworkPeeringAPI(t)
		inUseErr := atlasAPIError(http.StatusConflict, "CONTAINERS_IN_USE", "Cannot modify in use containers.")
		mockGetContainer(api, &admin.CloudProviderContainer{Id: new(testContainerID), Provisioned: new(false)}, http.StatusOK, nil).Maybe()
		mockDeleteContainer(api, http.StatusConflict, inUseErr).Maybe()

		ctx, cancel := context.WithTimeout(t.Context(), 250*time.Millisecond)
		defer cancel()

		err := networkcontainer.DeleteContainerForTest(ctx, &admin.APIClient{NetworkPeeringAPI: api}, testProjectID, testContainerID, time.Hour, 0, 25*time.Millisecond)
		require.Error(t, err)
		require.ErrorIs(t, err, context.DeadlineExceeded)
		require.ErrorContains(t, err, "provisioned=false")
		require.ErrorIs(t, err, inUseErr)
	})

	t.Run("timeout with nil Provisioned surfaces last error without provisioned field", func(t *testing.T) {
		api := mockadmin.NewNetworkPeeringAPI(t)
		inUseErr := atlasAPIError(http.StatusConflict, "CONTAINERS_IN_USE", "Cannot modify in use containers.")
		mockGetContainer(api, &admin.CloudProviderContainer{Id: new(testContainerID)}, http.StatusOK, nil).Maybe()
		mockDeleteContainer(api, http.StatusConflict, inUseErr).Maybe()

		err := networkcontainer.DeleteContainerForTest(t.Context(), &admin.APIClient{NetworkPeeringAPI: api}, testProjectID, testContainerID, 250*time.Millisecond, 0, 25*time.Millisecond)
		require.Error(t, err)
		assert.NotContains(t, err.Error(), "provisioned=")
		require.ErrorContains(t, err, "last error:")
		require.ErrorIs(t, err, inUseErr)
	})

	t.Run("context cancelled during delay returns cancellation without last error", func(t *testing.T) {
		api := mockadmin.NewNetworkPeeringAPI(t)
		ctx, cancel := context.WithCancel(t.Context())
		cancel()

		err := networkcontainer.DeleteContainerForTest(ctx, &admin.APIClient{NetworkPeeringAPI: api}, testProjectID, testContainerID, time.Hour, time.Minute, time.Millisecond)
		require.ErrorIs(t, err, context.Canceled)
		assert.NotContains(t, err.Error(), "last error:")
	})
}
