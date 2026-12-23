package server

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"

	"github.com/toney8/wiki-aboard/internal/pack"
)

func start(t *testing.T) string {
	t.Helper()
	out := filepath.Join(t.TempDir(), "x.pack")
	if _, err := pack.Build(out, []string{"../../testdata/fixture.zim"}, nil); err != nil {
		t.Fatal(err)
	}
	p, err := pack.Open(out)
	if err != nil {
		t.Fatal(err)
	}
	h := httptest.NewServer(Handler(New(p, Options{Version: "test", Budget: 900}), p))
	t.Cleanup(func() { h.Close(); p.Close() })
	return h.URL
}

func post(t *testing.T, url, body string, header map[string]string) (int, map[string]any) {
	t.Helper()
	req, _ := http.NewRequestWithContext(context.Background(), "POST", url+"/mcp", strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json, text/event-stream")
	for k, v := range header {
		if k == "Host" {
			req.Host = v
		}
		req.Header.Set(k, v)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	b, _ := io.ReadAll(resp.Body)
	var m map[string]any
	json.Unmarshal(b, &m)
	return resp.StatusCode, m
}

// The messages LocalMind, Blorple and Aether send, by their source code:
// protocol 2025-06-18, one plain POST per message, no session.
func TestPhoneClientHandshake(t *testing.T) {
	url := start(t)
	h := map[string]string{"MCP-Protocol-Version": "2025-06-18"}
	code, m := post(t, url, `{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2025-06-18","capabilities":{},"clientInfo":{"name":"phone","version":"1"}}}`, nil)
	if r, _ := m["result"].(map[string]any); code != 200 || r["protocolVersion"] != "2025-06-18" {
		t.Fatal(code, m)
	}
	if code, _ := post(t, url, `{"jsonrpc":"2.0","method":"notifications/initialized","params":{}}`, h); code != 202 {
		t.Fatal(code)
	}
	_, m = post(t, url, `{"jsonrpc":"2.0","id":2,"method":"tools/list","params":{}}`, h)
	b, _ := json.Marshal(m["result"])
	tools := m["result"].(map[string]any)["tools"].([]any)
	if len(tools) != 1 || len(b) > 700 {
		t.Errorf("%d tools in %d bytes: phone models have little room", len(tools), len(b))
	}
	if !strings.Contains(string(b), "English or Chinese") {
		t.Errorf("the description does not name the languages: %s", b)
	}
	_, m = post(t, url, `{"jsonrpc":"2.0","id":3,"method":"tools/call","params":{"name":"search_wiki","arguments":{"query":"台北要给小费吗"}}}`, h)
	b, _ = json.Marshal(m)
	if !strings.Contains(string(b), "不需要給小費") || !strings.Contains(string(b), "Test guide 2026-12") {
		t.Errorf("%s", b)
	}
	_, m = post(t, url, `{"jsonrpc":"2.0","id":4,"method":"tools/call","params":{"name":"search_wiki","arguments":{"query":"zebra"}}}`, h)
	b, _ = json.Marshal(m)
	if !strings.Contains(string(b), "Nothing found") {
		t.Errorf("%s", b)
	}
}

// A web page open in the phone's browser must not be able to reach the server
// through a host name that points to this device.
func TestRefusesForeignHost(t *testing.T) {
	if code, _ := post(t, start(t), `{"jsonrpc":"2.0","id":1,"method":"tools/list"}`, map[string]string{"Host": "evil.example"}); code != 403 {
		t.Error(code)
	}
}
