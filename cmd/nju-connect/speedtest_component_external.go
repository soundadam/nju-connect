package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
)

func externalSpeedtestHelperPath() string {
	return locateExternalSpeedtestHelper(
		runtime.GOOS,
		os.Getenv("NJU_CONNECT_LIBRESPEED_CLI"),
		defaultExternalSpeedtestPrefixes(runtime.GOOS),
		os.Executable,
		exec.LookPath,
	)
}

func defaultExternalSpeedtestPrefixes(goos string) []string {
	switch goos {
	case "windows":
		return nil
	case "darwin":
		return []string{"/opt/homebrew", "/usr/local"}
	default:
		return []string{"/home/linuxbrew/.linuxbrew", "/usr/local", "/usr"}
	}
}

func locateExternalSpeedtestHelper(
	goos string,
	configured string,
	prefixes []string,
	executableFn func() (string, error),
	lookPathFn func(string) (string, error),
) string {
	if configured != "" {
		if !filepath.IsAbs(configured) {
			return ""
		}
		if info, err := os.Lstat(configured); err == nil && info.Mode().IsRegular() {
			return configured
		}
		if resolved, err := filepath.EvalSymlinks(configured); err == nil && filepath.IsAbs(resolved) {
			if info, err := os.Lstat(resolved); err == nil && info.Mode().IsRegular() {
				return resolved
			}
		}
		return ""
	}

	helperBinary := "librespeed-cli-nju-connect"
	libexecBinary := "librespeed-cli"
	if goos == "windows" {
		helperBinary += ".exe"
		libexecBinary += ".exe"
	}

	var candidates []string
	if executableFn != nil {
		if executable, err := executableFn(); err == nil && executable != "" {
			exeDir := filepath.Dir(executable)
			candidates = append(candidates,
				filepath.Join(exeDir, helperBinary),
				filepath.Join(exeDir, libexecBinary),
			)
			if resolvedExe, err := filepath.EvalSymlinks(executable); err == nil && resolvedExe != executable {
				resolvedDir := filepath.Dir(resolvedExe)
				candidates = append(candidates,
					filepath.Join(resolvedDir, helperBinary),
					filepath.Join(resolvedDir, libexecBinary),
				)
			}
		}
	}

	for _, prefix := range prefixes {
		candidates = append(candidates,
			filepath.Join(prefix, "opt", "librespeed-cli-nju-connect", "libexec", libexecBinary),
			filepath.Join(prefix, "opt", "librespeed-cli-nju-connect", "bin", helperBinary),
			filepath.Join(prefix, "bin", helperBinary),
		)
	}

	for _, candidate := range candidates {
		if resolved, ok := validExternalSpeedtestCandidate(goos, candidate); ok {
			return resolved
		}
	}

	if lookPathFn != nil {
		if found, err := lookPathFn("librespeed-cli-nju-connect"); err == nil && found != "" {
			if abs, err := filepath.Abs(found); err == nil {
				if resolved, ok := validExternalSpeedtestCandidate(goos, abs); ok {
					return resolved
				}
			}
		}
	}
	return ""
}

func validExternalSpeedtestCandidate(goos, candidate string) (string, bool) {
	if candidate == "" || !filepath.IsAbs(candidate) {
		return "", false
	}
	if info, err := os.Lstat(candidate); err == nil && info.Mode().IsRegular() {
		if validExternalSpeedtestMode(goos, info) {
			return candidate, true
		}
	}
	resolved, err := filepath.EvalSymlinks(candidate)
	if err != nil || !filepath.IsAbs(resolved) {
		return "", false
	}
	info, err := os.Lstat(resolved)
	if err != nil || !info.Mode().IsRegular() || !validExternalSpeedtestMode(goos, info) {
		return "", false
	}
	return resolved, true
}

func validExternalSpeedtestMode(goos string, info os.FileInfo) bool {
	if goos == "windows" {
		return true
	}
	return info.Mode().Perm()&0o111 != 0 && info.Mode().Perm()&0o022 == 0
}
