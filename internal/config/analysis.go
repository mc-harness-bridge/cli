package config

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"regexp"
)

var ownerPattern = regexp.MustCompile(`^[0-9a-fA-F]{8}(-[0-9a-fA-F]{4}){3}-[0-9a-fA-F]{12}$`)

type AnalysisFiles struct {
	Config    string `json:"config"`
	TokenFile string `json:"tokenFile"`
}

func InitAnalysis(runDir, owner, cert, privateKey, manifest string) (AnalysisFiles, error) {
	var result AnalysisFiles
	if !ownerPattern.MatchString(owner) || cert == "" || privateKey == "" || manifest == "" {
		return result, errors.New("expected owner UUID, certificate, private key and restore manifest")
	}
	root, err := filepath.Abs(runDir)
	if err != nil {
		return result, err
	}
	for _, path := range []string{cert, privateKey, manifest} {
		if !filepath.IsAbs(path) {
			return result, errors.New("certificate, key and manifest paths must be absolute")
		}
		entry, err := os.Stat(path)
		if err != nil {
			return result, err
		}
		if !entry.Mode().IsRegular() {
			return result, errors.New("certificate, key and manifest must be files")
		}
	}
	dir := filepath.Join(root, "config", "mc-harness-bridge")
	if err := os.MkdirAll(dir, 0700); err != nil {
		return result, err
	}
	data := make([]byte, 32)
	if _, err := rand.Read(data); err != nil {
		return result, err
	}
	token := base64.RawURLEncoding.EncodeToString(data)
	hash := sha256.Sum256([]byte(token))
	result = AnalysisFiles{Config: filepath.Join(dir, "bridge.json"), TokenFile: filepath.Join(dir, "analysis.token")}
	if err := writeExclusive(result.TokenFile, []byte(token+"\n")); err != nil {
		return result, err
	}
	payload, _ := json.MarshalIndent(map[string]any{
		"enabled": true, "role": "analysis", "certificate": cert, "privateKey": privateKey,
		"restoreManifest": manifest,
		"credentials":     map[string]any{"analysis": map[string]any{"kind": "user", "owner": owner, "sha256": hex.EncodeToString(hash[:]), "enabled": true}},
	}, "", "  ")
	if err := writeExclusive(result.Config, append(payload, '\n')); err != nil {
		os.Remove(result.TokenFile)
		return result, err
	}
	return result, nil
}

func writeExclusive(path string, data []byte) error {
	file, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if err != nil {
		return err
	}
	_, writeErr := file.Write(data)
	closeErr := file.Close()
	if err := errors.Join(writeErr, closeErr); err != nil {
		os.Remove(path)
		return err
	}
	return nil
}
