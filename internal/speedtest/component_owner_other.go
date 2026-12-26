//go:build !linux && !darwin && !windows

package speedtest

import (
	"errors"
	"os"
)

var errSpeedtestComponentUnsupported = errors.New("campus speed-test components are not supported on this platform")

func validateComponentOwner(string, os.FileInfo) error {
	return errSpeedtestComponentUnsupported
}

func validateInstalledComponentFile(string, os.FileInfo) error {
	return errSpeedtestComponentUnsupported
}

func validateExternalComponentFile(string, os.FileInfo) error {
	return errSpeedtestComponentUnsupported
}

func validateAndProtectComponentDir(string, os.FileInfo) error {
	return errSpeedtestComponentUnsupported
}

func validateResultDir(string, os.FileInfo) error {
	return errSpeedtestComponentUnsupported
}

func validateResultFile(string, os.FileInfo) error {
	return errSpeedtestComponentUnsupported
}

func syncDirectory(string) error { return nil }
