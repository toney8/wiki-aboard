# Set up on an Android phone

[中文](phone.zh.md)

You need a 64-bit ARM phone. For the model, 8 GB of memory or more is a good
idea. Do all of this before you lose the network.

1. **Install two apps.** [Termux](https://github.com/termux/termux-app/releases)
   from its GitHub page, not from Google Play, and
   [LocalMind](https://github.com/abdulmominsakib/localmind).
2. **Get a model.** In LocalMind, download Gemma 4 E4B (4.6 GB), or E2B
   (2.6 GB) if the phone has less than 8 GB of memory.
3. **Get a library.** From [library.kiwix.org](https://library.kiwix.org),
   download a `.zim` file into the phone's Downloads folder. Pick "nopic".
   Wikivoyage is a good start. Skip this to try the small sample.
4. **Start the server.** Download the release into Downloads. In Termux:

   ```sh
   termux-setup-storage
   ```

   Allow access, then:

   ```sh
   cd ~ && tar xf ~/storage/downloads/wiki-aboard-*.tar.gz && cd wiki-aboard && ./start.sh
   ```

   The first start builds the library from the `.zim` files.
   <http://127.0.0.1:8642> in the phone's browser shows whether it runs.
5. **Connect the chat app.** In LocalMind, open MCP Tools in the side menu,
   enable MCP, turn it on for new chats and import:

   ```json
   {"mcpServers": {"wiki": {"url": "http://127.0.0.1:8642/mcp"}}}
   ```

   Start a new chat.
6. **Test it.** Airplane mode on, then ask a question. Allow the tool call.
   Termux shows a `search_wiki` line for every lookup.

Next time, open Termux and run `cd wiki-aboard && ./start.sh`.

## Keep it running with the screen off

Phones stop background programs to save power. In the system settings, under
Battery, let Termux and the chat app run in the background without limits. On
vivo, that is "Background power consumption management"; allow autostart too,
and lock both apps in the list of recent apps. Names differ between versions.

## If something is wrong

| You see | Try |
|---|---|
| The browser page does not open | Is Termux still running? Start it again |
| "This phone cannot run the program" | The phone is 32-bit, or send us the error |
| The model never searches | Is MCP on for this chat? Ask "search the wiki for ..." |
| Answers are cut off | Raise the context size in the chat app, or start with `./start.sh -tokens 600` |
| A new library is not used | Delete `library.pack` and start again |

## Other chat apps

From reading their source; not tested yet.

- **Blorple:** connects the same way.
- **Knotwork:** connects the same way after you allow plain HTTP.
- **Aether, Operit:** bring their own Linux and can start the server
  themselves, without Termux. Use the `wiki-aboard-linux` program with
  `serve -stdio library.pack`.
