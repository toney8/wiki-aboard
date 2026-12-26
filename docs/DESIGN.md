# Design

The goal: the chat app on a phone stays useful with no network. The model and
the chat app exist already. What is missing is a way to look things up.

## What a phone allows

| Limit | What follows |
|---|---|
| Around 4,000 tokens of context by default | A result has a hard budget, 900 tokens by default |
| Some apps offer the model tools only once per question | One tool that returns text, not titles |
| Every tool definition is sent with every message | One short definition, checked by a test (700 bytes at most) |
| Android stops programs in the background | Little memory, fast start, wake lock in `start.sh` |
| No compiler and no Python on the phone | One static Go binary, no CGO |

The one-call limit comes from reading the source of LocalMind
(`on_device_chat_service.dart`, December 2026). The other apps I read allow
more calls.

## Parts

    .zim file ──build──► library.pack ──serve──► http://127.0.0.1:8642/mcp

| Package | Does |
|---|---|
| `internal/zim` | Reads `.zim` files |
| `internal/extract` | Turns a wiki page into passages of plain text |
| `internal/textnorm` | Folds case, accents and Chinese variants; splits words |
| `internal/pack` | Builds and searches the library (SQLite, FTS5) |
| `internal/server` | The MCP tool |
| `cmd/wikieval` | The evaluation |

## Decisions

**Build a pack first, instead of searching the `.zim` directly.** The index
inside a `.zim` finds pages. A phone model needs the right paragraph. A pack
holds passages, each with its section path, so a fact deep in a long article
can be found. Cost: a build step and extra storage. A synthetic library of
30,000 pages took 43 s on one server core and gave a 222 MB pack.

**Our own `.zim` reader.** The official library, libzim, is C++ and GPL. It
would mean a C toolchain for Android and a GPL program. Reading is a small part
of the format. Cost: old files compressed with XZ are refused. The reader was
checked against libzim on a real file: 20,565 of 20,565 entries were the same.

**Words, not vectors.** BM25 needs no second model in memory and no hours of
embedding on a phone. Cost: a question in other words than the article can
miss, and languages do not cross. The model writes the query, which helps with
both.

**Chinese as pairs of characters.** SQLite's own tokenizers do not split
Chinese into words. Pairs work without a dictionary. Traditional characters are
mapped to Simplified ones for searching only; the text stays as written.

**Titles count extra.** If the question names an article or a redirect to it,
that article's passages get a bonus. The longest name wins, so "New York City"
beats "New York".

**HTTP on localhost, not only stdio.** Android apps cannot start each other's
programs, so the chat app connects to a port. The server listens on 127.0.0.1
only and refuses requests with a foreign Host header, so a web page in the
phone's browser cannot use it through DNS rebinding. `-stdio` is there for
desktop apps and for chat apps with their own Linux.

**Drop a leading program path.** Some Termux versions start programs through
Android's linker64, and Go then sees the program's own path as the first
argument. The first build stopped at that on a real phone and only printed its
help. `dropLoaderArg` in `cmd/wiki-aboard` removes the path.

**Let the model answer what the library does not have.** An empty result tells
the model to say so, then to answer only what it is sure of. A plain "do not
guess" could make it refuse questions it knows. The evaluation has general
questions and questions about invented things to watch both sides.

## Ranking

The constants in `internal/pack/search.go` were set on the 20 `dev` questions
in `eval/retrieval`. The 24 `test` questions were not used for that. Before you
change a constant, run

    go run ./cmd/wikieval retrieval -pack climate.pack -v

and compare both splits.

## Not done, on purpose

- An app of our own. Chat apps already exist, and several speak MCP.
- Pictures, maps and full-page reading.
- A second tool. Each one costs context on every message.
