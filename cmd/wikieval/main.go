// Command wikieval measures wiki-aboard.
//
//	wikieval retrieval -pack climate.pack
//	wikieval answers   -pack climate.pack -model NAME [-api URL]
//
// "retrieval" needs no model: it checks whether the answer is in the text that
// the model would get. "answers" asks a real model through any server with an
// OpenAI-compatible API, with and without the library.
package main

import (
	"bufio"
	"encoding/json"
	"fmt"
	"os"
	"strings"
)

type question struct {
	Split   string   `json:"split"`
	Lang    string   `json:"lang"`
	Kind    string   `json:"kind"`
	Q       string   `json:"q"`
	Search  string   `json:"search"` // query for the given arm, when it is not q itself
	Article string   `json:"article"`
	Answer  []string `json:"answer"` // any one of these, in the text, counts
}

func (q question) in(text string) bool {
	text = strings.ToLower(text)
	for _, a := range q.Answer {
		if strings.Contains(text, strings.ToLower(a)) {
			return true
		}
	}
	return false
}

func load(path string) ([]question, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	var out []question
	s := bufio.NewScanner(f)
	for n := 1; s.Scan(); n++ {
		if strings.TrimSpace(s.Text()) == "" {
			continue
		}
		var q question
		if err := json.Unmarshal(s.Bytes(), &q); err != nil {
			return nil, fmt.Errorf("%s:%d: %w", path, n, err)
		}
		if q.Q == "" || len(q.Answer) == 0 && q.Kind != "absent" {
			return nil, fmt.Errorf("%s:%d: question or answer missing", path, n)
		}
		out = append(out, q)
	}
	return out, s.Err()
}

func main() {
	var err error
	switch {
	case len(os.Args) > 1 && os.Args[1] == "retrieval":
		err = retrieval(os.Args[2:])
	case len(os.Args) > 1 && os.Args[1] == "answers":
		err = answers(os.Args[2:])
	default:
		err = fmt.Errorf("use: wikieval retrieval | answers (add -h for options)")
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "wikieval:", err)
		os.Exit(1)
	}
}
