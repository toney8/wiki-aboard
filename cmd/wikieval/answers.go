package main

import (
	"bytes"
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"math"
	"net/http"
	"os"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/toney8/wiki-aboard/internal/pack"
	"github.com/toney8/wiki-aboard/internal/server"
)

// The three ways a question is asked.
const (
	closed = "closed" // the model alone
	tool   = "tool"   // the model may call the library's tools
	given  = "given"  // the passages for the question are put into the prompt
)

const system = "You are a helpful assistant on a phone without internet. Answer in the language of the question, in at most three sentences."

type message struct {
	Role       string     `json:"role"`
	Content    string     `json:"content"`
	ToolCalls  []toolCall `json:"tool_calls,omitempty"`
	ToolCallID string     `json:"tool_call_id,omitempty"`
}

type toolCall struct {
	ID       string `json:"id"`
	Type     string `json:"type"`
	Function struct {
		Name      string `json:"name"`
		Arguments string `json:"arguments"`
	} `json:"function"`
}

type usage struct {
	Prompt     int `json:"prompt_tokens"`
	Completion int `json:"completion_tokens"`
}

// record is one line of the result file: everything needed to check a grade by
// hand, or to grade again.
type record struct {
	Model   string   `json:"model"`
	Arm     string   `json:"arm"`
	Run     int      `json:"run"`
	Kind    string   `json:"kind"`
	Lang    string   `json:"lang"`
	Q       string   `json:"q"`
	Queries []string `json:"queries,omitempty"`
	Answer  string   `json:"answer"`
	Pass    bool     `json:"pass"`
	Seconds float64  `json:"seconds"`
	Usage   usage    `json:"usage"`
	Error   string   `json:"error,omitempty"`
}

type runner struct {
	api, key, model string
	turns           int
	temperature     float64
	maxTokens       int
	http            *http.Client
	session         *mcp.ClientSession
	tools           []any
	searchTool      string
}

func answers(args []string) error {
	fs := flag.NewFlagSet("answers", flag.ExitOnError)
	qs := fs.String("questions", "eval/answers/questions.jsonl", "question file")
	api := fs.String("api", "http://127.0.0.1:1234/v1", "OpenAI-compatible API, for example LM Studio")
	model := fs.String("model", "", "model name, as the API lists it")
	packFile := fs.String("pack", "", "pack to use for the tool")
	url := fs.String("mcp", "", "use this MCP server instead of -pack (Streamable HTTP)")
	budget := fs.Int("tokens", 900, "most tokens per result, with -pack")
	arms := fs.String("arms", "closed,tool,given", "ways to ask")
	runs := fs.Int("runs", 3, "times to ask each question")
	turns := fs.Int("turns", 1, "tool rounds allowed per question; some phone apps allow one")
	limit := fs.Int("limit", 0, "ask only the first N questions of each kind and language")
	temp := fs.Float64("temperature", 0.3, "sampling temperature")
	maxTokens := fs.Int("max-tokens", 1024, "most tokens per reply, thinking included")
	timeout := fs.Duration("timeout", 10*time.Minute, "longest wait for one reply")
	out := fs.String("out", "", "file for every answer (default results-MODEL.jsonl)")
	fs.Parse(args)
	if *model == "" {
		return errors.New("answers: name the model with -model")
	}
	questions, err := load(*qs)
	if err != nil {
		return err
	}
	questions = firstOfEach(questions, *limit)
	armList := strings.Split(*arms, ",")
	for _, a := range armList {
		if a != closed && a != tool && a != given {
			return fmt.Errorf("answers: unknown arm %q", a)
		}
	}
	ctx := context.Background()
	r := &runner{api: strings.TrimRight(*api, "/"), key: os.Getenv("OPENAI_API_KEY"), model: *model,
		turns: *turns, temperature: *temp, maxTokens: *maxTokens, http: &http.Client{Timeout: *timeout}}
	if slices.Contains(armList, tool) || slices.Contains(armList, given) {
		if (*packFile == "") == (*url == "") {
			return errors.New("answers: name either -pack or -mcp")
		}
		close, err := r.connect(ctx, *packFile, *url, *budget)
		if err != nil {
			return err
		}
		defer close()
		if slices.Contains(armList, given) && r.searchTool == "" {
			return errors.New("answers: the given arm needs a server with a tool search_wiki; leave it out of -arms")
		}
	}
	if *out == "" {
		*out = "results-" + regexp.MustCompile(`[^\w.-]+`).ReplaceAllString(*model, "_") + ".jsonl"
	}
	f, err := os.OpenFile(*out, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o644)
	if err != nil {
		return fmt.Errorf("%w (use -out to name another file)", err)
	}
	defer f.Close()
	enc := json.NewEncoder(f)
	enc.SetEscapeHTML(false)

	var all []record
	total, failed := len(questions)*len(armList)**runs, 0
	for run := 1; run <= *runs; run++ {
		for _, q := range questions {
			for _, arm := range armList {
				rec := r.ask(ctx, arm, q)
				rec.Run = run
				if err := enc.Encode(rec); err != nil {
					return err
				}
				all = append(all, rec)
				if rec.Error != "" {
					failed++
					fmt.Fprintf(os.Stderr, "\n%s: %s\n", q.Q, rec.Error)
					if failed == 3 && failed == len(all) {
						return errors.New("the first three requests failed; check -api and -model")
					}
				}
				fmt.Fprintf(os.Stderr, "\r%d of %d ", len(all), total)
			}
		}
	}
	fmt.Fprint(os.Stderr, "\r")
	report(os.Stdout, *model, *runs, armList, all)
	fmt.Printf("\nEvery answer is in %s. Grading is by keyword, so read the misses before you quote a number.\n", *out)
	return nil
}

// connect starts an MCP client, against our own server in this process or any
// server at a URL, so that both are measured through the same path.
func (r *runner) connect(ctx context.Context, packFile, url string, budget int) (func(), error) {
	var transport mcp.Transport = &mcp.StreamableClientTransport{Endpoint: url, DisableStandaloneSSE: true}
	done := func() {}
	if packFile != "" {
		p, err := pack.Open(packFile)
		if err != nil {
			return nil, err
		}
		near, far := mcp.NewInMemoryTransports()
		if _, err := server.New(p, server.Options{Version: "eval", Budget: budget}).Connect(ctx, far, nil); err != nil {
			p.Close()
			return nil, err
		}
		transport, done = near, func() { p.Close() }
	}
	session, err := mcp.NewClient(&mcp.Implementation{Name: "wikieval", Version: "1"}, nil).Connect(ctx, transport, nil)
	if err != nil {
		done()
		return nil, err
	}
	list, err := session.ListTools(ctx, nil)
	if err != nil {
		session.Close()
		done()
		return nil, err
	}
	for _, t := range list.Tools {
		if t.Name == "search_wiki" {
			r.searchTool = t.Name
		}
		r.tools = append(r.tools, map[string]any{"type": "function", "function": map[string]any{
			"name": t.Name, "description": t.Description, "parameters": t.InputSchema}})
	}
	r.session = session
	return func() { session.Close(); done() }, nil
}

func (r *runner) ask(ctx context.Context, arm string, q question) record {
	rec := record{Model: r.model, Arm: arm, Kind: q.Kind, Lang: q.Lang, Q: q.Q}
	start := time.Now()
	answer, err := r.converse(ctx, arm, q, &rec)
	rec.Seconds = math.Round(time.Since(start).Seconds()*100) / 100
	if err != nil {
		rec.Error = err.Error()
		return rec
	}
	rec.Answer = answer
	rec.Pass = grade(q, answer)
	return rec
}

func (r *runner) converse(ctx context.Context, arm string, q question, rec *record) (string, error) {
	msgs := []message{{Role: "system", Content: system}, {Role: "user", Content: q.Q}}
	if arm == given {
		text, err := r.call(ctx, r.searchTool, map[string]any{"query": cmp.Or(q.Search, q.Q)})
		if err != nil {
			return "", err
		}
		msgs[1].Content = text + "\n\nQuestion: " + q.Q
	}
	for turn := 0; ; turn++ {
		var tools []any
		if arm == tool && turn < r.turns {
			tools = r.tools
		}
		m, u, err := r.complete(ctx, msgs, tools)
		if err != nil {
			return "", err
		}
		rec.Usage.Prompt += u.Prompt
		rec.Usage.Completion += u.Completion
		if len(tools) == 0 || len(m.ToolCalls) == 0 {
			return withoutThinking(m.Content), nil
		}
		m.Role = "assistant"
		msgs = append(msgs, m)
		for _, c := range m.ToolCalls {
			rec.Queries = append(rec.Queries, c.Function.Arguments)
			var in map[string]any
			text := ""
			if err := json.Unmarshal([]byte(c.Function.Arguments), &in); err != nil {
				text = "The arguments are not valid JSON."
			} else if text, err = r.call(ctx, c.Function.Name, in); err != nil {
				text = "Error: " + err.Error()
			}
			msgs = append(msgs, message{Role: "tool", ToolCallID: c.ID, Content: text})
		}
	}
}

func (r *runner) call(ctx context.Context, name string, in map[string]any) (string, error) {
	res, err := r.session.CallTool(ctx, &mcp.CallToolParams{Name: name, Arguments: in})
	if err != nil {
		return "", err
	}
	var b strings.Builder
	for _, c := range res.Content {
		if t, ok := c.(*mcp.TextContent); ok {
			b.WriteString(t.Text)
		}
	}
	return b.String(), nil
}

func (r *runner) complete(ctx context.Context, msgs []message, tools []any) (message, usage, error) {
	body := map[string]any{"model": r.model, "messages": msgs, "temperature": r.temperature, "max_tokens": r.maxTokens, "stream": false}
	if len(tools) > 0 {
		body["tools"] = tools
	}
	b, err := json.Marshal(body)
	if err != nil {
		return message{}, usage{}, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, r.api+"/chat/completions", bytes.NewReader(b))
	if err != nil {
		return message{}, usage{}, err
	}
	req.Header.Set("Content-Type", "application/json")
	if r.key != "" {
		req.Header.Set("Authorization", "Bearer "+r.key)
	}
	resp, err := r.http.Do(req)
	if err != nil {
		return message{}, usage{}, err
	}
	defer resp.Body.Close()
	raw, err := io.ReadAll(io.LimitReader(resp.Body, 8<<20))
	if err != nil {
		return message{}, usage{}, err
	}
	if resp.StatusCode != http.StatusOK {
		return message{}, usage{}, fmt.Errorf("%s: %.300s", resp.Status, raw)
	}
	var out struct {
		Choices []struct {
			Message message `json:"message"`
		} `json:"choices"`
		Usage usage `json:"usage"`
	}
	if err := json.Unmarshal(raw, &out); err != nil {
		return message{}, usage{}, fmt.Errorf("reply is not JSON: %w", err)
	}
	if len(out.Choices) == 0 {
		return message{}, usage{}, errors.New("reply has no choices")
	}
	return out.Choices[0].Message, out.Usage, nil
}

func firstOfEach(qs []question, limit int) []question {
	if limit <= 0 {
		return qs
	}
	seen := map[[2]string]int{}
	var out []question
	for _, q := range qs {
		k := [2]string{q.Kind, q.Lang}
		if seen[k]++; seen[k] <= limit {
			out = append(out, q)
		}
	}
	return out
}

func report(w io.Writer, model string, runs int, arms []string, all []record) {
	var groups [][2]string
	for _, r := range all {
		if g := [2]string{r.Kind, r.Lang}; !slices.Contains(groups, g) {
			groups = append(groups, g)
		}
	}
	fmt.Fprintf(w, "model %s, %d run(s) per question\n\n", model, runs)
	fmt.Fprintf(w, "| kind | lang | arm | right | range (95%%) | called a tool | prompt tokens | median s | errors |\n|---|---|---|---|---|---|---|---|---|\n")
	for _, g := range groups {
		for _, arm := range arms {
			var n, pass, called, tokens, errs int
			var secs []float64
			for _, r := range all {
				if r.Arm != arm || r.Kind != g[0] || r.Lang != g[1] {
					continue
				}
				if r.Error != "" {
					errs++
					continue
				}
				n++
				if r.Pass {
					pass++
				}
				if len(r.Queries) > 0 {
					called++
				}
				tokens += r.Usage.Prompt
				secs = append(secs, r.Seconds)
			}
			if n == 0 {
				fmt.Fprintf(w, "| %s | %s | %s | - | - | - | - | - | %d |\n", g[0], g[1], arm, errs)
				continue
			}
			slices.Sort(secs)
			lo, hi := wilson(pass, n)
			fmt.Fprintf(w, "| %s | %s | %s | %d/%d | %.0f-%.0f%% | %d/%d | %d | %.1f | %d |\n",
				g[0], g[1], arm, pass, n, lo*100, hi*100, called, n, tokens/n, secs[len(secs)/2], errs)
		}
	}
	if runs > 1 {
		fmt.Fprintln(w, "\nThe ranges count every run as its own sample. Runs of one question are alike, so the true ranges are wider.")
	}
}

// wilson is the 95% score interval for k successes in n tries.
func wilson(k, n int) (float64, float64) {
	const z = 1.96
	p, m := float64(k)/float64(n), float64(n)
	mid := (p + z*z/(2*m)) / (1 + z*z/m)
	half := z * math.Sqrt(p*(1-p)/m+z*z/(4*m*m)) / (1 + z*z/m)
	return max(0, mid-half), min(1, mid+half)
}
