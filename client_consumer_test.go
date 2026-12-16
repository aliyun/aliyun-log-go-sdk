package sls

import (
	"fmt"
	"net/http"
	"strings"
	"testing"
	"time"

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

	t.Run("shard_0", func(t *testing.T) {
		transport := httpmock.NewMockTransport()
		client := newMockConsumerSLSClient(endpoint, transport)
		transport.RegisterResponder(http.MethodGet, baseURL+"?shard=0",
			httpmock.NewStringResponder(http.StatusOK, `[
				{"shard": 0, "checkpoint": "cp-0", "updateTime": 1723094136866340, "consumer": "consumer-0"}
			]`))

		list, err := client.GetCheckpointWithShard(project, logstore, cg, 0)
		require.NoError(t, err)
		require.Len(t, list, 1)
		require.Equal(t, &ConsumerGroupCheckPoint{
			ShardID:    0,
			CheckPoint: "cp-0",
			UpdateTime: 1723094136866340,
			Consumer:   "consumer-0",
		}, list[0])
	})

	t.Run("nonexistent_shard_empty_list", func(t *testing.T) {
		transport := httpmock.NewMockTransport()
		client := newMockConsumerSLSClient(endpoint, transport)
		transport.RegisterResponder(http.MethodGet, baseURL+"?shard=3",
			httpmock.NewStringResponder(http.StatusOK, `[]`))

		list, err := client.GetCheckpointWithShard(project, logstore, cg, 3)
		require.NoError(t, err)
		require.Empty(t, list)
	})

	t.Run("negative_shard_queries_all_shards", func(t *testing.T) {
		transport := httpmock.NewMockTransport()
		client := newMockConsumerSLSClient(endpoint, transport)
		transport.RegisterResponder(http.MethodGet, baseURL,
			httpmock.NewStringResponder(http.StatusOK, `[
				{"shard": 0, "checkpoint": "cp-0", "updateTime": 100, "consumer": "c0"},
				{"shard": 1, "checkpoint": "cp-1", "updateTime": 200, "consumer": "c1"}
			]`))

		list, err := client.GetCheckpointWithShard(project, logstore, cg, -1)
		require.NoError(t, err)
		require.Len(t, list, 2)
		require.Equal(t, 1, transport.GetCallCountInfo()["GET "+baseURL])
	})

	t.Run("invalid_json", func(t *testing.T) {
		transport := httpmock.NewMockTransport()
		client := newMockConsumerSLSClient(endpoint, transport)
		transport.RegisterResponder(http.MethodGet, baseURL+"?shard=0",
			httpmock.NewStringResponder(http.StatusOK, `{invalid`))

		list, err := client.GetCheckpointWithShard(project, logstore, cg, 0)
		require.Error(t, err)
		require.Nil(t, list)
	})

	t.Run("consumer_group_not_exist", func(t *testing.T) {
		transport := httpmock.NewMockTransport()
		client := newMockConsumerSLSClient(endpoint, transport)
		transport.RegisterResponder(http.MethodGet, baseURL+"?shard=0",
			httpmock.NewStringResponder(http.StatusNotFound, `{"errorCode":"ConsumerGroupNotExist","errorMessage":"consumer group not exist"}`))

		list, err := client.GetCheckpointWithShard(project, logstore, cg, 0)
		require.Error(t, err)
		require.Nil(t, list)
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

	list, err := client.GetCheckpointWithShard(project, logstore, cg, 0)
	require.NoError(t, err)
	require.Len(t, list, 1)
	require.Equal(t, "cp-v4", list[0].CheckPoint)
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

	list, err := client.GetCheckpointWithShard(project, logstore, cg, 1)
	require.NoError(t, err)
	require.Len(t, list, 1)
	require.Equal(t, 1, list[0].ShardID)
	require.Equal(t, "cp-1", list[0].CheckPoint)
}
