package sls

import (
	"fmt"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/aliyun/aliyun-log-go-sdk/internal"
	"github.com/jarcoal/httpmock"
	"github.com/stretchr/testify/require"
)

func newMockConsumerSLSClient(endpoint string, transport *httpmock.MockTransport) *Client {
	client := CreateNormalInterface(endpoint, "testAccessKeyId", "testAccessKeySecret", "").(*Client)
	client.SetHTTPClient(&http.Client{Transport: transport})
	return client
}

func TestGetCheckpointAllShards(t *testing.T) {
	endpoint := "mock-test-endpoint.aliyuncs.com"
	project, logstore, cg := "test-project", "test-logstore", "test-cg"
	transport := httpmock.NewMockTransport()
	client := newMockConsumerSLSClient(endpoint, transport)

	exactURL := fmt.Sprintf("http://%s.%s/logstores/%s/consumergroups/%s", project, endpoint, logstore, cg)
	transport.RegisterResponder(http.MethodGet, exactURL,
		httpmock.NewStringResponder(http.StatusOK, `[
			{"shard": 0, "checkpoint": "cp-0", "updateTime": 1723094136866340, "consumer": "consumer-0"},
			{"shard": 1, "checkpoint": "cp-1", "updateTime": 1723094138355543, "consumer": "consumer-1"}
		]`))

	list, err := client.GetCheckpoint(project, logstore, cg)
	require.NoError(t, err)
	require.Len(t, list, 2)
	require.Equal(t, 0, list[0].ShardID)
	require.Equal(t, "cp-0", list[0].CheckPoint)
	require.Equal(t, 1, list[1].ShardID)
	require.Equal(t, "cp-1", list[1].CheckPoint)
}

func TestGetCheckpointWithShard(t *testing.T) {
	endpoint := "mock-test-endpoint.aliyuncs.com"
	project, logstore, cg := "test-project", "test-logstore", "test-cg"
	baseURL := fmt.Sprintf("http://%s.%s/logstores/%s/consumergroups/%s", project, endpoint, logstore, cg)

	t.Run("shard_0_with_checkpoint", func(t *testing.T) {
		transport := httpmock.NewMockTransport()
		client := newMockConsumerSLSClient(endpoint, transport)
		transport.RegisterResponder(http.MethodGet, baseURL+"?shard=0",
			httpmock.NewStringResponder(http.StatusOK, `[
				{"shard": 0, "checkpoint": "cp-0", "updateTime": 1723094136866340, "consumer": "consumer-0"}
			]`))

		cp, err := client.getCheckpointWithShard(project, logstore, cg, 0)
		require.NoError(t, err)
		require.Equal(t, &ConsumerGroupCheckPoint{
			ShardID:    0,
			CheckPoint: "cp-0",
			UpdateTime: 1723094136866340,
			Consumer:   "consumer-0",
		}, cp)
	})

	t.Run("shard_0_empty_checkpoint", func(t *testing.T) {
		transport := httpmock.NewMockTransport()
		client := newMockConsumerSLSClient(endpoint, transport)
		transport.RegisterResponder(http.MethodGet, baseURL+"?shard=0",
			httpmock.NewStringResponder(http.StatusOK, `[
				{"shard": 0, "checkpoint": "", "updateTime": 0, "consumer": ""}
			]`))

		cp, err := client.getCheckpointWithShard(project, logstore, cg, 0)
		require.NoError(t, err)
		require.NotNil(t, cp)
		require.Equal(t, 0, cp.ShardID)
		require.Equal(t, "", cp.CheckPoint)
	})

	t.Run("nonexistent_shard_empty_list", func(t *testing.T) {
		transport := httpmock.NewMockTransport()
		client := newMockConsumerSLSClient(endpoint, transport)
		transport.RegisterResponder(http.MethodGet, baseURL+"?shard=3",
			httpmock.NewStringResponder(http.StatusOK, `[]`))

		cp, err := client.getCheckpointWithShard(project, logstore, cg, 3)
		require.NoError(t, err)
		require.Nil(t, cp)
	})

	t.Run("mismatched_shard_id", func(t *testing.T) {
		transport := httpmock.NewMockTransport()
		client := newMockConsumerSLSClient(endpoint, transport)
		transport.RegisterResponder(http.MethodGet, baseURL+"?shard=0",
			httpmock.NewStringResponder(http.StatusOK, `[
				{"shard": 1, "checkpoint": "cp-1", "updateTime": 100, "consumer": "c1"}
			]`))

		cp, err := client.getCheckpointWithShard(project, logstore, cg, 0)
		require.NoError(t, err)
		require.Nil(t, cp)
	})

	t.Run("negative_shard_returns_error", func(t *testing.T) {
		transport := httpmock.NewMockTransport()
		client := newMockConsumerSLSClient(endpoint, transport)

		cp, err := client.getCheckpointWithShard(project, logstore, cg, -1)
		require.Error(t, err)
		require.Nil(t, cp)
		slsErr, ok := err.(*Error)
		require.True(t, ok)
		require.Equal(t, "ClientError", slsErr.Code)
		require.Contains(t, slsErr.Message, "shardID must be >= 0")
		require.Equal(t, 0, transport.GetTotalCallCount())
	})

	t.Run("invalid_json", func(t *testing.T) {
		transport := httpmock.NewMockTransport()
		client := newMockConsumerSLSClient(endpoint, transport)
		transport.RegisterResponder(http.MethodGet, baseURL+"?shard=0",
			httpmock.NewStringResponder(http.StatusOK, `{invalid`))

		cp, err := client.getCheckpointWithShard(project, logstore, cg, 0)
		require.Error(t, err)
		require.Nil(t, cp)
	})

	t.Run("consumer_group_not_exist", func(t *testing.T) {
		transport := httpmock.NewMockTransport()
		client := newMockConsumerSLSClient(endpoint, transport)
		transport.RegisterResponder(http.MethodGet, baseURL+"?shard=0",
			httpmock.NewStringResponder(http.StatusNotFound, `{"errorCode":"ConsumerGroupNotExist","errorMessage":"consumer group not exist"}`))

		cp, err := client.getCheckpointWithShard(project, logstore, cg, 0)
		require.Error(t, err)
		require.Nil(t, cp)
		slsErr, ok := err.(*Error)
		require.True(t, ok)
		require.Equal(t, int32(http.StatusNotFound), slsErr.HTTPCode)
		require.Equal(t, "ConsumerGroupNotExist", slsErr.Code)
	})
}

func TestGetCheckpointWithShardAuthV4(t *testing.T) {
	endpoint := "mock-test-endpoint.aliyuncs.com"
	project, logstore, cg := "test-project", "test-logstore", "test-cg"
	transport := httpmock.NewMockTransport()
	client := newMockConsumerSLSClient(endpoint, transport)
	client.SetAuthVersion(AuthV4)
	client.SetRegion("cn-hangzhou")

	exactURL := fmt.Sprintf("http://%s.%s/logstores/%s/consumergroups/%s?shard=0", project, endpoint, logstore, cg)
	transport.RegisterResponder(http.MethodGet, exactURL, func(req *http.Request) (*http.Response, error) {
		require.Equal(t, "shard=0", req.URL.RawQuery)
		authHeader := req.Header.Get(HTTPHeaderAuthorization)
		require.True(t, strings.HasPrefix(authHeader, authorizationAlgorithmV4+" "), "unexpected Authorization header: %s", authHeader)
		return httpmock.NewStringResponse(http.StatusOK, `[
			{"shard": 0, "checkpoint": "cp-v4", "updateTime": 1723094136866340, "consumer": "consumer-v4"}
		]`), nil
	})

	cp, err := client.getCheckpointWithShard(project, logstore, cg, 0)
	require.NoError(t, err)
	require.NotNil(t, cp)
	require.Equal(t, 0, cp.ShardID)
	require.Equal(t, "cp-v4", cp.CheckPoint)
}

func TestTokenAutoUpdateClientGetCheckpointWithShard(t *testing.T) {
	endpoint := "mock-test-endpoint.aliyuncs.com"
	project, logstore, cg := "test-project", "test-logstore", "test-cg"
	transport := httpmock.NewMockTransport()

	shutdown := make(chan struct{})
	defer close(shutdown)

	client, err := CreateTokenAutoUpdateClient(endpoint, func() (string, string, string, time.Time, error) {
		return "sts-id", "sts-secret", "sts-token", time.Now().Add(time.Hour), nil
	}, shutdown)
	require.NoError(t, err)
	defer client.Close()

	client.SetHTTPClient(&http.Client{Transport: transport})

	exactURL := fmt.Sprintf("http://%s.%s/logstores/%s/consumergroups/%s?shard=1", project, endpoint, logstore, cg)
	transport.RegisterResponder(http.MethodGet, exactURL, func(req *http.Request) (*http.Response, error) {
		require.Equal(t, "sts-token", req.Header.Get(HTTPHeaderAcsSecurityToken))
		return httpmock.NewStringResponse(http.StatusOK, `[
			{"shard": 1, "checkpoint": "cp-1", "updateTime": 1723094138355543, "consumer": "consumer-1"}
		]`), nil
	})

	cp, err := internal.GetCheckpointWithShard(client, project, logstore, cg, 1)
	require.NoError(t, err)
	require.NotNil(t, cp)
	require.Equal(t, 1, cp.ShardID)
	require.Equal(t, "cp-1", cp.CheckPoint)

	t.Run("client_bridge_and_unsupported_type", func(t *testing.T) {
		subTransport := httpmock.NewMockTransport()
		subTransport.RegisterResponder(http.MethodGet, exactURL,
			httpmock.NewStringResponder(http.StatusOK, `[
				{"shard": 1, "checkpoint": "cp-1", "updateTime": 1723094138355543, "consumer": "consumer-1"}
			]`))
		normalClient := newMockConsumerSLSClient(endpoint, subTransport)
		cp, err := internal.GetCheckpointWithShard(normalClient, project, logstore, cg, 1)
		require.NoError(t, err)
		require.NotNil(t, cp)
		require.Equal(t, "cp-1", cp.CheckPoint)

		badCP, err := internal.GetCheckpointWithShard("not-a-client", project, logstore, cg, 1)
		require.Error(t, err)
		require.Nil(t, badCP)
		slsErr, ok := err.(*Error)
		require.True(t, ok)
		require.Equal(t, "ClientError", slsErr.Code)
	})
}
