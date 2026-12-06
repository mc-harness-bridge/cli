package rpc

import (
	"bufio"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"os"
	"strings"
	"time"
	"unicode/utf8"
)

const MaxRequest = 65536
const maxResponse = 1024 * 1024

type Client struct {
	Address   string
	token     string
	tlsConfig *tls.Config
	Timeout   time.Duration
}

type RemoteError struct {
	Code    string `json:"code"`
	Message string `json:"message"`
}

func (e *RemoteError) Error() string { return e.Message }

func New(address, caFile, token string, timeout time.Duration) (*Client, error) {
	host, _, err := net.SplitHostPort(address)
	if err != nil {
		return nil, errors.New("profile requires a valid server address")
	}
	var roots *x509.CertPool
	if caFile != "" {
		pem, err := os.ReadFile(caFile)
		if err != nil {
			return nil, err
		}
		roots = x509.NewCertPool()
		if !roots.AppendCertsFromPEM(pem) {
			return nil, errors.New("CA file contains no readable PEM certificate")
		}
	}
	return &Client{Address: address, token: token, Timeout: timeout, tlsConfig: &tls.Config{
		MinVersion: tls.VersionTLS13, MaxVersion: tls.VersionTLS13, RootCAs: roots, ServerName: host,
	}}, nil
}

func (c *Client) Call(method string, params json.RawMessage) (json.RawMessage, error) {
	idBytes := make([]byte, 16)
	if _, err := rand.Read(idBytes); err != nil {
		return nil, err
	}
	id := hex.EncodeToString(idBytes)
	request := struct {
		Version int             `json:"v"`
		ID      string          `json:"id"`
		Token   string          `json:"token"`
		Method  string          `json:"method"`
		Params  json.RawMessage `json:"params"`
	}{1, id, c.token, method, params}
	payload, err := json.Marshal(request)
	if err != nil {
		return nil, err
	}
	if len(payload) >= MaxRequest {
		return nil, errors.New("request exceeds protocol frame limit")
	}
	deadline := time.Now().Add(c.Timeout)
	conn, err := tls.DialWithDialer(&net.Dialer{Deadline: deadline}, "tcp", c.Address, c.tlsConfig)
	if err != nil {
		return nil, err
	}
	defer conn.Close()
	if err := conn.SetDeadline(deadline); err != nil {
		return nil, err
	}
	if _, err := conn.Write(append(payload, '\n')); err != nil {
		return nil, err
	}
	line, err := bufio.NewReaderSize(conn, maxResponse).ReadSlice('\n')
	if err != nil {
		return nil, fmt.Errorf("read response frame: %w", err)
	}
	var response struct {
		Version int             `json:"v"`
		ID      string          `json:"id"`
		OK      *bool           `json:"ok"`
		Result  json.RawMessage `json:"result"`
		Error   *RemoteError    `json:"error"`
	}
	if !utf8.Valid(line) || json.Unmarshal(line, &response) != nil || response.Version != 1 || response.ID != id || response.OK == nil {
		return nil, errors.New("invalid Bridge response envelope")
	}
	if *response.OK && response.Error == nil && len(response.Result) != 0 {
		return response.Result, nil
	}
	if !*response.OK && len(response.Result) == 0 && response.Error != nil && response.Error.Code != "" && response.Error.Message != "" {
		response.Error.Code = strings.ReplaceAll(response.Error.Code, c.token, "[redacted]")
		response.Error.Message = strings.ReplaceAll(response.Error.Message, c.token, "[redacted]")
		return nil, response.Error
	}
	return nil, errors.New("invalid Bridge response status")
}
