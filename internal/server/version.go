package server

import (
	"crypto/sha256"
	"encoding/hex"
	"io"
	"os"
	"runtime"
	"runtime/debug"
)

// buildVersion is set by release builds, including builds from source archives.
var buildVersion string

var buildLabel = resolveBuildLabel()

func resolveBuildLabel() string {
	revision := sourceVersion()
	digest, err := executableSHA256()
	if err != nil {
		return "unverified (" + revision + ")"
	}
	if revision == "" {
		return "sha256:" + digest
	}
	return revision + " · sha256:" + digest
}

func sourceVersion() string {
	if buildVersion != "" && buildVersion != "dev" {
		return buildVersion
	}
	info, ok := debug.ReadBuildInfo()
	if !ok {
		return ""
	}
	var revision string
	var modified bool
	for _, setting := range info.Settings {
		switch setting.Key {
		case "vcs.revision":
			revision = setting.Value
		case "vcs.modified":
			modified = setting.Value == "true"
		}
	}
	if revision != "" && modified {
		revision += "-dirty"
	}
	return revision
}

func executableSHA256() (string, error) {
	path := "/proc/self/exe" // On Linux this still identifies the running binary after an atomic replacement.
	if runtime.GOOS != "linux" {
		var err error
		path, err = os.Executable()
		if err != nil {
			return "", err
		}
	}
	file, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer file.Close()

	digest := sha256.New()
	if _, err := io.Copy(digest, file); err != nil {
		return "", err
	}
	return hex.EncodeToString(digest.Sum(nil)), nil
}
