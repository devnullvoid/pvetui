package communityscripts

import "strings"

// CanUpdateLXC checks the projected target type, state, and Community Scripts tag.
func CanUpdateLXC(id int, guestType, status, tags string, template bool) bool {
	if id <= 0 || guestType != "lxc" || status != "running" || template {
		return false
	}
	for _, tag := range strings.Split(tags, ";") {
		switch strings.TrimSpace(tag) {
		case "community-script", "community-scripts":
			return true
		}
	}
	return false
}

// LXCUpdateCommand checks for a terminal before invoking the container's updater.
const LXCUpdateCommand = `if ! test -t 0 || ! test -t 1; then echo "Community Scripts update requires an interactive terminal" >&2; exit 1; fi; exec /usr/bin/update`
