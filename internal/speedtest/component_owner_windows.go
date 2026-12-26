//go:build windows

package speedtest

import (
	"errors"
	"fmt"
	"os"

	"github.com/soundadam/nju-connect/internal/owneronly"
)

func validateComponentOwner(path string, info os.FileInfo) error {
	if !owneronly.Owned(path, info) {
		return errors.New("campus speed-test component has the wrong owner")
	}
	if err := owneronly.Restricted(path, info, 0o700); err != nil {
		return errors.New("campus speed-test component has unsafe file properties")
	}
	return nil
}

func validateInstalledComponentFile(path string, info os.FileInfo) error {
	if !info.Mode().IsRegular() {
		return errors.New("campus speed-test component has unsafe file properties")
	}
	return validateComponentOwner(path, info)
}

func validateExternalComponentFile(_ string, info os.FileInfo) error {
	if !info.Mode().IsRegular() {
		return errors.New("external campus speed-test helper has unsafe file properties")
	}
	return nil
}

func validateAndProtectComponentDir(path string, info os.FileInfo) error {
	if !info.IsDir() {
		return errors.New("campus speed-test component directory is unsafe")
	}
	return validateComponentOwner(path, info)
}

func validateResultDir(path string, info os.FileInfo) error {
	if !info.IsDir() {
		return errors.New("speed-test result directory is unsafe")
	}
	if !owneronly.Owned(path, info) {
		return fmt.Errorf("validate speed-test result directory owner: %w", errors.New("campus speed-test component has the wrong owner"))
	}
	if err := owneronly.Restricted(path, info, 0o700); err != nil {
		return errors.New("speed-test result directory is unsafe")
	}
	return nil
}

func validateResultFile(path string, info os.FileInfo) error {
	if !info.Mode().IsRegular() {
		return errors.New("speed-test result file is unsafe")
	}
	if !owneronly.Owned(path, info) {
		return fmt.Errorf("validate speed-test result owner: %w", errors.New("campus speed-test component has the wrong owner"))
	}
	if err := owneronly.Restricted(path, info, 0o600); err != nil {
		return errors.New("speed-test result file is unsafe")
	}
	return nil
}

func syncDirectory(string) error { return nil }
