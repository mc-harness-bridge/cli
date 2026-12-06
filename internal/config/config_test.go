package config

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"testing"
)

func TestHMCLImport(t *testing.T) {
	root := t.TempDir()
	file := filepath.Join(root, "game-settings.json")
	if err := os.WriteFile(file, []byte(`{"javaType":"CUSTOM","customJavaPath":"jdk/bin/java","jvmOptions":"-Xmx2G","runningDirectory":"dedicated"}`), 0600); err != nil {
		t.Fatal(err)
	}
	existing := Profile{Address: "localhost:25565", TokenEnv: "MC_TOKEN"}
	p, err := ImportHMCL(existing, file, root, "fabric-26.2")
	if err != nil {
		t.Fatal(err)
	}
	if p.Address != existing.Address || p.TokenEnv != existing.TokenEnv || p.GameDir != filepath.Join(root, "dedicated") || p.VersionDir != filepath.Join(root, "versions", "fabric-26.2") || p.JavaPath != filepath.Join(root, "jdk", "bin", "java") || p.JVMOptions != "-Xmx2G" {
		t.Fatalf("unexpected profile: %+v", p)
	}
}

func TestInitAnalysis(t *testing.T) {
	root := t.TempDir()
	cert, key, manifest := filepath.Join(root, "certificate.pem"), filepath.Join(root, "key.pem"), filepath.Join(root, "manifest.json")
	for _, path := range []string{cert, key, manifest} {
		if err := os.WriteFile(path, nil, 0600); err != nil {
			t.Fatal(err)
		}
	}
	owner := "12345678-0000-0000-0000-123456789abc"
	result, err := InitAnalysis(root, owner, cert, key, manifest)
	if err != nil {
		t.Fatal(err)
	}
	token, err := Store(root).Token(Profile{TokenFile: result.TokenFile})
	if err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(result.Config)
	if err != nil {
		t.Fatal(err)
	}
	var settings struct {
		Role, RestoreManifest string
		Credentials           map[string]struct{ Owner, Sha256 string }
	}
	if err := json.Unmarshal(data, &settings); err != nil {
		t.Fatal(err)
	}
	credential := settings.Credentials["analysis"]
	if settings.Role != "analysis" || settings.RestoreManifest != manifest || credential.Owner != owner || credential.Sha256 != fmt.Sprintf("%x", sha256.Sum256([]byte(token))) {
		t.Fatalf("unexpected analysis settings: %+v", settings)
	}
	if _, err := InitAnalysis(root, owner, cert, key, manifest); err == nil {
		t.Fatal("init replaced existing config")
	}
	after, err := Store(root).Token(Profile{TokenFile: result.TokenFile})
	if err != nil || after != token {
		t.Fatalf("init changed existing credential: %v", err)
	}
}
