package sls

import (
	"encoding/json"
	"fmt"
	"io/ioutil"
	"net/http"
	"net/http/httputil"
	"net/url"
	"strconv"

	"github.com/aliyun/aliyun-log-go-sdk/internal"
	"github.com/go-kit/kit/log/level"
)

// ConsumerGroup type define
type ConsumerGroup struct {
	ConsumerGroupName string `json:"consumerGroup"`
	Timeout           int    `json:"timeout"` // timeout seconds
	InOrder           bool   `json:"order"`
}

func (cg *ConsumerGroup) String() string {
	return fmt.Sprintf("[ConsumerGroupName: %s, Timeout: %d, InOrder: %t]", cg.ConsumerGroupName, cg.Timeout, cg.InOrder)
}

// ConsumerGroupCheckPoint type define
type ConsumerGroupCheckPoint struct {
	ShardID    int    `json:"shard"`
	CheckPoint string `json:"checkpoint"`
	UpdateTime int64  `json:"updateTime"`
	Consumer   string `json:"consumer"`
}

// CreateConsumerGroup ...
func (c *Client) CreateConsumerGroup(project, logstore string, cg ConsumerGroup) (err error) {
	h := map[string]string{
		"x-log-bodyrawsize": "0",
		"Content-Type":      "application/json",
	}

	body, err := json.Marshal(cg)
	if err != nil {
		return err
	}
	uri := fmt.Sprintf("/logstores/%v/consumergroups", logstore)
	_, err = c.request(project, "POST", uri, h, body)
	if err != nil {
		return NewClientError(err)
	}
	return nil
}

// UpdateConsumerGroup ...
func (c *Client) UpdateConsumerGroup(project, logstore string, cg ConsumerGroup) (err error) {
	h := map[string]string{
		"x-log-bodyrawsize": "0",
		"Content-Type":      "application/json",
	}

	updates := make(map[string]interface{})
	updates["order"] = cg.InOrder
	if cg.Timeout > 0 {
		updates["timeout"] = cg.Timeout
	}
	body, err := json.Marshal(updates)
	if err != nil {
		return err
	}
	uri := fmt.Sprintf("/logstores/%v/consumergroups/%v", logstore, cg.ConsumerGroupName)
	_, err = c.request(project, "PUT", uri, h, body)
	if err != nil {
		return NewClientError(err)
	}
	return nil
}

// DeleteConsumerGroup ...
func (c *Client) DeleteConsumerGroup(project, logstore string, cgName string) (err error) {
	h := map[string]string{
		"x-log-bodyrawsize": "0",
	}

	uri := fmt.Sprintf("/logstores/%v/consumergroups/%v", logstore, cgName)
	_, err = c.request(project, "DELETE", uri, h, nil)
	if err != nil {
		return NewClientError(err)
	}
	return nil
}

// ListConsumerGroup ...
func (c *Client) ListConsumerGroup(project, logstore string) (cgList []*ConsumerGroup, err error) {
	h := map[string]string{
		"x-log-bodyrawsize": "0",
	}

	uri := fmt.Sprintf("/logstores/%v/consumergroups", logstore)
	r, err := c.request(project, "GET", uri, h, nil)
	if err != nil {
		return nil, NewClientError(err)
	}
	defer r.Body.Close()
	buf, err := ioutil.ReadAll(r.Body)
	if err != nil {
		return nil, NewClientError(err)
	}

	if r.StatusCode != http.StatusOK {
		errMsg := &Error{}
		err = json.Unmarshal(buf, errMsg)
		if err != nil {
			err = fmt.Errorf("failed to split shards")
			if IsDebugLevelMatched(5) {
				dump, _ := httputil.DumpResponse(r, true)
				level.Error(Logger).Log("msg", string(dump))
			}
			return nil, NewClientError(err)
		}
		return nil, errMsg
	}

	type getConsumerGroup struct {
		ConsumerGroupName string `json:"name"`    // for getConsumerGroup, this is "name"
		Timeout           int    `json:"timeout"` // timeout seconds
		InOrder           bool   `json:"order"`
	}

	var cgListRaw []*getConsumerGroup

	err = json.Unmarshal(buf, &cgListRaw)
	for _, rawCg := range cgListRaw {
		cgList = append(cgList, &ConsumerGroup{
			ConsumerGroupName: rawCg.ConsumerGroupName,
			Timeout:           rawCg.Timeout,
			InOrder:           rawCg.InOrder,
		})
	}
	return
}

// HeartBeat ...
func (c *Client) HeartBeat(project, logstore string, cgName, consumer string, heartBeatShardIDs []int) (shardIDs []int, err error) {
	h := map[string]string{
		"x-log-bodyrawsize": "0",
		"Content-Type":      "application/json",
	}
	if heartBeatShardIDs == nil {
		heartBeatShardIDs = []int{}
	}
	body, err := json.Marshal(heartBeatShardIDs)
	if err != nil {
		return nil, NewClientError(err)
	}
	urlVal := url.Values{}
	urlVal.Add("type", "heartbeat")
	urlVal.Add("consumer", consumer)
	uri := fmt.Sprintf("/logstores/%v/consumergroups/%v?%v", logstore, cgName, urlVal.Encode())

	r, err := c.request(project, "POST", uri, h, body)
	if err != nil {
		return nil, NewClientError(err)
	}
	defer r.Body.Close()
	buf, err := ioutil.ReadAll(r.Body)
	if err != nil {
		return nil, readResponseError(err)
	}
	var shards []int
	err = json.Unmarshal(buf, &shards)
	if err != nil {
		return nil, invalidJsonRespError(string(buf), r.Header, r.StatusCode)
	}
	shardIDs = append(shardIDs, shards...)
	return shardIDs, nil
}

// UpdateCheckpoint ...
func (c *Client) UpdateCheckpoint(project, logstore string, cgName string, consumer string, shardID int, checkpoint string, forceSuccess bool) (err error) {
	h := map[string]string{
		"x-log-bodyrawsize": "0",
		"Content-Type":      "application/json",
	}
	b := map[string]interface{}{
		"shard":      shardID,
		"checkpoint": checkpoint,
	}
	body, err := json.Marshal(b)
	if err != nil {
		return NewClientError(err)
	}
	urlVal := url.Values{}
	urlVal.Add("type", "checkpoint")
	urlVal.Add("consumer", consumer)
	if forceSuccess {
		urlVal.Add("forceSuccess", "true")
	} else {
		urlVal.Add("forceSuccess", "false")
	}
	// fmt.Println(urlVal.Encode())
	uri := fmt.Sprintf("/logstores/%v/consumergroups/%v?%v", logstore, cgName, urlVal.Encode())
	_, err = c.request(project, "POST", uri, h, body)
	if err != nil {
		return NewClientError(err)
	}
	return nil
}

func init() {
	internal.RegisterGetCheckpointWithShard(func(client interface{}, project, logstore, cgName string, shardID int) (*internal.ShardCheckpoint, error) {
		var (
			cp  *ConsumerGroupCheckPoint
			err error
		)
		switch c := client.(type) {
		case *Client:
			cp, err = c.getCheckpointWithShard(project, logstore, cgName, shardID)
		case *TokenAutoUpdateClient:
			cp, err = c.getCheckpointWithShard(project, logstore, cgName, shardID)
		default:
			return nil, NewClientError(fmt.Errorf("unsupported client type %T for shard checkpoint query", client))
		}
		if err != nil || cp == nil {
			return nil, err
		}
		return &internal.ShardCheckpoint{
			ShardID:    cp.ShardID,
			CheckPoint: cp.CheckPoint,
			UpdateTime: cp.UpdateTime,
			Consumer:   cp.Consumer,
		}, nil
	})
}

// GetCheckpoint ...
func (c *Client) GetCheckpoint(project, logstore string, cgName string) (checkPointList []*ConsumerGroupCheckPoint, err error) {
	return c.getCheckpoint(project, logstore, cgName, -1)
}

// getCheckpointWithShard gets the checkpoint for a specific shard in a consumer group.
// shardID must be >= 0.
// Returns (nil, nil) if no checkpoint entry exists for the specified shard.
// Returns a non-nil *ConsumerGroupCheckPoint with an empty CheckPoint field if the shard
// exists in the consumer group but has not committed a checkpoint yet.
func (c *Client) getCheckpointWithShard(project, logstore string, cgName string, shardID int) (checkPoint *ConsumerGroupCheckPoint, err error) {
	if shardID < 0 {
		return nil, NewClientError(fmt.Errorf("shardID must be >= 0, got %d", shardID))
	}
	checkPointList, err := c.getCheckpoint(project, logstore, cgName, shardID)
	if err != nil {
		return nil, err
	}
	for _, cp := range checkPointList {
		if cp != nil && cp.ShardID == shardID {
			return cp, nil
		}
	}
	return nil, nil
}

func (c *TokenAutoUpdateClient) getCheckpointWithShard(project, logstore string, cgName string, shardID int) (checkPoint *ConsumerGroupCheckPoint, err error) {
	client, ok := c.logClient.(*Client)
	if !ok {
		return nil, NewClientError(fmt.Errorf("unsupported underlying client type %T for shard checkpoint query", c.logClient))
	}
	for i := 0; i < c.maxTryTimes; i++ {
		checkPoint, err = client.getCheckpointWithShard(project, logstore, cgName, shardID)
		if !c.processError(err) {
			return
		}
	}
	return
}

func (c *Client) getCheckpoint(project, logstore string, cgName string, shardID int) (checkPointList []*ConsumerGroupCheckPoint, err error) {
	h := map[string]string{
		"x-log-bodyrawsize": "0",
	}
	uri := fmt.Sprintf("/logstores/%v/consumergroups/%v", logstore, cgName)
	if shardID >= 0 {
		urlVal := url.Values{}
		urlVal.Add("shard", strconv.Itoa(shardID))
		uri = fmt.Sprintf("%s?%s", uri, urlVal.Encode())
	}
	r, err := c.request(project, "GET", uri, h, nil)
	if err != nil {
		return nil, NewClientError(err)
	}
	defer r.Body.Close()
	buf, err := ioutil.ReadAll(r.Body)
	if err != nil {
		return nil, readResponseError(err)
	}
	err = json.Unmarshal(buf, &checkPointList)
	if err != nil {
		return nil, err
	}
	return checkPointList, nil
}
