package snapshot

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
)

const chunkSize = 65536

type Caller interface {
	Call(string, json.RawMessage) (json.RawMessage, error)
}

func Download(client Caller, id string, size int64, digest, output string) error {
	expected, err := hex.DecodeString(digest)
	if err != nil || len(expected) != sha256.Size || size <= 0 || id == "" || output == "" {
		return errors.New("download requires a snapshot ID, positive byte size, SHA-256 and output path")
	}
	file, err := os.CreateTemp(filepath.Dir(output), ".bridge-download-*")
	if err != nil {
		return err
	}
	defer os.Remove(file.Name())
	defer file.Close()
	hash := sha256.New()
	for offset := int64(0); offset < size; {
		length := min(size-offset, chunkSize)
		params, _ := json.Marshal(struct {
			ID     string `json:"snapshotId"`
			Offset int64  `json:"offset"`
			Length int64  `json:"length"`
		}{id, offset, length})
		result, err := client.Call("snapshot.read", params)
		if err != nil {
			return err
		}
		var chunk struct {
			Data   []byte `json:"data"`
			Offset *int64 `json:"offset"`
			Total  int64  `json:"total"`
			EOF    *bool  `json:"eof"`
		}
		if err := json.Unmarshal(result, &chunk); err != nil {
			return err
		}
		count := int64(len(chunk.Data))
		if chunk.Offset == nil || *chunk.Offset != offset || chunk.Total != size || count == 0 || count > length || chunk.EOF == nil || *chunk.EOF != (offset+count == size) {
			return errors.New("server returned inconsistent snapshot chunk metadata")
		}
		if _, err := file.Write(chunk.Data); err != nil {
			return err
		}
		hash.Write(chunk.Data)
		offset += count
	}
	if !bytes.Equal(hash.Sum(nil), expected) {
		return errors.New("snapshot SHA-256 verification failed")
	}
	if err := file.Sync(); err != nil {
		return err
	}
	if err := file.Close(); err != nil {
		return err
	}
	return os.Rename(file.Name(), output)
}
