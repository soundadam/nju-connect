//go:build linux || darwin

package speedtest

import (
	"errors"
	"fmt"
	"os"
	"syscall"
)

func validateComponentOwner(_ string, info os.FileInfo) error {
	stat, ok := info.Sys().(*syscall.Stat_t)
	if !ok || stat.Uid != uint32(os.Geteuid()) {
		return errors.New("campus speed-test component has the wrong owner")
	}
	return nil
}

func validateInstalledComponentFile(path string, info os.FileInfo) error {
	if !info.Mode().IsRegular() || info.Mode().Perm()&0o111 == 0 || info.Mode().Perm()&0o077 != 0 {
		return errors.New("campus speed-test component has unsafe file properties")
	}
	return validateComponentOwner(path, info)
}

func validateExternalComponentFile(_ string, info os.FileInfo) error {
	if !info.Mode().IsRegular() || info.Mode().Perm()&0o111 == 0 || info.Mode().Perm()&0o022 != 0 {
		return errors.New("external campus speed-test helper has unsafe file properties")
	}
	return nil
}

func validateAndProtectComponentDir(path string, info os.FileInfo) error {
	if !info.IsDir() {
		return errors.New("campus speed-test component directory is unsafe")
	}
	if err := validateComponentOwner(path, info); err != nil {
		return err
	}
	if info.Mode().Perm()&0o077 != 0 {
		if err := os.Chmod(path, 0o700); err != nil {
			return errors.New("protect campus speed-test component directory")
		}
	}
	return nil
}

func validateResultDir(path string, info os.FileInfo) error {
	if !info.IsDir() || info.Mode().Perm()&0o077 != 0 {
		return errors.New("speed-test result directory is unsafe")
	}
	if err := validateComponentOwner(path, info); err != nil {
		return fmt.Errorf("validate speed-test result directory owner: %w", err)
	}
	return nil
}

func validateResultFile(path string, info os.FileInfo) error {
	if !info.Mode().IsRegular() || info.Mode().Perm()&0o077 != 0 {
		return errors.New("speed-test result file is unsafe")
	}
	if err := validateComponentOwner(path, info); err != nil {
		return fmt.Errorf("validate speed-test result owner: %w", err)
	}
	return nil
}

func syncDirectory(path string) error {
	directory, err := os.Open(path)
	if err != nil {
		return err
	}
	syncErr := directory.Sync()
	closeErr := directory.Close()
	if syncErr != nil {
		return syncErr
	}
	return closeErr
}
