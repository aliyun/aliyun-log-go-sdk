package consumerLibrary

import (
	"net/http"
	"testing"

	sls "github.com/aliyun/aliyun-log-go-sdk"
	"github.com/aliyun/aliyun-log-go-sdk/internal/testutil"
	"github.com/aliyun/aliyun-log-go-sdk/internal/testutil/clienthelper"
	"github.com/go-kit/kit/log"
	"github.com/stretchr/testify/require"
)

func TestConsumerInitializeTaskStartTimeCursorError(t *testing.T) {
	transport := testutil.NewMockTransport()
	const store = "http://project." + clienthelper.MockEndpoint + "/logstores/store"
	testutil.RegisterJSON(t, transport, http.MethodGet, store+"/consumergroups/group", http.StatusOK,
		[]sls.ConsumerGroupCheckPoint{{ShardID: 0}})
	const cursorURL = store + "/shards/0?type=cursor&from=1700000000"
	testutil.RegisterError(t, transport, http.MethodGet, cursorURL, http.StatusBadRequest, "InvalidParameter", "invalid start time")

	client := &ConsumerClient{
		option: LogHubConfig{
			Project:         "project",
			Logstore:        "store",
			CursorPosition:  SPECIAL_TIMER_CURSOR,
			CursorStartTime: 1700000000,
		},
		consumerGroup: sls.ConsumerGroup{ConsumerGroupName: "group"},
		client:        clienthelper.NewMockedClient(transport),
		logger:        log.NewNopLogger(),
	}
	worker := newShardConsumerWorker(0, client, nil, nil, client.logger, nil)

	_, _, err := worker.consumerInitializeTask()
	require.ErrorContains(t, err, "invalid start time")

	testutil.RegisterJSON(t, transport, http.MethodGet, cursorURL, http.StatusOK, map[string]string{"cursor": "start"})
	cursor, _, err := worker.consumerInitializeTask()
	require.NoError(t, err)
	require.Equal(t, "start", cursor)
}
