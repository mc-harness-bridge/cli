package main

import (
	"bufio"
	"bytes"
	"crypto/sha256"
	"crypto/tls"
	"encoding/json"
	"encoding/pem"
	"fmt"
	"io"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/mc-harness-bridge/cli/internal/config"
)

func TestSnapshotDownloadTLS(t *testing.T) {
	data := bytes.Repeat([]byte("snapshot fixture\n"), 8000)
	digest := fmt.Sprintf("%x", sha256.Sum256(data))
	fixture := httptest.NewUnstartedServer(nil)
	fixture.StartTLS()
	defer fixture.Close()
	listener, err := tls.Listen("tcp", "127.0.0.1:0", &tls.Config{MinVersion: tls.VersionTLS13, Certificates: fixture.TLS.Certificates})
	if err != nil {
		t.Fatal(err)
	}
	defer listener.Close()
	go func() {
		for {
			conn, err := listener.Accept()
			if err != nil {
				return
			}
			func() {
				defer conn.Close()
				line, err := bufio.NewReader(conn).ReadBytes('\n')
				if err != nil {
					return
				}
				var req struct {
					ID, Token, Method string
					V                 int
					Params            struct {
						SnapshotID     string
						Offset, Length int
					}
				}
				if err := json.Unmarshal(line, &req); err != nil {
					t.Error(err)
					return
				}
				response := map[string]any{"v": 1, "id": req.ID}
				if req.Token != "fixture-token" || req.Method != "snapshot.read" || req.V != 1 || req.Params.Length > 65536 || req.Params.Offset+req.Params.Length > len(data) {
					t.Errorf("invalid request: %+v", req)
					return
				}
				end := req.Params.Offset + req.Params.Length
				chunk := data[req.Params.Offset:end]
				response["ok"] = true
				response["result"] = map[string]any{"data": chunk, "offset": req.Params.Offset, "total": len(data), "eof": end == len(data)}
				if req.Params.SnapshotID == "corrupt" {
					corrupt := bytes.Clone(chunk)
					corrupt[0] ^= 1
					response["result"].(map[string]any)["data"] = corrupt
				}
				json.NewEncoder(conn).Encode(response)
			}()
		}
	}()
	dir := t.TempDir()
	t.Setenv("BRIDGE_FIXTURE_TOKEN", "fixture-token")
	cert := pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: fixture.Certificate().Raw})
	if err := os.WriteFile(filepath.Join(dir, "fixture.pem"), cert, 0600); err != nil {
		t.Fatal(err)
	}
	store := config.Store(dir)
	if err := store.Set("default", config.Profile{Address: listener.Addr().String(), CAFile: "fixture.pem", TokenEnv: "BRIDGE_FIXTURE_TOKEN"}); err != nil {
		t.Fatal(err)
	}
	dest := filepath.Join(dir, "snapshot.zip")
	args := []string{"--config", dir, "snapshot", "download", "good", strconv.Itoa(len(data)), digest, dest}
	if _, problem := run(args, strings.NewReader(""), io.Discard); problem != nil {
		t.Fatal(problem)
	}
	contents, err := os.ReadFile(dest)
	if err != nil || !bytes.Equal(contents, data) {
		t.Fatalf("invalid download: %v", err)
	}
	args[4] = "corrupt"
	if _, problem := run(args, strings.NewReader(""), io.Discard); problem == nil || !strings.Contains(problem.Message, "SHA-256") {
		t.Fatalf("corruption error: %#v", problem)
	}
	contents, err = os.ReadFile(dest)
	if err != nil || !bytes.Equal(contents, data) {
		t.Fatalf("failed download changed destination: %v", err)
	}
	files, err := filepath.Glob(filepath.Join(dir, ".bridge-download-*"))
	if err != nil || len(files) != 0 {
		t.Fatalf("partial files left: %v, %v", files, err)
	}
	if err := store.Set("default", config.Profile{Address: listener.Addr().String(), TokenEnv: "BRIDGE_FIXTURE_TOKEN"}); err != nil {
		t.Fatal(err)
	}
	args[4] = "good"
	if _, problem := run(args, strings.NewReader(""), io.Discard); problem == nil || !strings.Contains(problem.Message, "certificate") {
		t.Fatalf("untrusted cert error: %#v", problem)
	}
}
