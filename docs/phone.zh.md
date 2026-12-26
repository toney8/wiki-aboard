# 在安卓手机上安装

[English](phone.md)

需要 64 位 ARM 手机，内存最好 8 GB 以上。目前只在一部手机上试过。
请在有网络时先装好。

1. **装两个 App。** [Termux](https://github.com/termux/termux-app/releases)
   从 GitHub 页面下载，不要用 Google Play 版；再装
   [LocalMind](https://github.com/abdulmominsakib/localmind)。
2. **下载模型。** 在 LocalMind 里下载 Gemma 4 E2B Instruct（2.6 GB），这是我们试过的
   模型。E4B Instruct（4.6 GB）更大，需要更多内存。
3. **下载资料。** 从 [library.kiwix.org](https://library.kiwix.org) 下载 `.zim`
   文件，直接放进手机的“下载”文件夹，不要放在里面的子文件夹。选不带图片的 “nopic”
   版，建议先用旅行指南 Wikivoyage。跳过这步会使用自带的小样本。
4. **启动。** 用手机浏览器从
   [最新版本](https://github.com/toney8/wiki-aboard/releases/latest)下载
   `wiki-aboard-phone.tgz`，然后在 Termux 里运行：

   ```sh
   termux-setup-storage
   ```

   允许访问存储，然后运行：

   ```sh
   cd ~ && tar xzf "$(find ~/storage/downloads/ -name 'wiki-aboard-phone*' | head -n 1)" && cd wiki-aboard && ./start.sh
   ```

   有些手机会把电脑传来的文件放进“下载”里的子文件夹，这条命令也能找到。如果下载过两次，
   请先删掉旧的那个。

   第一次启动会用 `.zim` 文件生成资料库。用手机浏览器打开
   <http://127.0.0.1:8642>，能看到页面就说明在运行。
5. **连接聊天 App。** 在 LocalMind 的侧边菜单打开 MCP Tools，启用 MCP，打开“新聊天
   默认启用 MCP”，再导入：

   ```json
   {"mcpServers": {"wiki": {"url": "http://127.0.0.1:8642/mcp"}}}
   ```

   然后新建一个聊天。
6. **测试。** 把 LocalMind 和 Termux 分屏显示，问一个问题，并允许它调用工具。每查一次，
   Termux 里会出现一行 `search_wiki`。我们测试时，模型、检索和资料库都在手机上运行，没有
   使用云服务，在飞行模式下也能用。出发前，请在你的手机上也打开飞行模式试一次。

以后再用时，打开 Termux 运行 `cd wiki-aboard && ./start.sh`。

## Termux 在后台时连不上

在我们试过的手机上，Termux 在后台时，LocalMind 经常连不上：先是连接错误，后来是等 10 秒后
超时。分屏时可以正常查到。原因很可能是手机为了省电冻结了后台的 Termux，但还没有证实。

- **确认有效：** 分屏，让两个 App 同时显示。
- **可以试试，还没有确认：** 在系统设置的“电池”里，让 Termux 和聊天 App 不受限制地在后台
  运行，同时允许自启动，并在最近任务里锁定这两个 App。如果 Termux 的通知里有
  “Acquire wakelock”，点一下。不同手机的名称可能不一样。

## 锁屏以后

在我们试过的手机上，锁屏后仍然可以用。其他手机可能会停掉它。如果服务停了，在 Termux 里
重新运行：

```sh
cd ~/wiki-aboard && ./start.sh
```

## 遇到问题

| 现象 | 可以试试 |
|---|---|
| 聊天 App 提示连接错误或超时 | 用分屏，见上文 |
| 浏览器页面打不开 | 看 Termux 是否还在运行，重新启动 |
| 提示 “This phone cannot run the program” | 手机可能是 32 位的，或把错误信息发给我们 |
| 模型从不查资料 | 确认这个聊天启用了 MCP，或直接说“查一下维基：……” |
| 回答不完整 | 在聊天 App 里调大上下文，或用 `./start.sh -tokens 600` 启动 |
| 新资料没有生效 | 删除 `library.pack` 后重新启动 |

## 其他聊天 App

以下只看过源代码，还没有测试。

- **Blorple：** 连接方法相同。
- **Knotwork：** 允许明文 HTTP 后，连接方法相同。
- **Aether、Operit：** 自带 Linux 环境，可以自己启动服务，不需要 Termux。使用
  `wiki-aboard-linux`，参数为 `serve -stdio library.pack`。
