package main

import (
	"encoding/json"
	"strings"

	"github.com/devnullvoid/pvetui/cmd/pvetui-ansible/internal/ansible"
	"github.com/devnullvoid/pvetui/internal/extensions"
)

func resolveDynamicInventory(decoder *json.Decoder, encoder *json.Encoder, snapshot *extensions.Inventory,
	settings inventorySettings, execute bool,
) (ansible.InventoryResult, error) {
	active, err := requestProfile(decoder, encoder, false)
	if err != nil {
		return ansible.InventoryResult{}, err
	}
	opts := dynamicOptions(snapshot, settings, active)
	if execute && canInheritAuthentication(opts, active, settings.Env) {
		auth, err := requestProfile(decoder, encoder, true)
		if err != nil {
			return ansible.InventoryResult{}, err
		}
		if canInheritAuthentication(opts, auth, settings.Env) {
			opts.Password, opts.TokenSecret = auth.Password, auth.TokenSecret
		}
	}
	return ansible.BuildCommunityProxmoxInventory(opts)
}

func requestProfile(decoder *json.Decoder, encoder *json.Encoder, credentials bool) (extensions.ProfileConnection, error) {
	var profile extensions.ProfileConnection
	if err := encoder.Encode(map[string]any{
		"type": "host_request", "id": "profile", "operation": extensions.ProfileConnectionOperation, "include_credentials": credentials,
	}); err != nil {
		return profile, err
	}
	err := readToolkitResponse(decoder, "profile", &profile)
	return profile, err
}

func dynamicOptions(snapshot *extensions.Inventory, settings inventorySettings, active extensions.ProfileConnection) ansible.CommunityProxmoxOptions {
	community := settings.CommunityProxmox
	defaults := inventoryDefaults(snapshot, settings)
	url := proxmoxURL(community.URL)
	if url == "" && settings.Env["PROXMOX_URL"] == "" {
		url = proxmoxURL(active.Address)
	}
	user := strings.TrimSpace(community.User)
	if user == "" && settings.Env["PROXMOX_USER"] == "" {
		user = proxmoxUser(active)
	}
	tokenID := strings.TrimSpace(community.TokenID)
	if tokenID == "" && settings.Env["PROXMOX_TOKEN_ID"] == "" && settings.Env["PROXMOX_PASSWORD"] == "" {
		tokenID = active.TokenID
	}
	validateCerts := !active.Insecure
	if community.ValidateCerts != nil {
		validateCerts = *community.ValidateCerts
	}
	return ansible.CommunityProxmoxOptions{
		URL: url, User: user, TokenID: tokenID, ValidateCerts: validateCerts,
		NodeSSHUser: defaults.NodeSSHUser, VMSSHUser: defaults.VMSSHUser, SSHPrivateKeyFile: defaults.SSHPrivateKeyFile,
		DefaultPassword: defaults.DefaultPassword, InventoryVars: defaults.InventoryVars,
		WantFacts: community.WantFacts, WantPostFilterFacts: community.WantPostFilterFacts,
		WantProxmoxNodesAnsibleHost: community.WantProxmoxNodesAnsibleHost, ExcludeNodes: community.ExcludeNodes,
		Filters: community.Filters, Compose: community.Compose, Groups: community.Groups, KeyedGroups: community.KeyedGroups,
	}
}

func canInheritAuthentication(opts ansible.CommunityProxmoxOptions, active extensions.ProfileConnection, env map[string]string) bool {
	url, user := proxmoxURL(active.Address), proxmoxUser(active)
	switch {
	case env["PROXMOX_PASSWORD"] != "" || env["PROXMOX_TOKEN_SECRET"] != "":
		return false
	case env["PROXMOX_URL"] != "" && proxmoxURL(env["PROXMOX_URL"]) != url:
		return false
	case env["PROXMOX_USER"] != "" && strings.TrimSpace(env["PROXMOX_USER"]) != user:
		return false
	case env["PROXMOX_TOKEN_ID"] != "" && strings.TrimSpace(env["PROXMOX_TOKEN_ID"]) != active.TokenID:
		return false
	default:
		return (opts.URL == "" || opts.URL == url) && (opts.User == "" || opts.User == user) &&
			(opts.TokenID == "" || opts.TokenID == active.TokenID)
	}
}

func proxmoxURL(value string) string {
	return strings.TrimSuffix(strings.TrimRight(strings.TrimSpace(value), "/"), "/api2/json")
}

func proxmoxUser(active extensions.ProfileConnection) string {
	user := strings.TrimSpace(active.User)
	if user == "" || strings.Contains(user, "@") {
		return user
	}
	realm := strings.TrimSpace(active.Realm)
	if realm == "" {
		realm = "pam"
	}
	return user + "@" + realm
}

func dynamicSecrets(inventory ansible.InventoryResult, settings inventorySettings) []string {
	return []string{
		inventory.Env["PROXMOX_PASSWORD"], inventory.Env["PROXMOX_TOKEN_SECRET"],
		settings.Env["PROXMOX_PASSWORD"], settings.Env["PROXMOX_TOKEN_SECRET"], strings.TrimSpace(settings.DefaultPassword),
	}
}
