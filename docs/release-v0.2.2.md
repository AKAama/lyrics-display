# lyrics-display v0.2.2

这次更新解决歌词框宽度与留白问题，并加入首次使用引导和新版本提醒。

## 歌词宽度双模式

- **`"slot_width": "auto"`**：按整首歌词最宽一行的实际字体宽度固定，歌词靠左；同一首歌的长短句切换和滚动不会改变框宽。保留 40 个汉字宽度上限，超长文字滚动显示。
- **`"slot_width": 18`**：按指定数值固定歌词框宽度，文字居中，短句两侧留白。数字范围为 8–40，换歌也保持该宽度。
- 保存配置后约 250 毫秒自动生效，暂停播放或获取歌词时也可切换。
- 按真实字体宽度生成滚动内容，避免中英文混排提前截断，并保留 emoji 和组合字符。

新配置默认使用 `"auto"`。**已有数字配置不会自动迁移，会采用固定宽度居中模式。** 要启用自动宽度，请修改配置，或执行：

```bash
lyrics-display config set slot-width auto
```

## 首次使用与权限

- 首次运行显示使用引导，提供「打开音乐」「权限设置」入口。
- 菜单可随时重新打开引导或进入自动化权限设置。
- 拒绝控制「音乐」的权限后，会明确提示授权问题；授权后自动恢复。
- 无需固定启动顺序，可以先打开歌词 app，再打开「音乐」。

## 新版本提醒

- 后台检查本项目的 GitHub 正式发行版，成功检查后 24 小时内不重复自动请求。
- 同一个版本只自动提醒一次，菜单支持手动检查并打开更新页面。
- 断网或限流不影响歌词；失败的后台请求最多每小时重试一次。
- 更新需要手动下载安装。可用 `lyrics-display config set check-updates off` 关闭自动检查。

## 安装与升级

- **Apple Silicon Mac**：下载下方 `lyrics-display-0.2.2.dmg`，退出旧版后，将 app 拖入「应用程序」替换，再启动。
- **Homebrew**（Apple Silicon / Intel，本机源码编译）：

```bash
brew update
brew upgrade akaama/lyrics-display/lyrics-display
brew services restart akaama/lyrics-display/lyrics-display
```

安装包沿用 ad-hoc 签名，尚未进行 Apple 公证；首次打开可能需要通过系统的打开确认。

## 验证

- `go test -race ./...`、`go vet ./...`
- macOS 原生菜单栏宽度、居中/左对齐、模式切换和滚动帧验证
- 配置兼容、热重载、权限拒绝与恢复、更新版本比较及接口错误处理测试
