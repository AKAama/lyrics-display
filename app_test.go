package main

import (
	"context"
	"io"
	"log"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestConfigReloadUpdatesUnchangedPausedTitle(t *testing.T) {
	store := &configStore{path: filepath.Join(t.TempDir(), "config.json")}
	cfg := defaultConfig()
	var titles []string
	a := &app{
		layoutBuilder: testMenuBarLayout,
		configStore:   store, config: cfg,
		marquee:      marqueeState{text: "短句", slotCells: cfg.slotCells(), dir: 1},
		currentTrack: nowPlaying{State: statePaused},
		titleRenderer: func(title string, width float64, centered bool) {
			titles = append(titles, title)
		},
	}
	a.setTitle("短句")
	for _, width := range []int{8, 40, 18} {
		cfg.SlotWidth = width
		if err := store.save(cfg); err != nil {
			t.Fatal(err)
		}
		if err := a.reloadConfig(); err != nil {
			t.Fatal(err)
		}
		if a.currentConfig().SlotWidth != width || a.marquee.cells() != width*2 {
			t.Fatalf("width limit %d was not applied", width)
		}
		if titles[len(titles)-1] != "♪ 短句" {
			t.Fatalf("title = %q", titles[len(titles)-1])
		}
	}
	if len(titles) != 4 {
		t.Fatalf("expected every resize to render, got %v", titles)
	}
	if err := a.reloadConfig(); err != nil {
		t.Fatal(err)
	}
	if len(titles) != 4 {
		t.Fatal("unchanged config should not redraw")
	}
	if err := os.WriteFile(store.path, []byte(`{"slot_width":`), 0600); err != nil {
		t.Fatal(err)
	}
	if err := a.reloadConfig(); err == nil {
		t.Fatal("expected invalid JSON error")
	}
	if a.currentConfig() != cfg || len(titles) != 4 {
		t.Fatal("invalid edit replaced last valid settings")
	}
	cfg.ShowEmoji = false
	if err := store.save(cfg); err != nil {
		t.Fatal(err)
	}
	if err := a.reloadConfig(); err != nil {
		t.Fatal(err)
	}
	if titles[len(titles)-1] != "短句" {
		t.Fatal("valid settings did not recover after invalid edit")
	}
}

func TestConfigWatcherWorksWithoutPlaybackLoop(t *testing.T) {
	store := &configStore{path: filepath.Join(t.TempDir(), "config.json")}
	cfg := defaultConfig()
	updated := make(chan string, 4)
	a := &app{
		layoutBuilder: testMenuBarLayout,
		configStore:   store, config: cfg,
		logger:        log.New(io.Discard, "", 0),
		marquee:       marqueeState{text: "短句", slotCells: cfg.slotCells(), dir: 1},
		titleRenderer: func(title string, width float64, centered bool) { updated <- title },
	}
	cfg.SlotWidth = 8
	if err := store.save(cfg); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() { defer close(done); a.watchConfig(ctx) }()
	defer func() { cancel(); <-done }()
	select {
	case title := <-updated:
		if title != "♪ 短句" || a.currentConfig().SlotWidth != 8 {
			t.Fatalf("title = %q, config = %+v", title, a.currentConfig())
		}
	case <-time.After(2 * time.Second):
		t.Fatal("settings did not reload without a playback poll")
	}
}

func TestFixedSlotDoesNotAddSpacerGlyphs(t *testing.T) {
	cfg := defaultConfig()
	var title string
	a := &app{
		layoutBuilder: testMenuBarLayout,
		config:        cfg,
		marquee:       marqueeState{slotCells: cfg.slotCells(), dir: 1},
		titleRenderer: func(value string, width float64, centered bool) { title = value },
	}
	a.setTitle("短句")
	cfg.SlotWidth = 100000
	a.applyConfig(cfg)
	if title != "♪ 短句" {
		t.Fatalf("oversized setting added padding: %q", title)
	}
	a.setTitle("这是一行比刚才更长的歌词")
	if title != "♪ 这是一行比刚才更长的歌词" {
		t.Fatalf("longer lyric was not fully shown: %q", title)
	}
	a.setTitle("短句")
	if title != "♪ 短句" {
		t.Fatalf("shorter line retained previous space: %q", title)
	}
}

// Deterministic layout for app-state tests; native font measurement is checked
// separately against AppKit. The width uses the complete song, not its current line.
func testMenuBarLayout(lines []string, fallback, prefix string, slotWidth int) menuBarLayout {
	if len(lines) == 0 {
		lines = []string{fallback}
	}
	width := 0
	for _, line := range lines {
		width = max(width, displayWidth(line))
	}
	cfg := config{SlotWidth: slotWidth}
	cfg.normalize()
	if slotWidth == autoSlotWidth {
		width = min(width, cfg.slotCells())
	} else {
		width = cfg.slotCells()
	}
	layout := menuBarLayout{Centered: slotWidth != autoSlotWidth, Width: float64(width + displayWidth(prefix)), Frames: make(map[string][]string)}
	for _, text := range append(append([]string{}, lines...), fallback) {
		if displayWidth(text) <= width || width == 0 {
			layout.Frames[text] = []string{text}
			continue
		}
		for offset := 0; offset <= displayWidth(text)-width; offset++ {
			layout.Frames[text] = append(layout.Frames[text], sliceByCells(text, offset, width))
		}
	}
	return layout
}

func TestSongWidthStaysFixedAcrossLinesAndScrolling(t *testing.T) {
	cfg := defaultConfig()
	cfg.SlotWidth = 8
	builds := 0
	var widths []float64
	a := &app{
		config:  cfg,
		marquee: marqueeState{slotCells: cfg.slotCells(), dir: 1},
		layoutBuilder: func(lines []string, fallback, prefix string, limit int) menuBarLayout {
			builds++
			return testMenuBarLayout(lines, fallback, prefix, limit)
		},
		titleRenderer: func(title string, width float64, centered bool) { widths = append(widths, width) },
	}
	track := nowPlaying{Track: "song", Artist: "artist", State: statePlaying}
	long := strings.Repeat("字", 30)
	doc := lyricDocument{Lines: []lyricLine{{Text: "短句"}, {Text: long}, {Text: "结尾"}}}
	a.storePlaybackState(track, doc)
	a.setPlaybackTitle(track, doc, "短句")
	firstWidth := widths[len(widths)-1]
	a.setPlaybackTitle(track, doc, long)
	for i := 0; i < 80; i++ {
		a.marquee.holdUntil = time.Time{}
		a.tickMarquee()
	}
	a.setPlaybackTitle(track, doc, "结尾")
	for _, width := range widths {
		if width != firstWidth {
			t.Fatalf("song width jumped: %v", widths)
		}
	}
	if builds != 1 {
		t.Fatalf("layout rebuilt %d times within a song", builds)
	}

	// Paused settings changes still resize immediately.
	a.currentTrack.State = statePaused
	cfg.SlotWidth = 40
	a.applyConfig(cfg)
	if a.lastWidth <= firstWidth {
		t.Fatal("larger limit did not apply while paused")
	}
	cfg.SlotWidth = autoSlotWidth
	a.applyConfig(cfg)
	if a.lastWidth != float64(displayWidth(long)+displayWidth(cfg.titlePrefix())) {
		t.Fatalf("oversized setting reserved space beyond the longest lyric: %v", a.lastWidth)
	}

	// A new source/song with the same current line still updates the native width.
	smaller := lyricDocument{Lines: []lyricLine{{Text: "短句"}, {Text: "结尾"}}}
	previousTitle := a.lastTitle
	a.setPlaybackTitle(track, smaller, "结尾")
	if a.lastTitle != previousTitle || a.lastWidth >= firstWidth {
		t.Fatal("new lyrics did not resize an unchanged title")
	}
	widthWithoutPrefix := a.lastWidth - float64(displayWidth(cfg.titlePrefix()))
	cfg.ShowEmoji = false
	a.applyConfig(cfg)
	if a.lastWidth != widthWithoutPrefix {
		t.Fatal("prefix width was not recalculated")
	}
}

func TestNoLyricsUsesTrackFallbackWidth(t *testing.T) {
	cfg := defaultConfig()
	a := &app{config: cfg, layoutBuilder: testMenuBarLayout, titleRenderer: func(string, float64, bool) {}}
	track := nowPlaying{Track: "Song", Artist: "Artist"}
	fallback := fallbackLine(track.Track, track.Artist)
	a.setPlaybackTitle(track, lyricDocument{}, fallback)
	if a.lastWidth != float64(displayWidth(fallback)+displayWidth(cfg.titlePrefix())) {
		t.Fatal("missing-lyrics fallback width was not reserved")
	}
	a.setTitle("未播放")
	if a.lastWidth >= float64(displayWidth(fallback)+displayWidth(cfg.titlePrefix())) {
		t.Fatal("idle retained the song's width")
	}
}

func TestWidthModeSwitchAppliesWhilePaused(t *testing.T) {
	cfg := defaultConfig()
	var renderedWidth float64
	var centered bool
	a := &app{
		config: cfg, layoutBuilder: testMenuBarLayout,
		titleRenderer: func(_ string, width float64, center bool) { renderedWidth, centered = width, center },
	}
	np := nowPlaying{Track: "song", State: statePaused}
	doc := lyricDocument{Lines: []lyricLine{{Text: "短句"}, {Text: "这句稍长"}}}
	a.storePlaybackState(np, doc)
	a.setPlaybackTitle(np, doc, "短句")
	autoWidth := renderedWidth
	if centered {
		t.Fatal("auto should keep left alignment")
	}
	cfg.SlotWidth = 18
	a.applyConfig(cfg)
	fixedWidth := renderedWidth
	if !centered || fixedWidth <= autoWidth {
		t.Fatal("numeric mode must expand to the requested width and center")
	}
	a.setPlaybackTitle(np, doc, "这句稍长")
	if renderedWidth != fixedWidth || !centered {
		t.Fatal("fixed frame changed across lines")
	}
	a.setPlaybackTitle(nowPlaying{Track: "another"}, lyricDocument{Lines: []lyricLine{{Text: "小"}}}, "小")
	if renderedWidth != fixedWidth {
		t.Fatal("numeric mode must keep its width across songs")
	}
	cfg.SlotWidth = autoSlotWidth
	a.applyConfig(cfg)
	if centered || renderedWidth >= autoWidth {
		t.Fatal("switching back to auto did not fit the new song")
	}
}
