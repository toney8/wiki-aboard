// Package server offers a pack to chat apps over MCP.
package server

import (
	"context"
	"errors"
	"fmt"
	"log"
	"net/http"
	"slices"
	"strings"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/toney8/wiki-aboard/internal/pack"
)

// Options change what the model sees.
type Options struct {
	Version string
	Budget  int         // most model tokens one result may take
	Log     *log.Logger // one line per call; nil for none
}

type input struct {
	Query string `json:"query" jsonschema:"keywords or a short question"`
}

// New makes the MCP server. It offers one tool on purpose: phone models have
// room for 4,000 tokens or so, some chat apps let them call a tool only once
// per question, and every tool definition is sent along with each message.
func New(p *pack.Pack, o Options) *mcp.Server {
	s := mcp.NewServer(&mcp.Implementation{Name: "wiki-aboard", Version: o.Version}, nil)
	mcp.AddTool(s, &mcp.Tool{
		Name:        "search_wiki",
		Description: Description(p),
		Annotations: &mcp.ToolAnnotations{ReadOnlyHint: true, OpenWorldHint: new(bool)},
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in input) (*mcp.CallToolResult, any, error) {
		start := time.Now()
		if strings.TrimSpace(in.Query) == "" {
			return nil, nil, errors.New("query is empty")
		}
		hits, err := p.Search(ctx, in.Query, o.Budget)
		if err != nil {
			return nil, nil, err
		}
		if o.Log != nil {
			o.Log.Printf("search_wiki %q: %d passages, %d ms", in.Query, len(hits), time.Since(start).Milliseconds())
		}
		return &mcp.CallToolResult{Content: []mcp.Content{&mcp.TextContent{Text: Format(hits)}}}, nil, nil
	})
	return s
}

// Description tells the model what is in the library.
func Description(p *pack.Pack) string {
	var names, langs []string
	for _, s := range p.Sources {
		names = append(names, s.Name())
		for l := range strings.SplitSeq(s.Language, ",") {
			if n := languageName(strings.TrimSpace(l)); n != "" && !slices.Contains(langs, n) {
				langs = append(langs, n)
			}
		}
	}
	d := "Search the offline library on this device: " + strings.Join(names, ", ") + ". Use it for facts about places, people, history, science and travel."
	if len(langs) > 0 {
		d += " Write the query in " + strings.Join(langs, " or ") + "."
	}
	return d
}

func languageName(code string) string {
	switch code {
	case "eng", "en":
		return "English"
	case "zho", "zh", "chi", "cmn":
		return "Chinese"
	}
	return code
}

// Format writes the passages the way the model reads them.
func Format(hits []pack.Hit) string {
	if len(hits) == 0 {
		return "Nothing found in the offline library. Say that, then answer only what you are sure of."
	}
	var b strings.Builder
	for i, h := range hits {
		fmt.Fprintf(&b, "[%d] %s", i+1, h.Title)
		if h.Section != "" {
			fmt.Fprintf(&b, " › %s", h.Section)
		}
		fmt.Fprintf(&b, " (%s)\n%s\n\n", h.Source.Name(), h.Text)
	}
	b.WriteString("Answer from these passages and name the article. If they do not answer the question, say that the library does not cover it, then add only what you are sure of.")
	return b.String()
}

// Handler serves MCP over Streamable HTTP at /mcp, plus a plain page at / that
// shows in a browser whether the server runs.
func Handler(s *mcp.Server, p *pack.Pack) http.Handler {
	mux := http.NewServeMux()
	mux.Handle("/mcp", mcp.NewStreamableHTTPHandler(func(*http.Request) *mcp.Server { return s },
		&mcp.StreamableHTTPOptions{Stateless: true, JSONResponse: true}))
	mux.HandleFunc("GET /{$}", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/plain; charset=utf-8")
		fmt.Fprintf(w, "wiki-aboard is running.\n%d articles, %d passages\n", p.Articles, p.Passages)
		for _, src := range p.Sources {
			fmt.Fprintf(w, "- %s, by the authors of %s, license: %s\n", src.Name(), src.Creator, src.License)
		}
	})
	return mux
}
