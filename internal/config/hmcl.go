package config

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
)

// ImportHMCL reads HMCL's per-instance game settings and preserves any
// Bridge-specific connection settings in the existing profile.
func ImportHMCL(existing Profile, settingsFile, gameDir, versionID string) (Profile, error) {
	if !filepath.IsLocal(versionID) || filepath.Base(versionID) != versionID || versionID == "." {
		return existing, errors.New("HMCL version must be a single directory name")
	}
	gameDir, err := filepath.Abs(gameDir)
	if err != nil {
		return existing, err
	}
	data, err := os.ReadFile(settingsFile)
	if err != nil {
		return existing, err
	}
	var settings *struct {
		JavaType         string  `json:"javaType"`
		CustomJavaPath   string  `json:"customJavaPath"`
		RunningDirectory string  `json:"runningDirectory"`
		JVMOptions       *string `json:"jvmOptions"`
	}
	if err := json.Unmarshal(data, &settings); err != nil {
		return existing, err
	}
	if settings == nil {
		return existing, errors.New("expected HMCL game settings object")
	}
	existing.Instance = versionID
	existing.VersionDir = filepath.Join(gameDir, "versions", versionID)
	existing.GameDir = gameDir
	if settings.RunningDirectory != "" {
		existing.GameDir = settings.RunningDirectory
		if !filepath.IsAbs(existing.GameDir) {
			existing.GameDir = filepath.Join(gameDir, existing.GameDir)
		}
	}
	if settings.JavaType == "CUSTOM" && settings.CustomJavaPath != "" {
		existing.JavaPath = settings.CustomJavaPath
		if !filepath.IsAbs(existing.JavaPath) {
			existing.JavaPath = filepath.Join(gameDir, existing.JavaPath)
		}
	}
	if settings.JVMOptions != nil {
		existing.JVMOptions = *settings.JVMOptions
	}
	return existing, nil
}
