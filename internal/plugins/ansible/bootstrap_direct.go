package ansible

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"

	"github.com/devnullvoid/pvetui/internal/config"
)

var bootstrapUsername = regexp.MustCompile(`^[a-zA-Z_][a-zA-Z0-9_.-]*\$?$`)

// BuildDirectBootstrapScript renders the direct bootstrap shell workflow.
func BuildDirectBootstrapScript(cfg config.AnsibleBootstrapConfig, keyContent string, dryRun bool) (string, error) {
	if !bootstrapUsername.MatchString(strings.TrimSpace(cfg.Username)) || cfg.UID < 0 {
		return "", fmt.Errorf("invalid bootstrap username or UID")
	}
	if cfg.SetPassword {
		if strings.TrimSpace(cfg.Password) == "" || strings.ContainsAny(cfg.Password, "\x00\r\n") {
			return "", fmt.Errorf("bootstrap password must be a nonempty single line")
		}
		if dryRun {
			cfg.Password = "configured"
		}
	} else {
		cfg.Password = ""
	}
	return directBootstrapScript(cfg, keyContent, dryRun), nil
}

func quoteDirectArg(value string) string {
	return "'" + strings.ReplaceAll(value, "'", "'\\''") + "'"
}

func directBootstrapScript(cfg config.AnsibleBootstrapConfig, keyContent string, dryRun bool) string {
	userQuoted := quoteDirectArg(strings.TrimSpace(cfg.Username))
	uid := ""
	if cfg.UID > 0 {
		uid = strconv.Itoa(cfg.UID)
	}
	uidQuoted := quoteDirectArg(uid)
	shellQuoted := quoteDirectArg(strings.TrimSpace(cfg.Shell))
	passQuoted := quoteDirectArg(strings.TrimSpace(cfg.Password))
	keyQuoted := quoteDirectArg(strings.TrimSpace(keyContent))
	modeQuoted := quoteDirectArg(strings.TrimSpace(cfg.SudoersFileMode))

	return fmt.Sprintf(`#!/bin/sh
set -eu

BOOTSTRAP_USER=%s
BOOTSTRAP_UID=%s
BOOTSTRAP_SHELL=%s
BOOTSTRAP_PASS=%s
BOOTSTRAP_KEY=%s
SUDOERS_MODE=%s
DRY_RUN=%t
CREATE_HOME=%t
INSTALL_KEY=%t
SET_PASSWORD=%t
GRANT_SUDO=%t

changed=0
applied_create_user=0
applied_update_shell=0
applied_install_authorized_key=0
applied_set_password=0
applied_create_sudoers=0

if [ "$DRY_RUN" = "true" ]; then
  would_change=0

  if ! id -u "$BOOTSTRAP_USER" >/dev/null 2>&1; then
    echo "would_create_user=1"
    if [ -n "$BOOTSTRAP_UID" ]; then
      echo "plan_useradd=useradd -u $BOOTSTRAP_UID -s $BOOTSTRAP_SHELL $BOOTSTRAP_USER"
    else
      echo "plan_useradd=useradd -s $BOOTSTRAP_SHELL $BOOTSTRAP_USER"
    fi
    would_change=$((would_change+1))
  else
    echo "would_create_user=0"
    if [ -n "$BOOTSTRAP_UID" ]; then
      CURRENT_UID="$(id -u "$BOOTSTRAP_USER")"
      if [ "$CURRENT_UID" != "$BOOTSTRAP_UID" ]; then
        echo "would_update_uid=1"
        echo "plan_usermod=usermod -u $BOOTSTRAP_UID $BOOTSTRAP_USER"
        would_change=$((would_change+1))
      else
        echo "would_update_uid=0"
      fi
    fi
  fi

  if [ "$INSTALL_KEY" = "true" ] && [ -n "$BOOTSTRAP_KEY" ]; then
    if id -u "$BOOTSTRAP_USER" >/dev/null 2>&1; then
      HOME_DIR="$(getent passwd "$BOOTSTRAP_USER" | cut -d: -f6)"
      AUTH_KEYS="$HOME_DIR/.ssh/authorized_keys"
      if [ ! -f "$AUTH_KEYS" ] || ! grep -qxF "$BOOTSTRAP_KEY" "$AUTH_KEYS"; then
        echo "would_install_authorized_key=1"
        echo "plan_authorized_key=install key to $AUTH_KEYS"
        would_change=$((would_change+1))
      else
        echo "would_install_authorized_key=0"
      fi
    else
      echo "would_install_authorized_key=1"
      echo "plan_authorized_key=install key to /home/$BOOTSTRAP_USER/.ssh/authorized_keys"
      would_change=$((would_change+1))
    fi
  fi

  if [ "$SET_PASSWORD" = "true" ] && [ -n "$BOOTSTRAP_PASS" ]; then
    echo "would_set_password=1"
    echo "plan_set_password=chpasswd for $BOOTSTRAP_USER"
    would_change=$((would_change+1))
  fi

  if [ "$GRANT_SUDO" = "true" ]; then
    if [ ! -f "/etc/sudoers.d/$BOOTSTRAP_USER" ]; then
      echo "would_create_sudoers=1"
      echo "plan_create_sudoers=/etc/sudoers.d/$BOOTSTRAP_USER mode=$SUDOERS_MODE"
      would_change=$((would_change+1))
    else
      echo "would_create_sudoers=0"
    fi
  fi
  echo "would_change_total=$would_change"
  echo "changed=0"
  exit 0
fi

if ! id -u "$BOOTSTRAP_USER" >/dev/null 2>&1; then
  if [ "$CREATE_HOME" = "true" ]; then
    if [ -n "$BOOTSTRAP_UID" ]; then
      useradd -m -u "$BOOTSTRAP_UID" -s "$BOOTSTRAP_SHELL" "$BOOTSTRAP_USER"
    else
      useradd -m -s "$BOOTSTRAP_SHELL" "$BOOTSTRAP_USER"
    fi
  else
    if [ -n "$BOOTSTRAP_UID" ]; then
      useradd -M -u "$BOOTSTRAP_UID" -s "$BOOTSTRAP_SHELL" "$BOOTSTRAP_USER"
    else
      useradd -M -s "$BOOTSTRAP_SHELL" "$BOOTSTRAP_USER"
    fi
  fi
  changed=1
  applied_create_user=1
fi

applied_update_uid=0
if [ -n "$BOOTSTRAP_UID" ]; then
  CURRENT_UID="$(id -u "$BOOTSTRAP_USER")"
  if [ "$CURRENT_UID" != "$BOOTSTRAP_UID" ]; then
    usermod -u "$BOOTSTRAP_UID" "$BOOTSTRAP_USER"
    changed=1
    applied_update_uid=1
  fi
fi

# Update shell only if needed.
CURRENT_SHELL="$(getent passwd "$BOOTSTRAP_USER" | cut -d: -f7 || true)"
if [ "$CURRENT_SHELL" != "$BOOTSTRAP_SHELL" ]; then
  usermod -s "$BOOTSTRAP_SHELL" "$BOOTSTRAP_USER"
  changed=1
  applied_update_shell=1
fi
HOME_DIR="$(getent passwd "$BOOTSTRAP_USER" | cut -d: -f6)"

if [ "$INSTALL_KEY" = "true" ] && [ -n "$BOOTSTRAP_KEY" ]; then
  mkdir -p "$HOME_DIR/.ssh"
  chmod 700 "$HOME_DIR/.ssh"
  AUTH_KEYS="$HOME_DIR/.ssh/authorized_keys"
  touch "$AUTH_KEYS"
  chmod 600 "$AUTH_KEYS"
  if ! grep -qxF "$BOOTSTRAP_KEY" "$AUTH_KEYS"; then
    printf "%%s\n" "$BOOTSTRAP_KEY" >> "$AUTH_KEYS"
    changed=1
    applied_install_authorized_key=1
  fi
  chown -R "$BOOTSTRAP_USER:$BOOTSTRAP_USER" "$HOME_DIR/.ssh"
fi

if [ "$SET_PASSWORD" = "true" ] && [ -n "$BOOTSTRAP_PASS" ]; then
  printf "%%s:%%s\n" "$BOOTSTRAP_USER" "$BOOTSTRAP_PASS" | chpasswd
  changed=1
  applied_set_password=1
fi

if [ "$GRANT_SUDO" = "true" ]; then
  SUDOERS_FILE="/etc/sudoers.d/$BOOTSTRAP_USER"
  if [ ! -f "$SUDOERS_FILE" ]; then
    printf "%%s ALL=(ALL) NOPASSWD:ALL\n" "$BOOTSTRAP_USER" > "$SUDOERS_FILE"
    chmod "$SUDOERS_MODE" "$SUDOERS_FILE"
    if command -v visudo >/dev/null 2>&1; then
      visudo -cf "$SUDOERS_FILE"
    fi
    changed=1
    applied_create_sudoers=1
  fi
fi

echo "applied_create_user=$applied_create_user"
echo "applied_update_uid=$applied_update_uid"
echo "applied_update_shell=$applied_update_shell"
echo "applied_install_authorized_key=$applied_install_authorized_key"
echo "applied_set_password=$applied_set_password"
echo "applied_create_sudoers=$applied_create_sudoers"
echo "changed=$changed"
`, userQuoted, uidQuoted, shellQuoted, passQuoted, keyQuoted, modeQuoted, dryRun, cfg.CreateHome, cfg.InstallAuthorizedKey, cfg.SetPassword, cfg.GrantSudoNOPASSWD)
}
