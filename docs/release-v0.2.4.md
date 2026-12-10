# lyrics-display v0.2.4

这次更新解决两个问题：下载的 app 会被 Gatekeeper 拦截，以及本地已有缓存的歌词要等好几秒才出来。

## 安装包已签名公证（重要）

之前发布的是 ad-hoc 签名（`TeamIdentifier=not set`），任何非构建机的 Mac 首次打开都会弹「Apple 无法验证"lyrics-display.app"是否包含可能危害 Mac 安全或泄漏隐私的恶意软件」。

现在：

- 用 **Developer ID Application** 签名，开启 **Hardened Runtime** 和安全时间戳
- `.app` 与 DMG **分别提交 Apple 公证并装订票据**，从 DMG 拖出的 app 离线也能通过校验
- 装订用的是 app 本体的票据，只公证 DMG 的话拖出来的 app 断网仍会被拦

**效果**：下载后双击直接打开，不再需要去「系统设置 → 隐私与安全性」里点「仍要打开」。

## 本地缓存歌词秒出

之前每换一首歌，代码都会先发 4 个串行 iTunes 请求（cn / hk / tw / us，实测 1–9 秒）才去读本地缓存。而缓存里的 Apple Music catalog 数据本来就自带歌名、歌手、时长，24 条缓存全部如此——这个网络请求是纯浪费。

现在先用缓存自带元数据本地匹配，达标就直接返回；匹配不上才发 iTunes 请求兜底。

**效果**：已缓存的歌约 **36ms** 出词（原来约 2 秒），快了 50 倍以上。

快路径的匹配门槛刻意比慢路径更严（380 vs 200）。因为 iTunes 命中会额外加 80+ 分，没有这层加成时「仅歌名相同」的同名翻唱会混进来——这正是之前在线匹配踩过的坑。

## 中文系统的权限提示

macOS 中文环境拒绝自动化授权时返回的是 `发生权限违例 (-10004)`，而代码只识别英文措辞和 `-1743`，导致用户点了「不允许」后，app 只显示「未获取到 Apple Music 状态」，不会引导去开权限。

现在同时识别中英文措辞与两个错误码（`-1743` 需要用户同意 / `-10004` 不被允许发送 Apple Event），并在状态栏提示打开自动化权限设置。

## 安装窗口

DMG 打开后是项目自带的浅蓝渐变 + 音符旋律线背景，图标分列左右，工具栏与侧栏已隐藏。

## 安装与升级

- **Apple Silicon Mac**：下载下方 `lyrics-display-0.2.4.dmg`，退出旧版后，将 app 拖入「应用程序」替换，再启动。
- **Homebrew**（Apple Silicon / Intel，本机源码编译）：

```bash
brew update
brew upgrade akaama/lyrics-display/lyrics-display
brew services restart akaama/lyrics-display/lyrics-display
```

首次启动会请求控制「音乐」的自动化权限，点「好」即可。

## 验证

- `go test -race ./...`、`go vet ./...`、`gofmt` 全部通过
- 公证：`.app` 与 DMG 两次提交均 `Accepted`，票据装订并校验成功
- Gatekeeper：DMG 与 app 均 `accepted / Notarized Developer ID`；手动加 `com.apple.quarantine` 模拟下载后仍 `accepted`，双击无拦截弹窗
- Apple Events 权限实测：清空日志重启公证版，Music 运行中每秒轮询，日志零权限错误（旧 ad-hoc 版历史上有 7 次失败）
- 缓存快路径实测：命中 36ms 返回 46 行歌词；未命中 2.3s 走 iTunes 兜底并正确返回未命中
- 阈值测算：完全匹配 525 分通过；同名翻唱 325 分被拦下落慢路径
