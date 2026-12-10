# lyrics-display v0.2.3

这次更新修复歌词一直搜不到的问题：Apple Music 本地缓存读取从未成功，在线源对中文歌匹配不准。

## Apple Music 缓存歌词（重要修复）

之前读取 Music.app 本地歌词缓存的代码从未成功过——日志里那句「Apple Music 歌词缓存为空，请在「音乐」里打开一次歌词面板」是误导，缓存一直都在，只是代码看不见。原因是代码假设的缓存格式与实际不符，三处都已修正：

- 查询条件从 `ttmlLyrics` 改为 `syllable-lyrics`，匹配 Music.app 实际缓存的 AMP catalog 请求。
- 歌曲 ID 现在能从 `filter[equivalents]=` 中提取；旧正则只认 `?id=`，对当前请求返回空值。
- 解析 Apple Music API 的真实结构，歌词位于 `relationships.syllable-lyrics` 下的 `ttmlLocalizations`。

**效果**：只要你在「音乐」里打开过歌词面板，本机缓存的官方时间轴歌词就能直接使用，不再依赖网络。匹配时优先采用缓存自带的歌曲信息，减少一次 iTunes 查询。

## 在线歌词匹配更准

- **LRCLIB 模糊兜底**：精确查询落空时改用自由文本搜索，中文歌不再直接判空。
- **时长校验**：模糊搜索会返回大量同名翻唱，仅凭歌名匹配会选错（例如把《恋人》匹配到同名日文歌）。现在要求歌手吻合或时长与实际播放一致（容差 3 秒）才采纳，**宁可无词也不给错词**。
- **网易云失败快速短路**：检测到连接失败后 10 分钟内不再重试，换歌时不再每次白等 2.5 秒。

## 其他

- 清理已不再使用的 iTunes 查询代码。

## 安装与升级

- **Apple Silicon Mac**：下载下方 `lyrics-display-0.2.3.dmg`，退出旧版后，将 app 拖入「应用程序」替换，再启动。
- **Homebrew**（Apple Silicon / Intel，本机源码编译）：

```bash
brew update
brew upgrade akaama/lyrics-display/lyrics-display
brew services restart akaama/lyrics-display/lyrics-display
```

安装包沿用 ad-hoc 签名，尚未进行 Apple 公证；首次打开可能需要通过系统的打开确认。

## 验证

- `go test -race ./...`、`go vet ./...`、`gofmt` 全部通过
- Apple Music 缓存实测：恋人 36 行、漩涡 43 行、失眠飞行 44 行、王招君 46 行，未缓存的歌曲正确未命中
- 在线源实测：网易云与 LRCLIB 对中文歌、英文歌均能正确匹配；无时长信息时正确拒绝模糊匹配
