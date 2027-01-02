package main

import (
	"encoding/json"
	"fmt"
	"sync"
	"sync/atomic"
	"time"

	"github.com/devnullvoid/pvetui/cmd/pvetui-community-scripts/internal/communityscripts"
)

type hostProtocolClient struct {
	decoder *json.Decoder
	encoder *json.Encoder
	nextID  atomic.Uint64
	mu      sync.Mutex
}

func (c *hostProtocolClient) request(operation string, fields map[string]any, result any) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	id := fmt.Sprintf("service-%d", c.nextID.Add(1))
	request := map[string]any{"type": "host_request", "id": id, "operation": operation}
	for key, value := range fields {
		request[key] = value
	}
	if err := c.encoder.Encode(request); err != nil {
		return fmt.Errorf("send %s request: %w", operation, err)
	}
	var reply struct {
		Type   string          `json:"type"`
		ID     string          `json:"id"`
		Error  string          `json:"error"`
		Result json.RawMessage `json:"result"`
	}
	if err := c.decoder.Decode(&reply); err != nil {
		return fmt.Errorf("decode %s response: %w", operation, err)
	}
	if reply.Type != "host_response" || reply.ID != id {
		return fmt.Errorf("unexpected response for %s", operation)
	}
	if reply.Error != "" {
		return fmt.Errorf("%s", reply.Error)
	}
	if result != nil {
		if err := json.Unmarshal(reply.Result, result); err != nil {
			return fmt.Errorf("decode %s result: %w", operation, err)
		}
	}
	return nil
}

type hostCache struct{ client *hostProtocolClient }

func (c hostCache) Get(key string, dest any) (bool, error) {
	var result struct {
		Found bool            `json:"found"`
		Value json.RawMessage `json:"value"`
	}
	if err := c.client.request("cache.get", map[string]any{"key": key}, &result); err != nil {
		return false, err
	}
	if !result.Found {
		return false, nil
	}
	if err := json.Unmarshal(result.Value, dest); err != nil {
		return false, fmt.Errorf("decode cached value: %w", err)
	}
	return true, nil
}

func (c hostCache) Set(key string, value any, ttl time.Duration) error {
	data, err := json.Marshal(value)
	if err != nil {
		return fmt.Errorf("encode cached value: %w", err)
	}
	return c.client.request("cache.set", map[string]any{
		"key": key, "value": json.RawMessage(data), "ttl_ms": ttl.Milliseconds(),
	}, nil)
}

func (c hostCache) Delete(key string) error {
	return c.client.request("cache.delete", map[string]any{"key": key}, nil)
}

func (c hostCache) Clear() error {
	return c.client.request("cache.clear", nil, nil)
}

func (c hostCache) Close() error { return nil }

type hostLogger struct{ client *hostProtocolClient }

func (l hostLogger) Debug(format string, args ...any) {
	_ = l.client.request("log.write", map[string]any{
		"level": "debug", "message": fmt.Sprintf(format, args...),
	}, nil)
}

func installHostServices(decoder *json.Decoder, encoder *json.Encoder) {
	client := &hostProtocolClient{decoder: decoder, encoder: encoder}
	communityscripts.SetHostServices(hostCache{client: client}, hostLogger{client: client})
}
