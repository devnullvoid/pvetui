package extensions

import "os"

// localToolEnv lets a tool find its binaries, home, temp files, locale and SSH agent.
func localToolEnv() []string {
	keys := []string{
		"PATH", "HOME", "USERPROFILE", "APPDATA", "LOCALAPPDATA", "SystemRoot", "PATHEXT",
		"TMPDIR", "TEMP", "TMP", "LANG", "LC_ALL", "TERM", "SSH_AUTH_SOCK",
		"XDG_CONFIG_HOME", "XDG_CACHE_HOME", "XDG_DATA_HOME",
	}
	env := make([]string, 0, len(keys))
	for _, key := range keys {
		if value, ok := os.LookupEnv(key); ok {
			env = append(env, key+"="+value)
		}
	}
	return env
}
