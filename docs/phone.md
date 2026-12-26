# Set up on an Android phone

[中文](phone.zh.md)

You need a 64-bit ARM phone. For the model, 8 GB of memory or more is a good
idea. We have tried these steps on one phone so far. Do all of this before you
lose the network.

1. **Install two apps.** [Termux](https://github.com/termux/termux-app/releases)
   from its GitHub page, not from Google Play, and
   [LocalMind](https://github.com/abdulmominsakib/localmind).
2. **Get a model.** In LocalMind, download Gemma 4 E2B Instruct (2.6 GB). This
   is the one we have tried. E4B Instruct (4.6 GB) is larger and needs more
   memory.
3. **Get a library.** From [library.kiwix.org](https://library.kiwix.org),
   download a `.zim` file into the phone's Downloads folder, not into a folder
   inside it. Pick "nopic". Wikivoyage is a good start. Skip this to try the
   small sample.
4. **Start the server.** With the phone's browser, download
   `wiki-aboard-phone.tgz` from the
   [latest release](https://github.com/toney8/wiki-aboard/releases/latest).
   In Termux:

   ```sh
   termux-setup-storage
   ```

   Allow access, then:

   ```sh
   cd ~ && tar xzf "$(find ~/storage/downloads/ -name 'wiki-aboard-phone*' | head -n 1)" && cd wiki-aboard && ./start.sh
   ```

   This also finds the file in a folder inside Downloads, where some phones put
   files sent from a computer. If it was downloaded twice, delete the older one
   first.

   The first start builds the library from the `.zim` files.
   <http://127.0.0.1:8642> in the phone's browser shows whether it runs.
5. **Connect the chat app.** In LocalMind, open MCP Tools in the side menu,
   enable MCP, turn it on for new chats and import:

   ```json
   {"mcpServers": {"wiki": {"url": "http://127.0.0.1:8642/mcp"}}}
   ```

   Start a new chat.
6. **Test it.** Put LocalMind and Termux in split screen, then ask a question.
   Allow the tool call. Termux shows a `search_wiki` line for every lookup.
   In our test the model, the search and the library were all on the phone,
   with no cloud service, and it worked in airplane mode. Try that on your
   phone too, before your trip.

Next time, open Termux and run `cd wiki-aboard && ./start.sh`.

## If the connection fails with Termux in the background

On the phone we tried, LocalMind often could not connect while Termux was in
the background: first a connection error, then a timeout after 10 seconds. In
split screen the search worked. The likely reason is that the phone freezes
Termux in the background to save power, but we have not proven that.

- **What worked:** keep both apps on the screen, in split screen.
- **Worth a try, not confirmed yet:** in the system settings, under Battery, let
  Termux and the chat app run in the background without limits. Allow autostart
  and lock both apps in the list of recent apps. If Termux's notification
  offers "Acquire wakelock", tap it. Names differ between phones.

## After the screen was locked

On the phone we tried, it still worked after the screen was locked. Other
phones may stop it. If the server has stopped, run it again in Termux:

```sh
cd ~/wiki-aboard && ./start.sh
```

## If something is wrong

| You see | Try |
|---|---|
| "Connection error" or a timeout in the chat app | Use split screen, see above |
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
