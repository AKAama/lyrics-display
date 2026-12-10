# Changelog

## v0.2.4

Notarized builds that open without a Gatekeeper warning, and cached lyrics that show up immediately.

### Fixed

- Sign with Developer ID, enable the Hardened Runtime and notarize both the app and the DMG, so a downloaded copy opens without the "Apple cannot verify" warning
- Recognize the Simplified Chinese Apple Events denial (`发生权限违例`, -10004), so declining the automation prompt now points at the permission settings instead of showing a generic error
- Match the error codes exactly (`-1743` / `-10004`) rather than the bare `1743`, which could misread an unrelated failure as a permission problem

### Changed

- Read the Apple Music cache before searching iTunes: the cached catalog payload already carries the song metadata, so a cached track resolves in ~36ms instead of ~2s
- Keep the iTunes search as a fallback only, since it is four sequential storefront requests taking 1-9s
- Require a stricter score to match on cached metadata alone, so a same-titled cover falls through to the iTunes lookup instead of being picked

### Added

- Styled DMG installer window with the project artwork, written straight into the image by dmgbuild (no Finder automation permission needed)
- Fall back to App Store Connect API credentials when the keychain profile cannot be read

## v0.2.3

Apple Music cache lyrics that actually load, and safer online matching.

### Fixed

- Read the Apple Music lyric cache from the `syllable-lyrics` request Music.app actually stores; the previous `ttmlLyrics` filter matched nothing
- Extract the song id from `filter[equivalents]=`; the old pattern only recognised `?id=` and returned an empty id
- Parse the cached AMP catalog payload, where the TTML document lives under `relationships.syllable-lyrics`
- Match LRCLIB free-text results only when the artist agrees or the duration is within 3 seconds, so a same-titled cover is never shown instead of no lyrics

### Added

- Fall back to LRCLIB free-text search when the exact artist filter returns nothing
- Skip NetEase for 10 minutes after a connection failure instead of waiting the full attempt budget on every track
- Use the song attributes already stored in the cache, removing an iTunes lookup per cached entry

### Changed

- Removed the unused iTunes song lookup helpers

## v0.2.2

Song-stable lyric sizing, first-run setup, and release reminders.

### Added

- `slot_width: "auto"` (default for new configs): size to the widest lyric line in the song, capped at 40 CJK character widths, and keep the frame fixed during line changes and scrolling
- First-run setup guide with shortcuts to open Music and Automation settings; setup help remains available in the menu
- Automatic checks for stable GitHub releases, one reminder per version, and a manual check-for-updates action
- `check_updates` configuration and CLI option to disable automatic update checks

### Changed

- Numeric `slot_width` values reserve a fixed width (8–40 CJK character widths) with centered text; existing numeric configs retain their value
- Reload configuration within approximately 250 ms, including while paused or fetching lyrics
- Measure lyric frames with the actual menu bar font and preserve composed characters while scrolling

### Fixed

- Avoid oversized empty slots in auto mode and frame resizing between lyric lines
- Detect denied Music Automation permission explicitly and provide a settings shortcut
- Keep onboarding and update reminder state separate from the user's configuration

### Notes

- Either app launch order works: lyrics-display connects when Music becomes available
- Updates link to release notes and downloads; installation remains manual
- Existing users who want automatic sizing should set `slot_width` to `"auto"`

## v0.2.1

Bug-fix release for AppleScript playback parsing, lyric source switching, and menu bar sizing.

### Fixed

- Accept AppleScript playback positions that use a comma as the decimal separator
- Continue trying alternative lyric candidates when one online source fails
- Add detailed logs for lyric source switching and reload failures
- Keep the configured `slot_width` consistent between marquee rendering and the menu bar item width

## v0.2.0

Apple Music lyrics, native app packaging, and menu bar slot polish.

### Added

- Prefer Apple Music built-in lyrics when they contain a timeline, then fall back to NetEase
- Fall back to LRCLIB when NetEase is blocked or returns no timed lyrics
- Use unsynced Music lyrics when no timed source is available
- Menu action to switch from built-in lyrics to online lyrics, and back
- Menu action to reload lyrics for the current track
- Configurable menu bar slot width via `slot_width`
- Keep the menu bar lyric slot at a fixed pixel width while scrolling mixed Chinese/English lines, without rewriting Latin letters as fullwidth glyphs
- Read official Apple Music timed lyrics from Music.app's local TTML cache
- Native `.app` / DMG packaging for drag-and-drop install
- `--service` mode so Homebrew services can be stopped from the menu bar

### Fixed

- Empty lyric misses are no longer cached, so a failed first fetch cannot stick forever
- The source menu stays usable after a miss, with retry and candidate switching
- Quitting from the menu while launched by `brew services` now unloads the LaunchAgent instead of being restarted by `keep_alive`

## v0.1.3

Configuration workflow cleanup release.

### Changed

- Simplified the menu bar menu by removing direct emoji and offset toggles
- Moved advanced customization back to the config file as the primary editing path
- Added a menu action to reveal the config file directly in Finder

### Notes

- Day-to-day controls stay lightweight in the menu bar
- Emoji and lyric offset are still supported, but are now intended to be edited through the config file

## v0.1.2

Lyric source correction release.

### Added

- Manual menu action to switch to the next lyric source candidate
- Candidate tracking so users can cycle through alternative NetEase matches for the current song
- Source status text showing the current candidate position

### Notes

- This release is focused on fixing wrong lyric matches without requiring a full re-search
- If the first search result is inaccurate, users can now correct it directly from the menu bar

## v0.1.1

Configuration and quality-of-life release.

### Added

- Persistent config file support
- CLI helper commands for `status`, `config`, and `offset`
- Menu controls for lyric offset adjustments
- Emoji prefix toggle and custom prefix support
- Manual lyric source switching across search candidates
- Homebrew background service support

### Notes

- If launched through `brew services`, quitting from the menu only exits the current process; use `brew services stop akaama/lyrics-display/lyrics-display` to fully stop it
- Menu bar font and text color remain controlled by macOS and are not configurable in this build

## v0.1.0

Initial public release.

### Added

- Real-time Apple Music lyric display in the macOS menu bar
- Apple Music playback polling through AppleScript
- Timed lyric fetching from NetEase Music
- LRC parsing and current-line matching
- In-memory lyric cache by track and artist
- Fallback display for songs without synced lyrics
- `LYRICS_OFFSET_MS` support for manual sync tuning
- `--help` and `--version` command support
- Homebrew Formula for installation

### Notes

- macOS will ask for Automation permission to control `Music` on first run
- Lyric matching quality depends on NetEase Music search results
- Some songs with alternate naming like `Live` or `Remastered` may not match perfectly
