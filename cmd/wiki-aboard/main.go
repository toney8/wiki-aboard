// Command wiki-aboard answers questions from offline Wikipedia and Wikivoyage
// files, for chat apps that speak MCP.
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"log"
	"net"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/toney8/wiki-aboard/internal/pack"
	"github.com/toney8/wiki-aboard/internal/server"
)

var version = "dev" // set by the release build

const usage = `wiki-aboard: offline Wikipedia for AI chat apps, over MCP

  wiki-aboard build -o library.pack FILE.zim [FILE.zim ...]
  wiki-aboard serve library.pack
  wiki-aboard search library.pack "do I need to tip in Japan"

Get .zim files from https://library.kiwix.org (choose "nopic").
Add -h to a command for its options.
`

// dropLoaderArg removes the program's own path from in front of the command.
// Some Termux versions start programs through Android's linker64, and Go then
// sees that path as the first argument. No command contains a slash.
func dropLoaderArg(args []string) []string {
	if len(args) > 1 && strings.Contains(args[1], "/") {
		return args[1:]
	}
	return args
}

func main() {
	os.Args = dropLoaderArg(os.Args)
	if len(os.Args) < 2 {
		fmt.Fprint(os.Stderr, usage)
		os.Exit(2)
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	var err error
	switch args := os.Args[2:]; os.Args[1] {
	case "build":
		err = build(args)
	case "serve":
		err = serve(ctx, args)
	case "search":
		err = search(ctx, args)
	case "version", "-version", "--version":
		fmt.Println("wiki-aboard", version)
	default:
		fmt.Fprint(os.Stderr, usage)
		os.Exit(2)
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "wiki-aboard:", err)
		os.Exit(1)
	}
}

// parse reads flags before and after the file names.
func parse(fs *flag.FlagSet, args []string) []string {
	var rest []string
	for {
		fs.Parse(args)
		if fs.NArg() == 0 {
			return rest
		}
		rest, args = append(rest, fs.Arg(0)), fs.Args()[1:]
	}
}

func build(args []string) error {
	fs := flag.NewFlagSet("build", flag.ExitOnError)
	out := fs.String("o", "library.pack", "file to write")
	zims := parse(fs, args)
	if len(zims) == 0 {
		return errors.New("build: name at least one .zim file")
	}
	start := time.Now()
	st, err := pack.Build(*out, zims, func(done, total int) {
		fmt.Fprintf(os.Stderr, "\r%d of %d pages ", done, total)
	})
	fmt.Fprint(os.Stderr, "\r")
	if err != nil {
		return err
	}
	info, err := os.Stat(*out)
	if err != nil {
		return err
	}
	fmt.Printf("%s: %d articles, %d passages, %.1f MB, built in %s\n", *out, st.Articles, st.Passages,
		float64(info.Size())/1e6, time.Since(start).Round(100*time.Millisecond))
	return nil
}

func serve(ctx context.Context, args []string) error {
	fs := flag.NewFlagSet("serve", flag.ExitOnError)
	addr := fs.String("addr", "127.0.0.1:8642", "address to listen on")
	stdio := fs.Bool("stdio", false, "speak MCP over stdin and stdout, for desktop apps")
	budget := fs.Int("tokens", 900, "most tokens one answer may take, estimated")
	quiet := fs.Bool("quiet", false, "do not log questions")
	files := parse(fs, args)
	if len(files) != 1 {
		return errors.New("serve: name one .pack file")
	}
	p, err := pack.Open(files[0])
	if err != nil {
		return err
	}
	defer p.Close()
	o := server.Options{Version: version, Budget: *budget}
	if !*quiet {
		o.Log = log.New(os.Stderr, "", log.Ltime)
	}
	s := server.New(p, o)
	if *stdio {
		return s.Run(ctx, &mcp.StdioTransport{})
	}
	l, err := net.Listen("tcp", *addr)
	if err != nil {
		return err
	}
	fmt.Fprintf(os.Stderr, "%d articles ready. In the chat app, add this MCP server:\n\n  http://%s/mcp\n\n", p.Articles, l.Addr())
	h := &http.Server{Handler: server.Handler(s, p), ReadHeaderTimeout: 10 * time.Second}
	go func() {
		<-ctx.Done()
		c, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		defer cancel()
		h.Shutdown(c)
	}()
	if err := h.Serve(l); !errors.Is(err, http.ErrServerClosed) {
		return err
	}
	return nil
}

func search(ctx context.Context, args []string) error {
	fs := flag.NewFlagSet("search", flag.ExitOnError)
	budget := fs.Int("tokens", 900, "most tokens to return, estimated")
	rest := parse(fs, args)
	if len(rest) < 2 {
		return errors.New(`search: use  wiki-aboard search library.pack "your question"`)
	}
	p, err := pack.Open(rest[0])
	if err != nil {
		return err
	}
	defer p.Close()
	start := time.Now()
	hits, err := p.Search(ctx, strings.Join(rest[1:], " "), *budget)
	if err != nil {
		return err
	}
	fmt.Println(server.Format(hits))
	fmt.Fprintf(os.Stderr, "\n%d ms\n", time.Since(start).Milliseconds())
	return nil
}
