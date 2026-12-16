package consumerLibrary

import (
	"fmt"
	"net/http"
	"sync/atomic"
	"testing"

	sls "github.com/aliyun/aliyun-log-go-sdk"
	"github.com/go-kit/kit/log"
	"github.com/jarcoal/httpmock"
	"github.com/stretchr/testify/require"
)

func newMockedConsumerClient(transport *httpmock.MockTransport) *ConsumerClient {
	option := LogHubConfig{
		Endpoint:          "mock-test-endpoint.aliyuncs.com",
		AccessKeyID:       "testAccessKeyId",
		AccessKeySecret:   "testAccessKeySecret",
		Project:           "test-project",
		Logstore:          "test-logstore",
		ConsumerGroupName: "test-cg",
		ConsumerName:      "consumer-1",
		CursorPosition:    BEGIN_CURSOR,
		HTTPClient:        &http.Client{Transport: transport},
	}
	return initConsumerClient(option, log.NewNopLogger())
}

func checkpointBaseURL(c *ConsumerClient) string {
	return fmt.Sprintf("http://%s.%s/logstores/%s/consumergroups/%s",
		c.option.Project, c.option.Endpoint, c.option.Logstore, c.consumerGroup.ConsumerGroupName)
}

func TestConsumerClientGetCheckPointSpecifiesShardID(t *testing.T) {
	transport := httpmock.NewMockTransport()
	cc := newMockedConsumerClient(transport)

	// Register only the ?shard=2 URL so any un-parameterized request fails.
	shard2URL := checkpointBaseURL(cc) + "?shard=2"
	transport.RegisterResponder(http.MethodGet, shard2URL,
		httpmock.NewStringResponder(http.StatusOK, `[
			{"shard": 2, "checkpoint": "cp-shard-2", "updateTime": 1723094136866340, "consumer": "consumer-1"}
		]`))

	cp, err := cc.getCheckPoint(2)
	require.NoError(t, err)
	require.Equal(t, "cp-shard-2", cp)
	require.Equal(t, 1, transport.GetCallCountInfo()["GET "+shard2URL])
}

func TestConsumerClientGetCheckPointEmptyCheckpoint(t *testing.T) {
	transport := httpmock.NewMockTransport()
	cc := newMockedConsumerClient(transport)
	shard0URL := checkpointBaseURL(cc) + "?shard=0"
	transport.RegisterResponder(http.MethodGet, shard0URL,
		httpmock.NewStringResponder(http.StatusOK, `[{"shard": 0, "checkpoint": "", "updateTime": 0, "consumer": ""}]`))

	cp, err := cc.getCheckPoint(0)
	require.NoError(t, err)
	require.Equal(t, "", cp)
	require.Equal(t, 1, transport.GetCallCountInfo()["GET "+shard0URL])
}

func TestConsumerClientGetCheckPointNotFoundReturnsError(t *testing.T) {
	t.Run("empty_list", func(t *testing.T) {
		transport := httpmock.NewMockTransport()
		cc := newMockedConsumerClient(transport)
		shard0URL := checkpointBaseURL(cc) + "?shard=0"
		transport.RegisterResponder(http.MethodGet, shard0URL,
			httpmock.NewStringResponder(http.StatusOK, `[]`))

		cp, err := cc.getCheckPoint(0)
		require.Error(t, err)
		require.Equal(t, "", cp)
		slsErr, ok := err.(*sls.Error)
		require.True(t, ok)
		require.Equal(t, "CheckpointNotExist", slsErr.Code)
		require.Equal(t, 3, transport.GetCallCountInfo()["GET "+shard0URL])
	})

	t.Run("mismatched_shard_id", func(t *testing.T) {
		transport := httpmock.NewMockTransport()
		cc := newMockedConsumerClient(transport)
		shard0URL := checkpointBaseURL(cc) + "?shard=0"
		transport.RegisterResponder(http.MethodGet, shard0URL,
			httpmock.NewStringResponder(http.StatusOK, `[{"shard": 1, "checkpoint": "cp-other", "updateTime": 100, "consumer": "c1"}]`))

		cp, err := cc.getCheckPoint(0)
		require.Error(t, err)
		require.Equal(t, "", cp)
		slsErr, ok := err.(*sls.Error)
		require.True(t, ok)
		require.Equal(t, "CheckpointNotExist", slsErr.Code)
		require.Equal(t, 3, transport.GetCallCountInfo()["GET "+shard0URL])
	})

	t.Run("empty_list_then_recovers", func(t *testing.T) {
		transport := httpmock.NewMockTransport()
		cc := newMockedConsumerClient(transport)
		shard0URL := checkpointBaseURL(cc) + "?shard=0"

		var attempts int32
		transport.RegisterResponder(http.MethodGet, shard0URL, func(req *http.Request) (*http.Response, error) {
			n := atomic.AddInt32(&attempts, 1)
			if n == 1 {
				return httpmock.NewStringResponse(http.StatusOK, `[]`), nil
			}
			return httpmock.NewStringResponse(http.StatusOK, `[
				{"shard": 0, "checkpoint": "cp-recovered", "updateTime": 1723094138355543, "consumer": "consumer-1"}
			]`), nil
		})

		cp, err := cc.getCheckPoint(0)
		require.NoError(t, err)
		require.Equal(t, "cp-recovered", cp)
		require.Equal(t, int32(2), atomic.LoadInt32(&attempts))
	})
}

func TestConsumerClientGetCheckPointRetry(t *testing.T) {
	transport := httpmock.NewMockTransport()
	cc := newMockedConsumerClient(transport)
	shard1URL := checkpointBaseURL(cc) + "?shard=1"

	var attempts int32
	transport.RegisterResponder(http.MethodGet, shard1URL, func(req *http.Request) (*http.Response, error) {
		n := atomic.AddInt32(&attempts, 1)
		if n == 1 {
			return httpmock.NewStringResponse(http.StatusBadRequest, `{"errorCode":"InternalError","errorMessage":"transient"}`), nil
		}
		return httpmock.NewStringResponse(http.StatusOK, `[
			{"shard": 1, "checkpoint": "cp-retry-ok", "updateTime": 1723094138355543, "consumer": "consumer-1"}
		]`), nil
	})

	cp, err := cc.getCheckPoint(1)
	require.NoError(t, err)
	require.Equal(t, "cp-retry-ok", cp)
	require.Equal(t, int32(2), atomic.LoadInt32(&attempts))
}

func TestShardConsumerWorkerInitQueriesCheckpointPerShard(t *testing.T) {
	transport := httpmock.NewMockTransport()
	cc := newMockedConsumerClient(transport)
	baseCGURL := checkpointBaseURL(cc)

	// Shard 0 has a persisted checkpoint, so GetCursor should NOT be called for shard 0.
	transport.RegisterResponder(http.MethodGet, baseCGURL+"?shard=0",
		httpmock.NewStringResponder(http.StatusOK, `[
			{"shard": 0, "checkpoint": "cp-0", "updateTime": 1723094136866340, "consumer": "consumer-1"}
		]`))

	// Shard 1 has an empty checkpoint, so it falls back to GetCursor(1, "begin").
	transport.RegisterResponder(http.MethodGet, baseCGURL+"?shard=1",
		httpmock.NewStringResponder(http.StatusOK, `[
			{"shard": 1, "checkpoint": "", "updateTime": 0, "consumer": ""}
		]`))
	cursor1URL := fmt.Sprintf("http://%s.%s/logstores/%s/shards/1?type=cursor&from=begin",
		cc.option.Project, cc.option.Endpoint, cc.option.Logstore)
	transport.RegisterResponder(http.MethodGet, cursor1URL,
		httpmock.NewStringResponder(http.StatusOK, `{"cursor":"begin-1"}`))

	// Shard 2 returns empty list [], so initialization returns CheckpointNotExist without calling GetCursor.
	transport.RegisterResponder(http.MethodGet, baseCGURL+"?shard=2",
		httpmock.NewStringResponder(http.StatusOK, `[]`))

	noopProcessor := ProcessFunc(func(shard int, lgList *sls.LogGroupList, tracker CheckPointTracker) (string, error) {
		return "", nil
	})

	worker0 := newShardConsumerWorker(0, cc, nil, noopProcessor, log.NewNopLogger(), newSimpleIoThrottler(1))
	begin0, end0, err := worker0.consumerInitializeTask()
	require.NoError(t, err)
	require.Equal(t, "cp-0", begin0)
	require.Equal(t, "", end0)
	require.Equal(t, "cp-0", worker0.consumerCheckPointTracker.GetCheckPoint())

	worker1 := newShardConsumerWorker(1, cc, nil, noopProcessor, log.NewNopLogger(), newSimpleIoThrottler(1))
	begin1, end1, err := worker1.consumerInitializeTask()
	require.NoError(t, err)
	require.Equal(t, "begin-1", begin1)
	require.Equal(t, "", end1)
	require.Equal(t, "", worker1.consumerCheckPointTracker.GetCheckPoint())

	worker2 := newShardConsumerWorker(2, cc, nil, noopProcessor, log.NewNopLogger(), newSimpleIoThrottler(1))
	begin2, end2, err := worker2.consumerInitializeTask()
	require.Error(t, err)
	require.Equal(t, "", begin2)
	require.Equal(t, "", end2)
	slsErr, ok := err.(*sls.Error)
	require.True(t, ok)
	require.Equal(t, "CheckpointNotExist", slsErr.Code)

	calls := transport.GetCallCountInfo()
	require.Equal(t, 1, calls["GET "+baseCGURL+"?shard=0"])
	require.Equal(t, 1, calls["GET "+baseCGURL+"?shard=1"])
	require.Equal(t, 3, calls["GET "+baseCGURL+"?shard=2"])
	require.Equal(t, 1, calls["GET "+cursor1URL])
}
