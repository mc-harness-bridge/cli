package gui

import (
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"github.com/mc-harness-bridge/cli/internal/config"
)

func TestProfileForm(t *testing.T) {
	store := config.Store(t.TempDir())
	host := "127.0.0.1:49152"
	handler := handler(store, host, "test-csrf")
	form := url.Values{"csrf": {"test-csrf"}, "name": {"example"}, "action": {"save"}, "profile": {`{"address":"localhost:25565","tokenEnv":"BRIDGE_TOKEN"}`}}
	submit := func(origin string) int {
		request := httptest.NewRequest("POST", "http://"+host+"/", strings.NewReader(form.Encode()))
		request.Header.Set("Origin", origin)
		request.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		reply := httptest.NewRecorder()
		handler.ServeHTTP(reply, request)
		return reply.Code
	}
	if status := submit("https://other.example"); status != 403 {
		t.Fatalf("foreign origin: %d", status)
	}
	form.Set("csrf", "invalid")
	if status := submit("http://" + host); status != 403 {
		t.Fatalf("invalid CSRF: %d", status)
	}
	form.Set("csrf", "test-csrf")
	if status := submit("http://" + host); status != 303 {
		t.Fatalf("save: %d", status)
	}
	profile, err := store.Get("example")
	if err != nil || profile.Address != "localhost:25565" {
		t.Fatalf("saved profile: %+v %v", profile, err)
	}
	form.Set("action", "delete")
	if status := submit("http://" + host); status != 303 {
		t.Fatalf("delete: %d", status)
	}
	names, err := store.List()
	if err != nil || len(names) != 0 {
		t.Fatalf("deleted profile: %v %v", names, err)
	}
}
