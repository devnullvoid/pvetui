package api

import (
	"context"
	"fmt"
	"net/url"
	"strings"
	"time"
	// "github.com/devnullvoid/pvetui/pkg/config".
)

// Ensure config package is properly imported

// CPUInfo contains detailed CPU information from Proxmox node status.
type CPUInfo struct {
	Cores   int    `json:"cores"`
	Cpus    int    `json:"cpus"`
	Model   string `json:"model"`
	Sockets int    `json:"sockets"`
}

// NodeVitals is a lightweight cluster resource snapshot. Missing metrics are nil.
type NodeVitals struct {
	Name            string
	Online          bool
	CPUUsage        *float64
	MemoryFreeBytes *int64
}

// ListClusterNodeVitals reads node metrics without probing individual guests or nodes.
func (c *Client) ListClusterNodeVitals(ctx context.Context) ([]NodeVitals, error) {
	ctx, cancel := context.WithTimeout(ctx, DefaultAPITimeout)
	defer cancel()
	var response map[string]interface{}
	if err := c.httpClient.Get(ctx, "/cluster/resources?type=node", &response); err != nil {
		return nil, err
	}
	rows, ok := response["data"].([]interface{})
	if !ok {
		return nil, fmt.Errorf("invalid cluster node resources response")
	}
	nodes := make([]NodeVitals, 0, len(rows))
	for _, item := range rows {
		row, ok := item.(map[string]interface{})
		if !ok || getString(row, "type") != "node" || getString(row, "node") == "" {
			continue
		}
		node := NodeVitals{Name: getString(row, "node"), Online: getString(row, "status") == "online"}
		if node.Online {
			if cpu, ok := row["cpu"].(float64); ok && cpu >= 0 && isFiniteFloat(cpu) {
				node.CPUUsage = &cpu
			}
			used, usedOK := row["mem"].(float64)
			total, totalOK := row["maxmem"].(float64)
			if usedOK && totalOK && used >= 0 && total > 0 && isFiniteFloat(used) && isFiniteFloat(total) && total < 1<<63 {
				free := int64(max(0, total-used))
				node.MemoryFreeBytes = &free
			}
		}
		nodes = append(nodes, node)
	}
	return nodes, nil
}

// Node represents a Proxmox cluster node.
type Node struct {
	ID            string       `json:"id"`
	Name          string       `json:"name"`
	IP            string       `json:"ip"`
	CPUCount      float64      `json:"cpus"`
	CPUUsage      float64      `json:"cpu"`
	MemoryTotal   float64      `json:"memory_total"`
	MemoryUsed    float64      `json:"memory_used"`
	TotalStorage  int64        `json:"rootfs_total"`
	UsedStorage   int64        `json:"rootfs_used"`
	Uptime        int64        `json:"uptime"`
	Version       string       `json:"pveversion"`
	KernelVersion string       `json:"kversion"`
	Online        bool         `json:"-"`
	CGroupMode    int          `json:"cgroup_mode,omitempty"`
	Level         string       `json:"level,omitempty"`
	Storage       []*Storage   `json:"storage,omitempty"`
	VMs           []*VM        `json:"vms,omitempty"`
	CPUInfo       *CPUInfo     `json:"cpuinfo,omitempty"`
	LoadAvg       []string     `json:"loadavg,omitempty"`
	Disks         []NodeDisk   `json:"-"` // Not in API response, populated manually
	Updates       []NodeUpdate `json:"-"` // Not in API response, populated manually

	// Group cluster support
	// SourceProfile is the profile name this node came from in group cluster mode.
	// Empty for non-group mode. Used to track which Proxmox cluster a node belongs to
	// when viewing multiple clusters together.
	SourceProfile string `json:"source_profile,omitempty"`

	// For metrics tracking and concurrency
	// mu                sync.RWMutex `json:"-"`
	lastMetricsUpdate time.Time `json:"-"`
	// metricsTTL        time.Duration `json:"-"`
	// lastCPUUsage      float64       `json:"-"`
	// lastMemoryUsage   float64       `json:"-"`
	// lastLoadAvg       []string      `json:"-"`
}

// ListBasicNodes retrieves node names, IPs, and online state from
// /cluster/status without loading cluster resources or enriching guests.
func (c *Client) ListBasicNodes() ([]*Node, error) {
	var statusResp map[string]interface{}
	if err := c.GetWithCache("/cluster/status", &statusResp, ClusterDataTTL); err != nil {
		return nil, fmt.Errorf("failed to get cluster status: %w", err)
	}

	statusData, ok := statusResp["data"].([]interface{})
	if !ok {
		return nil, fmt.Errorf("invalid cluster status response format")
	}

	nodes := make([]*Node, 0)
	for _, item := range statusData {
		itemMap, ok := item.(map[string]interface{})
		if !ok || getString(itemMap, "type") != "node" {
			continue
		}

		nodeName := getString(itemMap, "name")
		nodes = append(nodes, &Node{
			ID:     nodeName,
			Name:   nodeName,
			IP:     getString(itemMap, "ip"),
			Online: getInt(itemMap, "online") == 1,
		})
	}

	return nodes, nil
}

// ListNodes retrieves nodes from cached cluster data.
func (c *Client) ListNodes() ([]Node, error) {
	if c.Cluster == nil {
		if _, err := c.GetClusterStatus(); err != nil {
			return nil, err
		}
	}

	nodes := make([]Node, 0, len(c.Cluster.Nodes))

	for _, clusterNode := range c.Cluster.Nodes {
		if clusterNode != nil {
			nodes = append(nodes, *clusterNode)
		}
	}

	return nodes, nil
}

// ListNodesContext lists node identities directly from the API without loading
// guest inventory. It honors caller cancellation and the default API timeout.
func (c *Client) ListNodesContext(ctx context.Context) ([]Node, error) {
	ctx, cancel := context.WithTimeout(ctx, DefaultAPITimeout)
	defer cancel()
	var result map[string]interface{}
	if err := c.httpClient.Get(ctx, "/nodes", &result); err != nil {
		return nil, err
	}
	rows, ok := result["data"].([]interface{})
	if !ok {
		return nil, fmt.Errorf("invalid node list response")
	}
	var nodes []Node
	for _, item := range rows {
		row, ok := item.(map[string]interface{})
		if !ok {
			continue
		}
		name := getString(row, "node")
		if name == "" {
			continue
		}
		nodes = append(nodes, Node{ID: name, Name: name, Online: getString(row, "status") == "online"})
	}
	return nodes, nil
}

// GetNodeStatus retrieves real-time status for a specific node.
func (c *Client) GetNodeStatus(nodeName string) (*Node, error) {
	var res map[string]interface{}

	if err := c.GetWithCache(fmt.Sprintf("/nodes/%s/status", nodeName), &res, NodeDataTTL); err != nil {
		return nil, fmt.Errorf("failed to get status for node %s: %w", nodeName, err)
	}

	// config.DebugLog("[DEBUG] Raw node status response: %+v", res) // Log raw API response

	data, ok := res["data"].(map[string]interface{})
	if !ok {
		return nil, fmt.Errorf("invalid status response format for node %s", nodeName)
	}

	// config.DebugLog("[DEBUG] Parsed node status data: %+v", data) // Log parsed data structure

	node := &Node{
		ID:            nodeName,
		Name:          nodeName,
		Online:        strings.EqualFold(getString(data, "status"), "online"),
		CPUUsage:      getFloat(data, "cpu"),
		KernelVersion: getString(data, "kversion"),
		Version:       getString(data, "pveversion"),
	}

	// Get CPU count from cpuinfo
	if cpuinfo, ok := data["cpuinfo"].(map[string]interface{}); ok {
		node.CPUCount = getFloat(cpuinfo, "cpus")
	}

	// Get memory stats
	if memory, ok := data["memory"].(map[string]interface{}); ok {
		node.MemoryTotal = getFloat(memory, "total") / 1073741824
		node.MemoryUsed = getFloat(memory, "used") / 1073741824
	}

	// Get storage stats (convert bytes to GB for consistency with cluster data)
	if rootfs, ok := data["rootfs"].(map[string]interface{}); ok {
		node.TotalStorage = int64(getFloat(rootfs, "total") / 1073741824)
		node.UsedStorage = int64(getFloat(rootfs, "used") / 1073741824)
	}

	// Get uptime
	node.Uptime = int64(getFloat(data, "uptime"))

	// Parse CPU info with safe type conversion
	if cpuinfoData, ok := data["cpuinfo"].(map[string]interface{}); ok {
		cpuInfo := &CPUInfo{}
		if cores, ok := cpuinfoData["cores"].(float64); ok {
			cpuInfo.Cores = int(cores)
		}

		if cpus, ok := cpuinfoData["cpus"].(float64); ok {
			cpuInfo.Cpus = int(cpus)
		}

		if model, ok := cpuinfoData["model"].(string); ok {
			cpuInfo.Model = model
		}

		if sockets, ok := cpuinfoData["sockets"].(float64); ok {
			cpuInfo.Sockets = int(sockets)
		}

		node.CPUInfo = cpuInfo
	}

	// Parse load averages with type conversion
	if loadavg, ok := data["loadavg"].([]interface{}); ok {
		node.LoadAvg = make([]string, 0, len(loadavg))

		for _, val := range loadavg {
			// Convert numeric values to strings if needed
			switch v := val.(type) {
			case string:
				node.LoadAvg = append(node.LoadAvg, v)
			case float64:
				node.LoadAvg = append(node.LoadAvg, fmt.Sprintf("%.2f", v))
			default:
				node.LoadAvg = append(node.LoadAvg, fmt.Sprintf("%v", v))
			}
		}
	}

	// Fallback to version endpoint if pveversion not in status
	if node.Version == "" {
		var versionRes map[string]interface{}

		if err := c.GetWithCache(fmt.Sprintf("/nodes/%s/version", nodeName), &versionRes, NodeDataTTL); err == nil {
			if versionData, ok := versionRes["data"].(map[string]interface{}); ok {
				node.Version = getString(versionData, "version")
			}
		}
	}

	return node, nil
}

// GetNodeConfig retrieves configuration for a given node with caching.
func (c *Client) GetNodeConfig(nodeName string) (map[string]interface{}, error) {
	var res map[string]interface{}
	if err := c.GetWithCache(fmt.Sprintf("/nodes/%s/config", nodeName), &res, NodeDataTTL); err != nil {
		return nil, fmt.Errorf("failed to get node config: %w", err)
	}

	data, ok := res["data"].(map[string]interface{})
	if !ok {
		return nil, fmt.Errorf("unexpected format for node config")
	}

	return data, nil
}

// GetNodeVNCShell creates a VNC shell connection for a node and returns connection details.
func (c *Client) GetNodeVNCShell(nodeName string) (*VNCProxyResponse, error) {
	c.logger.Info("Creating VNC shell for node: %s", nodeName)

	// Node VNC shells don't work with API token authentication
	if c.IsUsingTokenAuth() {
		c.logger.Error("VNC shell not supported with API token authentication for node: %s", nodeName)

		return nil, fmt.Errorf("node VNC shells are not supported with API token authentication, please use password authentication")
	}

	c.logger.Debug("Using password authentication for node VNC shell: %s", nodeName)

	var res map[string]interface{}

	path := fmt.Sprintf("/nodes/%s/vncshell", nodeName)

	c.logger.Debug("Node VNC shell API path: %s", path)

	// POST request with websocket=1 parameter for noVNC compatibility
	data := map[string]interface{}{
		"websocket": 1,
	}

	c.logger.Debug("Node VNC shell request data for %s: %+v", nodeName, data)

	if err := c.PostWithResponse(path, data, &res); err != nil {
		c.logger.Error("Failed to create VNC shell for node %s: %v", nodeName, err)

		return nil, fmt.Errorf("failed to create VNC shell: %w", err)
	}

	c.logger.Debug("Node VNC shell API response for %s: %+v", nodeName, res)

	responseData, ok := res["data"].(map[string]interface{})
	if !ok {
		c.logger.Error("Unexpected VNC shell response format for node %s", nodeName)

		return nil, fmt.Errorf("unexpected VNC shell response format")
	}

	response := &VNCProxyResponse{}

	if ticket, ok := responseData["ticket"].(string); ok {
		response.Ticket = ticket
		c.logger.Debug("VNC shell ticket obtained for node %s (length: %d)", nodeName, len(ticket))
	}

	if port, ok := responseData["port"].(string); ok {
		response.Port = port
		c.logger.Debug("VNC shell port for node %s: %s", nodeName, port)
	} else if portFloat, ok := responseData["port"].(float64); ok {
		response.Port = fmt.Sprintf("%.0f", portFloat)
		c.logger.Debug("VNC shell port for node %s (converted from float): %s", nodeName, response.Port)
	}

	if user, ok := responseData["user"].(string); ok {
		response.User = user
		c.logger.Debug("VNC shell user for node %s: %s", nodeName, user)
	}

	if cert, ok := responseData["cert"].(string); ok {
		response.Cert = cert
		c.logger.Debug("VNC shell certificate obtained for node %s (length: %d)", nodeName, len(cert))
	}

	c.logger.Info("VNC shell created successfully for node %s - Port: %s", nodeName, response.Port)

	return response, nil
}

// GetNodeVNCShellWithWebSocket creates a VNC shell connection for a node with WebSocket support and one-time password.
func (c *Client) GetNodeVNCShellWithWebSocket(nodeName string) (*VNCProxyResponse, error) {
	c.logger.Info("Creating VNC shell with WebSocket for node: %s", nodeName)

	// Node VNC shells don't work with API token authentication
	if c.IsUsingTokenAuth() {
		c.logger.Error("VNC shell with WebSocket not supported with API token authentication for node: %s", nodeName)

		return nil, fmt.Errorf("node VNC shells are not supported with API token authentication, please use password authentication")
	}

	c.logger.Debug("Using password authentication for node VNC shell with WebSocket: %s", nodeName)

	var res map[string]interface{}

	path := fmt.Sprintf("/nodes/%s/vncshell", nodeName)

	c.logger.Debug("Node VNC shell WebSocket API path: %s", path)

	// POST request with websocket=1 parameter for WebSocket compatibility
	// Note: Node VNC shells don't support generate-password parameter
	data := map[string]interface{}{
		"websocket": 1,
	}

	c.logger.Debug("Node VNC shell WebSocket request data for %s: %+v", nodeName, data)

	if err := c.PostWithResponse(path, data, &res); err != nil {
		c.logger.Error("Failed to create VNC shell with WebSocket for node %s: %v", nodeName, err)

		return nil, fmt.Errorf("failed to create VNC shell with WebSocket: %w", err)
	}

	c.logger.Debug("Node VNC shell WebSocket API response for %s: %+v", nodeName, res)

	responseData, ok := res["data"].(map[string]interface{})
	if !ok {
		c.logger.Error("Unexpected VNC shell WebSocket response format for node %s", nodeName)

		return nil, fmt.Errorf("unexpected VNC shell response format")
	}

	response := &VNCProxyResponse{}

	if ticket, ok := responseData["ticket"].(string); ok {
		response.Ticket = ticket
		c.logger.Debug("VNC shell WebSocket ticket obtained for node %s (length: %d)", nodeName, len(ticket))
	}

	if port, ok := responseData["port"].(string); ok {
		response.Port = port
		c.logger.Debug("VNC shell WebSocket port for node %s: %s", nodeName, port)
	} else if portFloat, ok := responseData["port"].(float64); ok {
		response.Port = fmt.Sprintf("%.0f", portFloat)
		c.logger.Debug("VNC shell WebSocket port for node %s (converted from float): %s", nodeName, response.Port)
	}

	if user, ok := responseData["user"].(string); ok {
		response.User = user
		c.logger.Debug("VNC shell WebSocket user for node %s: %s", nodeName, user)
	}

	if cert, ok := responseData["cert"].(string); ok {
		response.Cert = cert
		c.logger.Debug("VNC shell WebSocket certificate obtained for node %s (length: %d)", nodeName, len(cert))
	}

	if password, ok := responseData["password"].(string); ok {
		response.Password = password
		c.logger.Debug("VNC shell one-time password obtained for node %s (length: %d)", nodeName, len(password))
	} else {
		c.logger.Debug("No one-time password for node shell %s (expected behavior - will use ticket)", nodeName)
	}

	c.logger.Info("VNC shell with WebSocket created successfully for node %s - Port: %s, Has Password: %t",
		nodeName, response.Port, response.Password != "")

	return response, nil
}

// GenerateNodeVNCURL creates a noVNC shell URL for the given node.
func (c *Client) GenerateNodeVNCURL(nodeName string) (string, error) {
	c.logger.Info("Generating VNC shell URL for node: %s", nodeName)

	// Get VNC shell proxy details
	c.logger.Debug("Requesting VNC shell proxy for URL generation for node %s", nodeName)

	proxy, err := c.GetNodeVNCShell(nodeName)
	if err != nil {
		c.logger.Error("Failed to get VNC shell proxy for URL generation for node %s: %v", nodeName, err)

		return "", err
	}

	// Extract server details from base URL
	serverURL := strings.TrimSuffix(c.baseURL, "/api2/json")
	c.logger.Debug("Base server URL for node %s: %s", nodeName, serverURL)

	// URL encode the VNC ticket (critical for avoiding 401 errors)
	encodedTicket := url.QueryEscape(proxy.Ticket)
	c.logger.Debug("VNC shell ticket encoded for node %s (original length: %d, encoded length: %d)",
		nodeName, len(proxy.Ticket), len(encodedTicket))

	// Build the noVNC shell URL using the working format from the forum post
	// Format: https://server:8006/?console=shell&novnc=1&node=nodename&resize=off&cmd=&vncticket=encoded_ticket
	vncURL := fmt.Sprintf("%s/?console=shell&novnc=1&node=%s&resize=off&cmd=&vncticket=%s",
		serverURL, nodeName, encodedTicket)

	c.logger.Info("VNC shell URL generated successfully for node %s", nodeName)
	c.logger.Debug("VNC shell URL for node %s: %s", nodeName, vncURL)

	return vncURL, nil
}

// GetNodeStorages retrieves all storages available on a specific node.
func (c *Client) GetNodeStorages(nodeName string) ([]*Storage, error) {
	var res map[string]interface{}
	if err := c.GetWithCache(fmt.Sprintf("/nodes/%s/storage", nodeName), &res, NodeDataTTL); err != nil {
		return nil, fmt.Errorf("failed to get node storages: %w", err)
	}

	data, ok := res["data"].([]interface{})
	if !ok {
		return nil, fmt.Errorf("invalid storage response format")
	}

	var storages []*Storage
	for _, item := range data {
		if sData, ok := item.(map[string]interface{}); ok {
			// Skip storages not active on this node. Proxmox returns all cluster-
			// configured storages but marks inaccessible ones (e.g., local storage
			// belonging to a different cluster node) with active=0.
			if _, exists := sData["active"]; exists && !getBool(sData, "active") {
				continue
			}
			storage := &Storage{
				Name:       getString(sData, "storage"),
				Content:    getString(sData, "content"),
				Plugintype: getString(sData, "type"),
				Disk:       int64(getFloat(sData, "used")),
				MaxDisk:    int64(getFloat(sData, "total")),
				Node:       nodeName,
			}
			storages = append(storages, storage)
		}
	}
	return storages, nil
}
