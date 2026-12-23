# 在安卓手机上安装

[English](phone.md)

需要 64 位 ARM 手机，内存最好 8 GB 以上。请在有网络时先装好。

1. **装两个 App。** [Termux](https://github.com/termux/termux-app/releases)
   从 GitHub 页面下载，不要用 Google Play 版；再装
   [LocalMind](https://github.com/abdulmominsakib/localmind)。
2. **下载模型。** 在 LocalMind 里下载 Gemma 4 E4B（4.6 GB）。内存不到 8 GB 就用
   E2B（2.6 GB）。
3. **下载资料。** 从 [library.kiwix.org](https://library.kiwix.org) 下载 `.zim`
   文件，放进手机的“下载”文件夹。选不带图片的 “nopic” 版，建议先用旅行指南
   Wikivoyage。跳过这步会使用自带的小样本。
4. **启动。** 把安装包下载到“下载”文件夹，在 Termux 里运行：

   ```sh
   termux-setup-storage
   ```

   允许访问存储，然后运行：

   ```sh
   cd ~ && tar xf ~/storage/downloads/wiki-aboard-*.tar.gz && cd wiki-aboard && ./start.sh
   ```

   第一次启动会用 `.zim` 文件生成资料库。用手机浏览器打开
   <http://127.0.0.1:8642>，能看到页面就说明在运行。
5. **连接聊天 App。** 在 LocalMind 的侧边菜单打开 MCP Tools，启用 MCP，打开“新聊天
   默认启用 MCP”，再导入：

   ```json
   {"mcpServers": {"wiki": {"url": "http://127.0.0.1:8642/mcp"}}}
   ```

   然后新建一个聊天。
6. **测试。** 打开飞行模式，问一个问题，并允许它调用工具。每查一次，Termux 里会出现
   一行 `search_wiki`。

以后再用时，打开 Termux 运行 `cd wiki-aboard && ./start.sh`。

## 锁屏后继续运行

手机会为了省电停掉后台程序。请在系统设置的“电池”里，让 Termux 和聊天 App 不受限制地
在后台运行。vivo 手机在“后台耗电管理”里设置，同时允许自启动，并在最近任务里锁定这两个
App。不同系统版本的名称可能不一样。

## 遇到问题

| 现象 | 可以试试 |
|---|---|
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
