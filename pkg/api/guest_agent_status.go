package api

import (
	"context"
	"fmt"
)

// GuestAgentStatus reports the QEMU agent configuration and observed response.
// It uses read-only requests and returns "unknown" if configuration is unavailable.
func (c *Client) GuestAgentStatus(ctx context.Context, node string, id int, running bool) string {
	path := fmt.Sprintf("/nodes/%s/qemu/%d", node, id)
	var config map[string]interface{}
	if err := c.httpClient.GetWithRetry(ctx, path+"/config", &config, 1); err != nil {
		return "unknown"
	}
	data, ok := config["data"].(map[string]interface{})
	if !ok {
		return "unknown"
	}
	if !parseQEMUAgentEnabled(data["agent"]) {
		return "disabled"
	}
	if running {
		var response map[string]interface{}
		if err := c.httpClient.GetWithRetry(ctx, path+"/agent/network-get-interfaces", &response, 1); err == nil {
			data, _ := response["data"].(map[string]interface{})
			if _, ok := data["result"].([]interface{}); ok {
				return "running"
			}
		}
	}
	return "enabled"
}
