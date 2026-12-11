package api

import (
	"context"
	"crypto/tls"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"

	"github.com/devnullvoid/pvetui/pkg/api/interfaces"
)

// Cache TTLs for different types of data.
const (
	ClusterDataTTL  = 1 * time.Hour
	NodeDataTTL     = 1 * time.Hour
	VMDataTTL       = 1 * time.Hour
	ResourceDataTTL = 1 * time.Hour
)

// Default API request timeout and retry configuration.
const (
	DefaultAPITimeout  = 30 * time.Second
	DefaultRetryCount  = 3
	DefaultMaxAttempts = DefaultRetryCount // Alias for clarity
)

// Client is a Proxmox API client with dependency injection for logging and caching.
type Client struct {
	httpClient  *HTTPClient
	authManager *AuthManager
	Cluster     *Cluster // Cached cluster state

	// Dependencies
	logger interfaces.Logger
	cache  interfaces.Cache

	// API settings
	baseURL string
	user    string
}

// Get makes a GET request to the Proxmox API with retry logic and timeout.
func (c *Client) Get(path string, result *map[string]interface{}) error {
	ctx, cancel := context.WithTimeout(context.Background(), DefaultAPITimeout)
	defer cancel()

	c.logger.Debug("API GET: %s", path)

	return c.httpClient.GetWithRetry(ctx, path, result, DefaultRetryCount)
}

// GetNoRetry makes a GET request to the Proxmox API without retry logic but with timeout.
func (c *Client) GetNoRetry(path string, result *map[string]interface{}) error {
	ctx, cancel := context.WithTimeout(context.Background(), DefaultAPITimeout)
	defer cancel()

	c.logger.Debug("API GET (no retry): %s", path)

	return c.httpClient.Get(ctx, path, result)
}

// Post makes a POST request to the Proxmox API with timeout.
func (c *Client) Post(path string, data interface{}) error {
	ctx, cancel := context.WithTimeout(context.Background(), DefaultAPITimeout)
	defer cancel()

	c.logger.Debug("API POST: %s", path)
	// Convert data to map[string]interface{} if it's not nil
	var postData interface{}

	if data != nil {
		var ok bool

		postData, ok = data.(map[string]interface{})
		if !ok {
			return fmt.Errorf("data must be of type map[string]interface{}")
		}
	}

	return c.httpClient.Post(ctx, path, postData, nil)
}

// PostWithResponse makes a POST request to the Proxmox API and returns the response with timeout.
func (c *Client) PostWithResponse(path string, data interface{}, result *map[string]interface{}) error {
	ctx, cancel := context.WithTimeout(context.Background(), DefaultAPITimeout)
	defer cancel()

	c.logger.Debug("API POST with response: %s", path)
	// Convert data to map[string]interface{} if it's not nil
	var postData interface{}

	if data != nil {
		var ok bool

		postData, ok = data.(map[string]interface{})
		if !ok {
			return fmt.Errorf("data must be of type map[string]interface{}")
		}
	}

	return c.httpClient.Post(ctx, path, postData, result)
}

// Delete makes a DELETE request to the Proxmox API with timeout.
func (c *Client) Delete(path string) error {
	ctx, cancel := context.WithTimeout(context.Background(), DefaultAPITimeout)
	defer cancel()

	c.logger.Debug("API DELETE: %s", path)

	return c.httpClient.Delete(ctx, path, nil)
}

// DeleteWithResponse makes a DELETE request to the Proxmox API and returns the response with timeout.
func (c *Client) DeleteWithResponse(path string, result *map[string]interface{}) error {
	ctx, cancel := context.WithTimeout(context.Background(), DefaultAPITimeout)
	defer cancel()

	c.logger.Debug("API DELETE with response: %s", path)

	return c.httpClient.Delete(ctx, path, result)
}

// IsUsingTokenAuth returns true if the client is using API token authentication.
func (c *Client) IsUsingTokenAuth() bool {
	// Check if the auth manager is using token authentication
	// Token auth users have a '!' in their username (e.g., "user@realm!tokenid")
	return c.authManager != nil && c.authManager.IsTokenAuth()
}

// GetBaseURL returns the base URL of the Proxmox API.
func (c *Client) GetBaseURL() string {
	return c.baseURL
}

// GetAuthToken returns the authentication token for API requests.
func (c *Client) GetAuthToken() string {
	if c.httpClient.apiToken != "" {
		return c.httpClient.apiToken
	}

	// For ticket-based authentication, get the current ticket
	if c.authManager != nil {
		ctx := context.Background()

		token, err := c.authManager.GetValidToken(ctx)
		if err == nil && token != nil {
			return fmt.Sprintf("PVEAuthCookie=%s", token.Ticket)
		}
	}

	return ""
}

// GetWithCache makes a GET request to the Proxmox API with caching.
func (c *Client) GetWithCache(path string, result *map[string]interface{}, ttl time.Duration) error {
	// Generate cache key based on API path
	cacheKey := fmt.Sprintf("proxmox_api_%s_%s", c.baseURL, path)
	cacheKey = strings.ReplaceAll(cacheKey, "/", "_")

	// Try to get from cache first
	var cachedData map[string]interface{}

	found, err := c.cache.Get(cacheKey, &cachedData)
	if err != nil {
		c.logger.Debug("Cache error for %s: %v", path, err)
	} else if found {
		c.logger.Debug("Cache hit for: %s", path)

		if result != nil {
			// Copy the cached data to the result
			*result = make(map[string]interface{}, len(cachedData))
			for k, v := range cachedData {
				(*result)[k] = v
			}

			return nil
		}
	}

	// Cache miss or error, make the API call
	c.logger.Debug("Cache miss for: %s", path)

	err = c.Get(path, result)
	if err != nil {
		return err
	}

	// Cache the result
	if result != nil && *result != nil {
		if err := c.cache.Set(cacheKey, *result, ttl); err != nil {
			c.logger.Debug("Failed to cache API result for %s: %v", path, err)
		} else {
			c.logger.Debug("Cached API result for %s with TTL %v", path, ttl)
		}
	}

	return nil
}

// GetWithRetry makes a GET request with retry logic and timeout.
func (c *Client) GetWithRetry(path string, result *map[string]interface{}, maxRetries int) error {
	ctx, cancel := context.WithTimeout(context.Background(), DefaultAPITimeout)
	defer cancel()

	c.logger.Debug("API GET with retry: %s", path)

	return c.httpClient.GetWithRetry(ctx, path, result, maxRetries)
}

// Version gets the Proxmox API version.
func (c *Client) Version(ctx context.Context) (float64, error) {
	var result map[string]interface{}

	err := c.httpClient.Get(ctx, "/version", &result)
	if err != nil {
		return 0, fmt.Errorf("failed to get version: %w", err)
	}

	data, ok := result["data"].(map[string]interface{})
	if !ok {
		return 0, fmt.Errorf("invalid version response format")
	}

	version, ok := data["version"].(string)
	if !ok {
		return 0, fmt.Errorf("version not found in response")
	}

	// Parse version string (e.g., "7.4" -> 7.4)
	var versionFloat float64
	if _, err := fmt.Sscanf(version, "%f", &versionFloat); err != nil {
		return 0, fmt.Errorf("failed to parse version: %w", err)
	}

	return versionFloat, nil
}

// GetVmList gets a list of VMs.
func (c *Client) GetVmList(ctx context.Context) ([]map[string]interface{}, error) {
	var result map[string]interface{}

	err := c.httpClient.Get(ctx, "/cluster/resources?type=vm", &result)
	if err != nil {
		return nil, fmt.Errorf("failed to get VM list: %w", err)
	}

	data, ok := result["data"].([]interface{})
	if !ok {
		return nil, fmt.Errorf("invalid VM list response format")
	}

	var vms []map[string]interface{}

	for _, item := range data {
		if vm, ok := item.(map[string]interface{}); ok {
			// Filter for VMs and containers only
			if resType, exists := vm["type"].(string); exists && (resType == VMTypeQemu || resType == VMTypeLXC) {
				vms = append(vms, vm)
			}
		}
	}

	return vms, nil
}

// ClearAPICache removes all API-related cached responses.
func (c *Client) ClearAPICache() {
	if err := c.cache.Clear(); err != nil {
		c.logger.Debug("Failed to clear API cache: %v", err)
	} else {
		c.logger.Debug("API cache cleared successfully")
	}
}

// ClearClusterCache selectively invalidates cluster-level cache entries
// instead of wiping the entire cache. This preserves node-level cached
// data (disks, updates) that rarely changes, avoiding unnecessary API
// round-trips during refresh.
func (c *Client) ClearClusterCache() {
	clusterPaths := []string{
		"/cluster/status",
		"/cluster/resources",
		"/cluster/tasks",
	}

	for _, path := range clusterPaths {
		cacheKey := fmt.Sprintf("proxmox_api_%s_%s", c.baseURL, path)
		cacheKey = strings.ReplaceAll(cacheKey, "/", "_")

		_ = c.cache.Delete(cacheKey)
	}

	c.logger.Debug("Cluster-level cache entries cleared selectively")
}

// ClearNodeCache selectively invalidates cache entries for a specific node.
// This is more efficient than clearing the entire cache when only one node's
// data needs to be refreshed.
func (c *Client) ClearNodeCache(nodeName string) {
	nodePaths := []string{
		fmt.Sprintf("/nodes/%s/status", nodeName),
		fmt.Sprintf("/nodes/%s/version", nodeName),
		fmt.Sprintf("/nodes/%s/config", nodeName),
		fmt.Sprintf("/nodes/%s/disks/list", nodeName),
		fmt.Sprintf("/nodes/%s/apt/update", nodeName),
	}

	for _, path := range nodePaths {
		cacheKey := fmt.Sprintf("proxmox_api_%s_%s", c.baseURL, path)
		cacheKey = strings.ReplaceAll(cacheKey, "/", "_")

		_ = c.cache.Delete(cacheKey)
	}

	c.logger.Debug("Cache entries cleared for node %s", nodeName)
}

// GetCache returns the cache instance used by this client.
// This is useful for sharing cache instances across multiple clients in group mode.
func (c *Client) GetCache() interfaces.Cache {
	return c.cache
}

// BaseHostname returns the hostname component of the configured API base URL.
// Falls back to the raw baseURL string if parsing fails.
func (c *Client) BaseHostname() string {
	u, err := url.Parse(c.baseURL)
	if err != nil {
		return c.baseURL
	}
	return u.Hostname()
}

// GetFreshClusterStatus retrieves cluster status bypassing cache completely.
// This includes VM enrichment with guest agent data for full accuracy.
func (c *Client) GetFreshClusterStatus() (*Cluster, error) {
	return c.getFreshClusterStatusInternal(true)
}

// GetLightClusterStatus retrieves fresh cluster status without VM enrichment.
// This is faster than GetFreshClusterStatus and suitable for periodic auto-refresh
// where guest agent data (IPs, filesystems) doesn't need to be refreshed every cycle.
func (c *Client) GetLightClusterStatus() (*Cluster, error) {
	return c.getFreshClusterStatusInternal(false)
}

// GetFastFreshClusterStatus retrieves fresh cluster status (cache-busting) and returns
// basic data immediately. VM enrichment runs in the background and the provided callback
// is called when enrichment completes (with any error that occurred).
// This gives the UI instant node/VM names while detailed guest agent data loads asynchronously.
func (c *Client) GetFastFreshClusterStatus(onEnrichmentComplete func(error)) (*Cluster, error) {
	// Clear cluster-level cache so we get truly fresh data
	c.ClearClusterCache()

	cluster := &Cluster{
		Nodes:          make([]*Node, 0),
		StorageManager: NewStorageManager(),
		lastUpdate:     time.Now(),
	}

	// 1. Get basic cluster status (node names, online/offline)
	if err := c.getClusterBasicStatus(cluster); err != nil {
		return nil, err
	}

	// 2. Get cluster resources fresh (TTL=0) — gives us node stats + VM names/status
	if err := c.processClusterResourcesWithCache(cluster, 0); err != nil {
		return nil, err
	}

	// 3. Calculate cluster-wide totals from the basic data
	c.calculateClusterTotals(cluster)

	c.Cluster = cluster

	// 4. Run VM enrichment in background — guest agent IPs, filesystems, configs
	go func() {
		c.logger.Debug("[FAST-FRESH] Starting background VM enrichment for %d nodes", len(cluster.Nodes))

		// Reset guestAgentChecked before enrichment (same as startup path)
		for _, node := range cluster.Nodes {
			if node.Online && node.VMs != nil {
				for _, vm := range node.VMs {
					vm.guestAgentChecked = false
				}
			}
		}

		var enrichErr error
		if err := c.EnrichVMs(cluster); err != nil {
			c.logger.Debug("[FAST-FRESH] Error enriching VM data: %v", err)
			enrichErr = err
		}

		// Retry QEMU VMs with missing guest agent data (same as startup path)
		time.Sleep(3 * time.Second)
		for _, node := range cluster.Nodes {
			if !node.Online || node.VMs == nil {
				continue
			}
			for _, vm := range node.VMs {
				if vm.Status == VMStatusRunning && vm.Type == VMTypeQemu && vm.AgentEnabled && (!vm.AgentRunning || len(vm.NetInterfaces) == 0) {
					if err := c.GetVmStatus(vm); err != nil {
						if strings.Contains(err.Error(), "guest agent is not running") {
							// Expected: agent not yet ready; not a reportable error.
							continue
						}
						// Unexpected retry error: aggregate into enrichErr so the caller
						// is aware that some VMs may have incomplete guest agent data.
						c.logger.Debug("[FAST-FRESH] Retry error for VM %d on %s: %v", vm.ID, node.Name, err)
						if enrichErr == nil {
							enrichErr = fmt.Errorf("guest agent retry: VM %d (%s): %w", vm.ID, node.Name, err)
						} else {
							enrichErr = fmt.Errorf("%w; VM %d (%s): %v", enrichErr, vm.ID, node.Name, err)
						}
					}
				}
			}
		}

		if onEnrichmentComplete != nil {
			onEnrichmentComplete(enrichErr)
		}
	}()

	return cluster, nil
}

// getFreshClusterStatusInternal is the shared implementation for cluster status retrieval.
// When enrichVMs is true, running VMs are enriched with guest agent data (slower but more complete).
func (c *Client) getFreshClusterStatusInternal(enrichVMs bool) (*Cluster, error) {
	// Selectively clear cluster-level cache entries rather than the entire cache.
	// Node-level data (disks, updates) is invalidated per-node during enrichment,
	// so clearing everything here wastes cached data that is still valid.
	c.ClearClusterCache()

	// Create a fresh cluster with minimal cache TTL for resources
	cluster := &Cluster{
		Nodes:          make([]*Node, 0),
		StorageManager: NewStorageManager(),
		lastUpdate:     time.Now(),
	}

	// 1. Get basic cluster status
	if err := c.getClusterBasicStatus(cluster); err != nil {
		return nil, err
	}

	// 2. Get cluster resources without cache (TTL = 0)
	if err := c.processClusterResourcesWithCache(cluster, 0); err != nil {
		return nil, err
	}

	// 3. Enrich VMs with detailed status information (skipped for light refresh)
	if enrichVMs {
		if err := c.EnrichVMs(cluster); err != nil {
			// Log error but continue
			c.logger.Debug("[CLUSTER] Error enriching VM data: %v", err)
		}
	}

	// 4. Calculate cluster-wide totals
	c.calculateClusterTotals(cluster)

	c.Cluster = cluster

	return cluster, nil
}

// RefreshNodeData refreshes data for a specific node by clearing its cache entries and fetching fresh data.
func (c *Client) RefreshNodeData(nodeName string) (*Node, error) {
	// Clear cache entries for this specific node
	nodeStatusPath := fmt.Sprintf("/nodes/%s/status", nodeName)
	nodeVersionPath := fmt.Sprintf("/nodes/%s/version", nodeName)
	nodeConfigPath := fmt.Sprintf("/nodes/%s/config", nodeName)

	// Generate cache keys and delete them
	statusCacheKey := fmt.Sprintf("proxmox_api_%s_%s", c.baseURL, nodeStatusPath)
	statusCacheKey = strings.ReplaceAll(statusCacheKey, "/", "_")

	versionCacheKey := fmt.Sprintf("proxmox_api_%s_%s", c.baseURL, nodeVersionPath)
	versionCacheKey = strings.ReplaceAll(versionCacheKey, "/", "_")

	configCacheKey := fmt.Sprintf("proxmox_api_%s_%s", c.baseURL, nodeConfigPath)
	configCacheKey = strings.ReplaceAll(configCacheKey, "/", "_")

	// Delete cache entries (ignore errors as they might not exist)
	_ = c.cache.Delete(statusCacheKey)
	_ = c.cache.Delete(versionCacheKey)
	_ = c.cache.Delete(configCacheKey)

	c.logger.Debug("Cleared cache for node %s", nodeName)

	// Get the current node to preserve certain data like VMs and online status
	var originalNode *Node

	if c.Cluster != nil {
		for _, node := range c.Cluster.Nodes {
			if node != nil && node.Name == nodeName {
				originalNode = node

				break
			}
		}
	}

	// Fetch node status, disks, and updates concurrently.
	// Disks and updates only need the node name and are independent of each other.
	var (
		freshNode *Node
		statusErr error
		disks     []NodeDisk
		updates   []NodeUpdate
		wg        sync.WaitGroup
	)

	wg.Add(3) //nolint:mnd // status + disks + updates

	go func() {
		defer wg.Done()

		freshNode, statusErr = c.GetNodeStatus(nodeName)
	}()

	go func() {
		defer wg.Done()

		if d, err := c.GetNodeDisks(nodeName); err == nil {
			disks = d
		}
	}()

	go func() {
		defer wg.Done()

		if u, err := c.GetNodeUpdates(nodeName); err == nil {
			updates = u
		}
	}()

	wg.Wait()

	if statusErr != nil {
		// If we can't reach the node, it's likely offline
		if originalNode != nil {
			originalNode.Online = false
		}

		return nil, fmt.Errorf("failed to refresh node %s: %w", nodeName, statusErr)
	}

	// If we successfully got node status, the node is online
	freshNode.Online = true

	// Preserve important data from original node if it exists
	if originalNode != nil {
		// Preserve IP address (comes from cluster status, not node status)
		if originalNode.IP != "" {
			freshNode.IP = originalNode.IP
		}

		// Preserve storage info
		if originalNode.Storage != nil {
			freshNode.Storage = originalNode.Storage
		}
	}

	// Apply concurrently-fetched disks and updates
	freshNode.Disks = disks
	freshNode.Updates = updates

	return freshNode, nil
}

// RefreshVMData refreshes data for a specific VM by clearing its cache entries and fetching fresh data
// The onEnrichmentComplete callback is called after VM data has been enriched with guest agent information.
func (c *Client) RefreshVMData(vm *VM, onEnrichmentComplete func(*VM)) (*VM, error) {
	// Clear cache entries for this specific VM
	statusPath := fmt.Sprintf("/nodes/%s/%s/%d/status/current", vm.Node, vm.Type, vm.ID)
	configPath := fmt.Sprintf("/nodes/%s/%s/%d/config", vm.Node, vm.Type, vm.ID)

	// Generate cache keys and delete them
	statusCacheKey := fmt.Sprintf("proxmox_api_%s_%s", c.baseURL, statusPath)
	statusCacheKey = strings.ReplaceAll(statusCacheKey, "/", "_")

	configCacheKey := fmt.Sprintf("proxmox_api_%s_%s", c.baseURL, configPath)
	configCacheKey = strings.ReplaceAll(configCacheKey, "/", "_")

	// Delete cache entries (ignore errors as they might not exist)
	_ = c.cache.Delete(statusCacheKey)
	_ = c.cache.Delete(configCacheKey)

	// Also clear guest agent related cache entries if it's a QEMU VM
	if vm.Type == VMTypeQemu {
		agentNetPath := fmt.Sprintf("/nodes/%s/qemu/%d/agent/network-get-interfaces", vm.Node, vm.ID)
		agentFsPath := fmt.Sprintf("/nodes/%s/qemu/%d/agent/get-fsinfo", vm.Node, vm.ID)

		agentNetCacheKey := fmt.Sprintf("proxmox_api_%s_%s", c.baseURL, agentNetPath)
		agentNetCacheKey = strings.ReplaceAll(agentNetCacheKey, "/", "_")

		agentFsCacheKey := fmt.Sprintf("proxmox_api_%s_%s", c.baseURL, agentFsPath)
		agentFsCacheKey = strings.ReplaceAll(agentFsCacheKey, "/", "_")

		_ = c.cache.Delete(agentNetCacheKey)
		_ = c.cache.Delete(agentFsCacheKey)
	} else if vm.Type == VMTypeLXC {
		// Clear LXC interfaces cache
		lxcInterfacesPath := fmt.Sprintf("/nodes/%s/lxc/%d/interfaces", vm.Node, vm.ID)
		lxcInterfacesCacheKey := fmt.Sprintf("proxmox_api_%s_%s", c.baseURL, lxcInterfacesPath)
		lxcInterfacesCacheKey = strings.ReplaceAll(lxcInterfacesCacheKey, "/", "_")

		_ = c.cache.Delete(lxcInterfacesCacheKey)
	}

	c.logger.Debug("Cleared cache for VM %s (%d) on node %s", vm.Name, vm.ID, vm.Node)

	// Store the original IP address to preserve it if needed
	originalIP := vm.IP

	// Fetch fresh VM data using GetDetailedVmInfo for basic information
	freshVM, err := c.GetDetailedVmInfo(vm.Node, vm.Type, vm.ID)
	if err != nil {
		return nil, fmt.Errorf("failed to get VM details: %w", err)
	}

	// Now enrich the VM with guest agent data just like the full refresh does
	// This is what was missing - we need to call GetVmStatus to get the enriched data
	if freshVM.Status == VMStatusRunning {
		// Store the current disk values from GetDetailedVmInfo to preserve them
		diskUsage := freshVM.Disk
		maxDiskUsage := freshVM.MaxDisk

		// Enrich with guest agent data (network interfaces, filesystems, etc.)
		if err := c.GetVmStatus(freshVM); err != nil {
			c.logger.Debug("Failed to enrich VM %s with guest agent data: %v", freshVM.Name, err)
			// Don't return error, just log it - basic VM data is still valid
		}

		// Restore disk usage values from GetDetailedVmInfo if they got overwritten or are zero
		if freshVM.Disk == 0 && diskUsage > 0 {
			freshVM.Disk = diskUsage
		}

		if freshVM.MaxDisk == 0 && maxDiskUsage > 0 {
			freshVM.MaxDisk = maxDiskUsage
		}
	}

	// Apply fallback only after enrichment had a chance to provide up-to-date runtime IPs.
	// This prevents preserving stale IPs during single-VM refreshes (notably for running LXC guests).
	applyIPFallback(freshVM, originalIP)

	// Call the callback after VM data has been enriched with guest agent information
	if onEnrichmentComplete != nil {
		onEnrichmentComplete(freshVM)
	}

	return freshVM, nil
}

func applyIPFallback(vm *VM, originalIP string) {
	if vm == nil {
		return
	}

	if vm.IP == "" && originalIP != "" {
		vm.IP = originalIP
	}
}

// NewClient creates a new Proxmox API client with dependency injection.
func NewClient(config interfaces.Config, options ...ClientOption) (*Client, error) {
	// Apply options
	opts := defaultOptions()
	for _, option := range options {
		option(opts)
	}

	// Validate input parameters
	if config.GetAddr() == "" {
		return nil, fmt.Errorf("proxmox address cannot be empty")
	}

	// Construct base URL - remove any API path suffix
	baseURL := strings.TrimRight(config.GetAddr(), "/")
	if !strings.HasPrefix(baseURL, "https://") && !strings.HasPrefix(baseURL, "http://") {
		baseURL = "https://" + baseURL
	}

	// Remove /api2/json suffix if present to get the server base URL
	serverBaseURL := strings.TrimSuffix(baseURL, "/api2/json")

	opts.Logger.Debug("Proxmox server URL: %s", serverBaseURL)
	opts.Logger.Debug("Proxmox API base URL: %s", serverBaseURL+"/api2/json")

	// Configure TLS
	tlsConfig := &tls.Config{InsecureSkipVerify: config.GetInsecure()}

	transport, ok := http.DefaultTransport.(*http.Transport)
	if !ok {
		return nil, fmt.Errorf("failed to get default transport")
	}

	transport = transport.Clone()
	transport.TLSClientConfig = tlsConfig

	// Create HTTP client
	httpClient := &http.Client{
		Transport: transport,
		Timeout:   30 * time.Second,
	}

	// Validate port presence
	if !strings.Contains(serverBaseURL, ":") {
		return nil, fmt.Errorf("missing port in address %s", serverBaseURL)
	}

	// Format credentials with realm
	userWithRealm := fmt.Sprintf("%s@%s", config.GetUser(), config.GetRealm())

	// Create HTTP client wrapper
	httpClientWrapper := NewHTTPClient(httpClient, serverBaseURL+"/api2/json", opts.Logger)

	// Create auth manager
	var authManager *AuthManager
	if config.IsUsingTokenAuth() {
		authManager = NewAuthManagerWithToken(httpClientWrapper, config.GetAPIToken(), opts.Logger)
	} else {
		authManager = NewAuthManagerWithPassword(httpClientWrapper, userWithRealm, config.GetPassword(), opts.Logger)
	}

	// Create client
	client := &Client{
		httpClient:  httpClientWrapper,
		authManager: authManager,
		logger:      opts.Logger,
		cache:       opts.Cache,
		baseURL:     serverBaseURL,
		user:        config.GetUser(),
	}

	// Set auth manager in HTTP client
	httpClientWrapper.SetAuthManager(authManager)

	// Test authentication
	if err := authManager.EnsureAuthenticated(); err != nil {
		return nil, fmt.Errorf("authentication failed: %w", err)
	}

	opts.Logger.Debug("Proxmox API client initialized successfully")

	return client, nil
}

// enrichNodeMissingDetails enriches a single node with details not available in cluster resources.
func (c *Client) enrichNodeMissingDetails(node *Node) error {
	// If the node is already marked as offline, skip detailed metrics
	if !node.Online {
		c.logger.Debug("[CLUSTER] Skipping detail enrichment for offline node: %s", node.Name)

		return nil
	}

	// Fetch status, disks, and updates concurrently.
	// All three only require the node name and are independent of each other.
	var (
		fullStatus *Node
		statusErr  error
		disks      []NodeDisk
		disksErr   error
		updates    []NodeUpdate
		updatesErr error
		wg         sync.WaitGroup
	)

	wg.Add(3) //nolint:mnd // status + disks + updates

	go func() {
		defer wg.Done()

		fullStatus, statusErr = c.GetNodeStatus(node.Name)
	}()

	go func() {
		defer wg.Done()

		disks, disksErr = c.GetNodeDisks(node.Name)
	}()

	go func() {
		defer wg.Done()

		updates, updatesErr = c.GetNodeUpdates(node.Name)
	}()

	wg.Wait()

	if statusErr != nil {
		// Mark node as offline if we can't reach it
		node.Online = false
		c.logger.Debug("[CLUSTER] Node %s appears to be offline or unreachable for detail enrichment: %v", node.Name, statusErr)

		// Return error for logging but don't make it critical
		return fmt.Errorf("node %s offline/unreachable for details: %w", node.Name, statusErr)
	}

	// Only update fields not available in cluster resources
	node.Version = fullStatus.Version
	node.KernelVersion = fullStatus.KernelVersion
	node.CPUInfo = fullStatus.CPUInfo
	node.LoadAvg = fullStatus.LoadAvg
	node.lastMetricsUpdate = time.Now()

	if disksErr == nil {
		node.Disks = disks
	} else {
		c.logger.Debug("Failed to fetch disks for node %s: %v", node.Name, disksErr)
	}

	if updatesErr == nil {
		node.Updates = updates
	} else {
		c.logger.Debug("Failed to fetch updates for node %s: %v", node.Name, updatesErr)
	}

	c.logger.Debug("[CLUSTER] Successfully enriched missing details for node: %s", node.Name)

	return nil
}
