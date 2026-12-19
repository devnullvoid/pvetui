package communityscripts

import (
	"github.com/devnullvoid/pvetui/internal/logger"
	core "github.com/devnullvoid/pvetui/internal/plugins/communityscripts"
	"github.com/devnullvoid/pvetui/internal/ui/utils"
	"github.com/devnullvoid/pvetui/pkg/api/interfaces"
)

const (
	GitHubRepo         = core.GitHubRepo
	GitHubAPIRepo      = core.GitHubAPIRepo
	RawGitHubRepo      = core.RawGitHubRepo
	RawGitHubDevRepo   = core.RawGitHubDevRepo
	ScriptListTTL      = core.ScriptListTTL
	ScriptListCacheKey = core.ScriptListCacheKey
)

type ScriptCategory = core.ScriptCategory
type Script = core.Script

func GetScriptCategories() []ScriptCategory {
	return core.GetScriptCategories()
}

func FetchScripts() ([]Script, error) {
	return core.FetchScripts()
}

func GetScriptsByCategory(category string) ([]Script, error) {
	return core.GetScriptsByCategory(category)
}

func InstallScript(user, nodeIP string, script Script, skipWait bool) (int, error) {
	exitCode, err := core.InstallScript(user, nodeIP, script)
	if !skipWait {
		utils.WaitForEnterToReturn(err, "Script installation completed successfully!", "Script installation failed")
	}

	return exitCode, err
}

func InstallScriptInLXC(user, nodeIP string, vmid int, script Script, skipWait bool) (int, error) {
	exitCode, err := core.InstallScriptInLXC(user, nodeIP, vmid, script)
	if !skipWait {
		utils.WaitForEnterToReturn(err, "Script installation completed successfully!", "Script installation failed")
	}

	return exitCode, err
}

func ValidateConnection(user, nodeIP string) error {
	return core.ValidateConnection(user, nodeIP)
}

func shellSingleQuote(s string) string {
	return core.ShellSingleQuote(s)
}

func wrapRemoteCommandWithBash(cmd string) string {
	return core.WrapRemoteCommandWithBash(cmd)
}

func rawRepoForScript(script Script) string {
	return core.RawRepoForScript(script)
}

func rawScriptURL(script Script) string {
	return core.RawScriptURL(script)
}

func buildInstallScriptCommand(scriptURL string) string {
	return core.BuildInstallScriptCommand(scriptURL)
}

func getScriptsLogger() interfaces.Logger {
	return logger.GetPackageLogger("scripts")
}
