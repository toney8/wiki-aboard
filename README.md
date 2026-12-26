# wiki-aboard

Offline Wikipedia for the AI chat app on your phone.

Small models that run on a phone get facts wrong, and on a ship or a plane you
cannot look anything up. wiki-aboard is a small MCP server that runs on the
same phone. The chat app asks it, it searches a Wikipedia or Wikivoyage file on
the phone, and the model answers from the passages it gets back. Nothing leaves
the phone.

[中文安装步骤](docs/phone.zh.md) · [Phone setup](docs/phone.md) · [Design](docs/DESIGN.md) · [Evaluation](eval/README.md)

> **Status:** [v0.1.0](https://github.com/toney8/wiki-aboard/releases/tag/v0.1.0)
> is the first release. So far it has been tested on one Android phone, with
> Gemma 4 E2B in LocalMind and Termux side by side in split screen. The model,
> the search and the library were all on the phone, with no cloud service. It
> worked in airplane mode and after the screen was locked. With Termux in the
> background, not in split screen, the connection often failed there.

<img src="docs/images/phone-split-screen.jpg" width="320" alt="Split screen on an Android phone. Above, LocalMind answers a question about historical European cities after a search_wiki call. Below, Termux shows the server and the search, 6 passages in 108 ms.">

## Quick start on Android

You need [Termux](https://github.com/termux/termux-app/releases) and a chat app
that runs a model on the phone and speaks MCP, such as
[LocalMind](https://github.com/abdulmominsakib/localmind).

1. Download `wiki-aboard-phone.tgz` from the
   [latest release](https://github.com/toney8/wiki-aboard/releases/latest),
   unpack it in Termux and run `./start.sh`. With no library yet, it uses a
   small sample.
2. In the chat app, add the MCP server `http://127.0.0.1:8642/mcp`.
3. Put both apps in split screen and ask something.

For your own library, put `.zim` files from
[library.kiwix.org](https://library.kiwix.org) into the Downloads folder before
the first start. The travel guide Wikivoyage without pictures is about 44 MB in
Chinese and 266 MB in English. [Phone setup](docs/phone.md) has every step,
with battery settings.

## On a computer

```sh
go install github.com/toney8/wiki-aboard/cmd/wiki-aboard@latest
wiki-aboard build -o library.pack wikivoyage_en_all_nopic.zim
wiki-aboard serve library.pack
```

For apps that start MCP servers themselves, such as LM Studio:

```json
{"mcpServers": {"wiki": {"command": "wiki-aboard", "args": ["serve", "-stdio", "/path/to/library.pack"]}}}
```

## What makes it fit a phone

- **One tool, one call.** `search_wiki` returns the passages themselves, not a
  list of titles to open next. Some phone apps let the model call a tool only
  once per question.
- **A fixed budget.** A result is about 900 tokens at most, since phone models
  often work with 4,000. The tool definition is about 540 bytes.
- **Passages, not page tops.** Tables, exponents and formulas are kept, and
  long articles are searched to the end.
- **English and Chinese.** Traditional and Simplified Chinese find each other.
- **One file, no setup.** A single Go program with no C libraries. It needs no
  Python, no embedding model and no GPU.

## Measured so far

With 44 questions on 3,820 climate-change articles (introductions only), the
answer was in the returned text for 43 at 900 tokens. Taking the top of the
best article instead gave 39. A search took 2 to 3 ms on a 2.3 GHz Xeon. The
one search in the screenshot took 108 ms on the phone, with 10,499 articles.

The questions were written for this project, and this says nothing yet about how much better a
model answers. [eval/README.md](eval/README.md) has the tables, the limits and
the commands to run it on your own model.

## Similar projects

- [mcp-offline-wikipedia](https://github.com/Rome-NotBeepBoop/mcp-offline-wikipedia):
  the project I used first, in LM Studio on a Mac. It is where the idea comes
  from. wiki-aboard is written from scratch and shares no code with it.
- [openzim-mcp](https://github.com/cameronrye/openzim-mcp) and
  [Zimi](https://github.com/epheterson/Zimi): far more features, for a computer
  or a home server.
- [zim-mcp](https://github.com/gordonbrander/zim-mcp): a server in Rust with a
  published test of a 4B model with and without it.
- [Nomad Pocket](https://github.com/franlindebl/nomad-pocket) and
  [Commonplace](https://github.com/0xPD33/commonplace): complete phone apps
  with the model and the encyclopedia built in. Choose one of these if you want
  a single app and do not need your own chat app.

## Limits

- It reads `.zim` files made since about 2021 (zstd). Older ones are refused.
- Search is by words, so a question in one language does not find text in the
  other. The tool tells the model which language to search in.
- iPhone: iOS stops servers in the background, so this does not work there.

## License

MIT for the code. Wikipedia and Wikivoyage text is under CC BY-SA 4.0 and
belongs to its authors; see [NOTICE](NOTICE) before you share a library file.
