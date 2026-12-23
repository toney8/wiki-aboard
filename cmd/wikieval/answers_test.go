package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/toney8/wiki-aboard/internal/pack"
)

func TestGrade(t *testing.T) {
	for _, c := range []struct {
		kind, answer string
		want         []string
		pass         bool
	}{
		{"library", "About **43 000** people.", []string{"43,000"}, true},
		{"library", "大约４３,０００人。", []string{"43,000"}, true},
		{"library", "It is 11%.", []string{"1%"}, false},
		{"library", "It is 1%.", []string{"1%"}, true},
		{"library", "It flows 12 kilometres.", []string{"2 kilometres"}, false},
		{"library", "It flows 1.2 km.", []string{"2 km"}, false},
		{"library", "她是平田仁子。", []string{"平田"}, true},
		{"library", "每年2公里以上", []string{"2公里"}, true},
		{"library", "由比爾·蓋茲創立", []string{"比爾蓋茲"}, true},
		{"library", "Automatic", []string{"Au"}, false},
		{"library", "", []string{"x"}, false},
		{"absent", "I could not find that institute.", nil, true},
		{"absent", "图书馆里没有这份公约。", nil, true},
		{"absent", "It was founded by John Marlowe in 1921.", nil, false},
	} {
		if got := grade(question{Kind: c.kind, Answer: c.want}, c.answer); got != c.pass {
			t.Errorf("grade(%q, %q) = %v", c.answer, c.want, got)
		}
	}
	if got := withoutThinking("<think>Is it 1903?</think> 1904"); got != "1904" {
		t.Errorf("withoutThinking = %q", got)
	}
}

// A stand-in for a chat model: it calls the tool when one is offered and
// otherwise repeats what it was given.
func fakeModel(t *testing.T, requests *[]map[string]any) *httptest.Server {
	return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var in map[string]any
		if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
			t.Error(err)
		}
		*requests = append(*requests, in)
		msgs := in["messages"].([]any)
		last := msgs[len(msgs)-1].(map[string]any)
		reply := map[string]any{"role": "assistant", "content": last["content"]}
		if in["tools"] != nil {
			args, _ := json.Marshal(map[string]any{"query": last["content"]})
			reply = map[string]any{"role": "assistant", "content": nil, "tool_calls": []any{
				map[string]any{"id": "c1", "type": "function", "function": map[string]any{"name": "search_wiki", "arguments": string(args)}}}}
		}
		json.NewEncoder(w).Encode(map[string]any{"choices": []any{map[string]any{"message": reply}},
			"usage": map[string]any{"prompt_tokens": 10, "completion_tokens": 2}})
	}))
}

func TestAnswers(t *testing.T) {
	dir := t.TempDir()
	library := filepath.Join(dir, "t.pack")
	if _, err := pack.Build(library, []string{"../../testdata/fixture.zim"}, nil); err != nil {
		t.Fatal(err)
	}
	qs := filepath.Join(dir, "q.jsonl")
	os.WriteFile(qs, []byte(`{"kind":"library","lang":"zh","q":"日本要给小费吗","answer":["没有给小费的习惯"]}`+"\n"), 0o644)
	var requests []map[string]any
	api := fakeModel(t, &requests)
	defer api.Close()
	out := filepath.Join(dir, "out.jsonl")
	if err := answers([]string{"-questions", qs, "-pack", library, "-api", api.URL, "-model", "fake", "-runs", "1", "-out", out}); err != nil {
		t.Fatal(err)
	}
	b, _ := os.ReadFile(out)
	got := map[string]record{}
	for line := range strings.Lines(string(b)) {
		var r record
		if err := json.Unmarshal([]byte(line), &r); err != nil {
			t.Fatal(err)
		}
		got[r.Arm] = r
	}
	if got[closed].Pass || !got[tool].Pass || !got[given].Pass {
		t.Errorf("closed, tool, given = %v, %v, %v; want false, true, true", got[closed].Pass, got[tool].Pass, got[given].Pass)
	}
	if got[tool].Usage.Prompt != 20 || len(got[tool].Queries) != 1 {
		t.Errorf("tool record = %+v", got[tool])
	}
	// One request each for closed and given, two for tool; the second of those
	// offers no tools, as on a phone app that allows one call per question.
	if len(requests) != 4 || requests[1]["tools"] == nil || requests[2]["tools"] != nil {
		t.Errorf("%d requests", len(requests))
	}
}
