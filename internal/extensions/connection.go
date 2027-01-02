package extensions

import (
	"fmt"

	"github.com/devnullvoid/pvetui/internal/config"
)

// ProfileConnectionOperation projects the active Proxmox connection on request.
const ProfileConnectionOperation = "profile.connection"

// ProfileConnection describes the current connection. Credentials are sent only
// when an action requests them explicitly with this operation.
type ProfileConnection struct {
	Address     string `json:"address"`
	User        string `json:"user"`
	Realm       string `json:"realm"`
	TokenID     string `json:"token_id,omitempty"`
	Password    string `json:"password,omitempty"`
	TokenSecret string `json:"token_secret,omitempty"`
	Insecure    bool   `json:"insecure,omitempty"`
}

func profileConnection(cfg *config.Config, credentials bool) (ProfileConnection, error) {
	if cfg == nil || cfg.GetAddr() == "" {
		return ProfileConnection{}, fmt.Errorf("active Proxmox connection is unavailable")
	}
	result := ProfileConnection{
		Address: cfg.GetAddr(), User: cfg.GetUser(), Realm: cfg.GetRealm(), Insecure: cfg.GetInsecure(),
	}
	if tokenID := cfg.GetTokenID(); tokenID != "" && cfg.GetTokenSecret() != "" {
		result.TokenID = tokenID
		if credentials {
			result.TokenSecret = cfg.GetTokenSecret()
		}
	} else if credentials {
		result.Password = cfg.GetPassword()
	}
	return result, nil
}
