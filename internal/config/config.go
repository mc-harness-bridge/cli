package config

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
)

type Profile struct {
	Address    string `json:"address,omitempty"`
	CAFile     string `json:"caFile,omitempty"`
	TokenEnv   string `json:"tokenEnv,omitempty"`
	TokenFile  string `json:"tokenFile,omitempty"`
	Role       string `json:"role,omitempty"`
	Instance   string `json:"instance,omitempty"`
	GameDir    string `json:"gameDir,omitempty"`
	VersionDir string `json:"versionDir,omitempty"`
	JavaPath   string `json:"javaPath,omitempty"`
	JVMOptions string `json:"jvmOptions,omitempty"`
}

type Store string

var namePattern = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]{0,63}$`)
var envPattern = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*$`)

func DecodeProfile(data []byte) (Profile, error) {
	var profile Profile
	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&profile); err != nil {
		return profile, err
	}
	if err := decoder.Decode(new(any)); err != io.EOF || !strings.HasPrefix(strings.TrimSpace(string(data)), "{") {
		return profile, errors.New("expected one profile JSON object")
	}
	return profile, profile.Validate()
}

func (p Profile) Validate() error {
	if p.Address != "" {
		host, port, err := net.SplitHostPort(p.Address)
		number, portErr := strconv.ParseUint(port, 10, 16)
		if err != nil || host == "" || portErr != nil || number == 0 {
			return errors.New("address must contain a host and numeric port")
		}
	}
	if p.Role != "" && p.Role != "source" && p.Role != "analysis" {
		return errors.New("role must be source or analysis")
	}
	if p.TokenEnv != "" && (!envPattern.MatchString(p.TokenEnv) || p.TokenFile != "") {
		return errors.New("specify tokenFile or a valid tokenEnv")
	}
	return nil
}

func (s Store) Resolve(path string) string {
	if path == "" || filepath.IsAbs(path) {
		return path
	}
	return filepath.Join(string(s), path)
}

func (s Store) Token(profile Profile) (string, error) {
	var token string
	switch {
	case profile.TokenFile != "":
		data, err := os.ReadFile(s.Resolve(profile.TokenFile))
		if err != nil {
			return "", fmt.Errorf("read token file: %w", err)
		}
		token = string(data)
	case profile.TokenEnv != "":
		token = os.Getenv(profile.TokenEnv)
	}
	token = strings.TrimSpace(token)
	if token == "" {
		return "", errors.New("credential reference must provide a nonempty token")
	}
	return token, nil
}

func (s Store) profilePath(name string) (string, error) {
	if !namePattern.MatchString(name) {
		return "", errors.New("profile name must contain 1–64 letters, digits, dots, dashes or underscores and start with a letter or digit")
	}
	// Prefix each file to support Windows reserved basenames.
	return filepath.Join(string(s), "profile-"+name+".json"), nil
}

func (s Store) Get(name string) (Profile, error) {
	path, err := s.profilePath(name)
	if err != nil {
		return Profile{}, err
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return Profile{}, err
	}
	return DecodeProfile(data)
}

func (s Store) List() ([]string, error) {
	names := []string{}
	entries, err := os.ReadDir(string(s))
	if errors.Is(err, os.ErrNotExist) {
		return names, nil
	}
	if err != nil {
		return nil, err
	}
	for _, entry := range entries {
		name, ok := strings.CutPrefix(entry.Name(), "profile-")
		name, suffix := strings.CutSuffix(name, ".json")
		if !entry.IsDir() && ok && suffix && namePattern.MatchString(name) {
			names = append(names, name)
		}
	}
	return names, nil
}

func (s Store) Set(name string, profile Profile) error {
	path, err := s.profilePath(name)
	if err != nil {
		return err
	}
	if err = profile.Validate(); err != nil {
		return err
	}
	if err = os.MkdirAll(string(s), 0700); err != nil {
		return err
	}
	file, err := os.CreateTemp(string(s), ".profile-*")
	if err != nil {
		return err
	}
	defer os.Remove(file.Name())
	defer file.Close()
	encoder := json.NewEncoder(file)
	encoder.SetIndent("", "  ")
	if err := encoder.Encode(profile); err != nil {
		return err
	}
	if err := file.Close(); err != nil {
		return err
	}
	return os.Rename(file.Name(), path)
}

func (s Store) Delete(name string) error {
	path, err := s.profilePath(name)
	if err != nil {
		return err
	}
	return os.Remove(path)
}
