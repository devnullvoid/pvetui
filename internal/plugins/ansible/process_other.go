//go:build !unix

package ansible

import "os/exec"

func configureProcessGroup(*exec.Cmd) {}
