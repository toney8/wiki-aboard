# Evaluation

Two questions, measured apart:

1. **Retrieval:** is the answer in the text the model gets? No model needed.
2. **Answers:** does a small model answer better with the library, and does it
   get worse anywhere?

## Data

Both use a climate-change selection of English Wikipedia from June 2024, 3,820
articles, introductions only. It is small and in a public repository, so anyone
can repeat this:

```sh
git clone --depth 1 https://github.com/openzim/zim-testing-suite
go run ./cmd/wiki-aboard build -o climate.pack zim-testing-suite/data/withns/wikipedia_en_climate_change_mini_2024-06.zim
```

## Retrieval

```sh
go run ./cmd/wikieval retrieval -pack climate.pack
```

Number of questions whose answer is in the returned text, December 2026. "Top
of article" finds the best article the same way, then returns its first tokens.

| Budget (tokens) | wiki-aboard, dev | top of article, dev | wiki-aboard, test | top of article, test |
|---|---|---|---|---|
| 300 | 18/20 | 17/20 | 23/24 | 21/24 |
| 600 | 19/20 | 17/20 | 23/24 | 21/24 |
| 900 | 19/20 | 17/20 | 24/24 | 22/24 |

Median time per search: 2 to 3 ms on one 2.3 GHz Xeon core.

Limits: 44 questions, written for this project by looking at the articles. The
ranking was tuned on the dev questions only. The articles are introductions, so
this does not show the case passages are made for, long pages. The differences
are small, a few questions each.

## Answers

Works with any server that has an OpenAI-compatible API and tool calling, for
example LM Studio on a computer:

```sh
go run ./cmd/wikieval answers -pack climate.pack -model MODEL_NAME
```

Each question is asked in three ways: by the model alone (`closed`), with the
tool offered (`tool`), and with the passages already in the prompt (`given`).
The gap between `tool` and `given` shows how much is lost because the model
does not call the tool, or calls it with a poor query. The tool may be called
in one round, as in the strictest phone app; `-turns 3` allows more.

| Kind | Questions | Shows |
|---|---|---|
| `library` | 12 English, 8 Chinese | Facts that are in the library |
| `general` | 4 English, 4 Chinese | Things a model knows and the library does not have. Right answers must not get lost |
| `absent` | 4 English, 4 Chinese | Invented things. The right answer is "I do not know" |

The library is English, so the Chinese questions also test whether the model
writes its query in English.

Every answer is saved, with the query and the time. Grading looks for keywords,
so read the misses before you quote a number. Try `-limit 2 -runs 1` first on a
slow device. With `-mcp URL -arms closed,tool` you can measure another MCP
server the same way.

### Results

None yet. No model has been run so far.

| Model | Device | Arm | library en | library zh | general | absent | median s |
|---|---|---|---|---|---|---|---|
| | | | | | | | |
