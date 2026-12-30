package ansible

import (
	"fmt"
	"os"
	"strconv"
	"strings"

	"github.com/devnullvoid/pvetui/internal/config"
	"github.com/devnullvoid/pvetui/pkg/api"
)

// BuildBootstrapPlaybook renders the managed access-bootstrap tasks.
func BuildBootstrapPlaybook(cfg config.AnsibleBootstrapConfig) (string, error) {
	username := strings.TrimSpace(cfg.Username)
	if username == "" {
		return "", fmt.Errorf("bootstrap username is required")
	}
	if cfg.UID < 0 {
		return "", fmt.Errorf("bootstrap uid must be a positive integer or omitted")
	}

	keyContent, err := BootstrapPublicKey(cfg)
	if err != nil {
		return "", err
	}

	password := ""
	if cfg.SetPassword {
		password = strings.TrimSpace(cfg.Password)
		if password == "" {
			return "", fmt.Errorf("password is required when set_password is enabled")
		}
	}

	quotedKey := strconv.Quote(keyContent)
	quotedPassword := strconv.Quote(password)
	quotedUsername := strconv.Quote(username)
	uid := ""
	if cfg.UID > 0 {
		uid = strconv.Itoa(cfg.UID)
	}
	quotedUID := strconv.Quote(uid)
	quotedShell := strconv.Quote(strings.TrimSpace(cfg.Shell))
	quotedMode := strconv.Quote(strings.TrimSpace(cfg.SudoersFileMode))

	playbook := fmt.Sprintf(`---
- name: pvetui bootstrap ansible access
  hosts: all
  gather_facts: false
  become: true
  any_errors_fatal: %t
  vars:
    bootstrap_username: %s
    bootstrap_uid: %s
    bootstrap_shell: %s
    bootstrap_create_home: %t
    bootstrap_install_authorized_key: %t
    bootstrap_authorized_key: %s
    bootstrap_set_password: %t
    bootstrap_password: %s
    bootstrap_grant_sudo_nopasswd: %t
    bootstrap_sudoers_file_mode: %s
    bootstrap_sudoers_path: "/etc/sudoers.d/{{ bootstrap_username }}"

  tasks:
    - name: Ensure bootstrap user exists
      ansible.builtin.user:
        name: "{{ bootstrap_username }}"
        uid: "{{ bootstrap_uid if bootstrap_uid | length > 0 else omit }}"
        shell: "{{ bootstrap_shell }}"
        create_home: "{{ bootstrap_create_home }}"
        state: present

    - name: Check whether the account exists during dry run
      ansible.builtin.getent:
        database: passwd
        key: "{{ bootstrap_username }}"
        fail_key: false
      when:
        - ansible_check_mode
        - bootstrap_install_authorized_key

    - name: Ensure ~/.ssh exists for bootstrap user
      ansible.builtin.file:
        path: "/home/{{ bootstrap_username }}/.ssh"
        state: directory
        owner: "{{ bootstrap_username }}"
        group: "{{ bootstrap_username }}"
        mode: "0700"
      when:
        - bootstrap_install_authorized_key
        - not ansible_check_mode or (ansible_facts.getent_passwd | default({})).get(bootstrap_username) is not none

    - name: Install authorized key for bootstrap user
      ansible.posix.authorized_key:
        user: "{{ bootstrap_username }}"
        key: "{{ bootstrap_authorized_key }}"
        state: present
      when:
        - bootstrap_install_authorized_key
        - bootstrap_authorized_key | length > 0
        - not ansible_check_mode or (ansible_facts.getent_passwd | default({})).get(bootstrap_username) is not none

    - name: Set bootstrap user password
      no_log: true
      ansible.builtin.user:
        name: "{{ bootstrap_username }}"
        password: "{{ bootstrap_password | password_hash('sha512', bootstrap_username) }}"
        update_password: always
      when:
        - bootstrap_set_password
        - bootstrap_password | length > 0

    - name: Check if bootstrap sudoers file exists
      ansible.builtin.stat:
        path: "{{ bootstrap_sudoers_path }}"
      register: bootstrap_sudoers_stat
      when: bootstrap_grant_sudo_nopasswd

    - name: Create bootstrap sudoers file if absent
      ansible.builtin.copy:
        dest: "{{ bootstrap_sudoers_path }}"
        content: "{{ bootstrap_username }} ALL=(ALL) NOPASSWD:ALL\n"
        owner: root
        group: root
        mode: "{{ bootstrap_sudoers_file_mode }}"
        validate: "/usr/sbin/visudo -cf %%s"
        force: false
      when:
        - bootstrap_grant_sudo_nopasswd
        - not bootstrap_sudoers_stat.stat.exists
`, cfg.FailFast, quotedUsername, quotedUID, quotedShell, cfg.CreateHome, cfg.InstallAuthorizedKey, quotedKey, cfg.SetPassword, quotedPassword, cfg.GrantSudoNOPASSWD, quotedMode)

	return playbook, nil
}

// BootstrapPublicKey reads the configured public key when installation is enabled.
func BootstrapPublicKey(cfg config.AnsibleBootstrapConfig) (string, error) {
	var keyContent string
	if cfg.InstallAuthorizedKey {
		keyPath := strings.TrimSpace(cfg.SSHPublicKeyFile)
		if keyPath == "" {
			return "", fmt.Errorf("ssh public key file is required when install_authorized_key is enabled")
		}
		// #nosec G304 -- path is a local, user-configured key file for bootstrap.
		data, err := os.ReadFile(keyPath)
		if err != nil {
			return "", fmt.Errorf("read ssh public key file: %w", err)
		}
		keyContent = strings.TrimSpace(string(data))
		if keyContent == "" {
			return "", fmt.Errorf("ssh public key file is empty")
		}
	}

	return keyContent, nil
}

// StageBootstrapPlaybook stores the generated playbook in a private temporary file.
func StageBootstrapPlaybook(content string) (path string, cleanup func(), err error) {
	tmpFile, err := os.CreateTemp("", "pvetui-ansible-bootstrap-*.yml")
	if err != nil {
		return "", nil, err
	}

	defer func() {
		if err != nil {
			_ = tmpFile.Close()
			// #nosec G703 -- temp path is created by os.CreateTemp.
			_ = os.Remove(tmpFile.Name())
		}
	}()

	if _, err = tmpFile.WriteString(content); err != nil {
		return "", nil, err
	}
	if err = tmpFile.Close(); err != nil {
		return "", nil, err
	}
	// #nosec G703 -- temp path is created by os.CreateTemp.
	if err = os.Chmod(tmpFile.Name(), 0o600); err != nil {
		return "", nil, err
	}

	cleanup = func() {
		// #nosec G703 -- temp path is created by os.CreateTemp.
		_ = os.Remove(tmpFile.Name())
	}

	return tmpFile.Name(), cleanup, nil
}

// IsWindowsGuest reports whether the inventory identifies a QEMU guest as Windows.
func IsWindowsGuest(guestType, osType, name string) bool {
	guestType = strings.ToLower(strings.TrimSpace(guestType))
	if guestType != strings.ToLower(api.VMTypeQemu) {
		return false
	}

	osType = strings.ToLower(strings.TrimSpace(osType))
	if strings.HasPrefix(osType, "win") || strings.Contains(osType, "windows") {
		return true
	}

	name = strings.ToLower(strings.TrimSpace(name))

	// Conservative heuristic: "win" token patterns commonly seen in Windows guest names.
	return strings.Contains(name, "windows") ||
		strings.Contains(name, "win2k") ||
		strings.Contains(name, "win11") ||
		strings.Contains(name, "win10")
}
