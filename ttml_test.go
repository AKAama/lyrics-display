package main

import (
	"context"
	"testing"
	"time"
)

func TestParseTTMLLineTimed(t *testing.T) {
	raw := `<tt xmlns="http://www.w3.org/ns/ttml" itunes:timing="Line"><body>
<p begin="21.211" end="26.871" itunes:key="L1">已经为了变得更好去掉锋芒</p>
<p begin="00:00:29.294" end="35.157"><span begin="29.294">一不小心</span><span>成了你的倾诉对象</span></p>
</body></tt>`
	lines := parseTTML(raw)
	if len(lines) != 2 {
		t.Fatalf("len=%d", len(lines))
	}
	if lines[0].Text != "已经为了变得更好去掉锋芒" {
		t.Fatalf("line0=%q", lines[0].Text)
	}
	if lines[0].At != 21211*time.Millisecond {
		t.Fatalf("at0=%s", lines[0].At)
	}
	if lines[1].Text != "一不小心成了你的倾诉对象" {
		t.Fatalf("line1=%q", lines[1].Text)
	}
	if lines[1].At != 29294*time.Millisecond {
		t.Fatalf("at1=%s", lines[1].At)
	}
}

func TestParseTTMLClockFormats(t *testing.T) {
	cases := map[string]time.Duration{
		"12.5":       12500 * time.Millisecond,
		"00:12.160":  12160 * time.Millisecond,
		"00:00:01.5": 1500 * time.Millisecond,
		"1:02":       62 * time.Second,
		"3.0s":       3 * time.Second,
	}
	for raw, want := range cases {
		got, err := parseTTMLClock(raw)
		if err != nil {
			t.Fatalf("%s: %v", raw, err)
		}
		if got != want {
			t.Fatalf("%s: got %s want %s", raw, got, want)
		}
	}
}

func TestAppleSongIDFromURL(t *testing.T) {
	legacy := "https://se2.itunes.apple.com/WebObjects/MZStoreElements2.woa/wa/ttmlLyrics?id=200476335&l=zh_CN&itre=0"
	if got := appleSongIDFromURL(legacy); got != "200476335" {
		t.Fatalf("legacy: got %q", got)
	}

	// Music.app now caches the AMP catalog call, which carries the song id in
	// filter[equivalents]= rather than ?id=.
	cases := map[string]string{
		"https://amp-api.music.apple.com/v1/catalog/cn/songs?filter%5Bequivalents%5D=1726892625&art%5Burl%5D=c,f&include=syllable-lyrics": "1726892625",
		"https://amp-api.music.apple.com/v1/catalog/cn/songs?filter[equivalents]=905226310&include=syllable-lyrics":                       "905226310",
		"https://amp-api.music.apple.com/v1/catalog/cn/songs/297994412/syllable-lyrics":                                                   "297994412",
	}
	for raw, want := range cases {
		if got := appleSongIDFromURL(raw); got != want {
			t.Fatalf("got %q want %q for %s", got, want, raw)
		}
	}
}

func TestReadAppleCachedLyricsFromCatalogPayload(t *testing.T) {
	entry := appleCacheEntry{
		RequestKey: "https://amp-api.music.apple.com/v1/catalog/cn/songs?filter%5Bequivalents%5D=1726892625&include=syllable-lyrics",
		Data:       `{"data":[{"id":"1726892625","type":"songs","attributes":{"name":"失眠飞行","artistName":"接个吻,开一枪","albumName":"失眠飞行 - Single","durationInMillis":207025,"hasLyrics":true,"hasTimeSyncedLyrics":true},"relationships":{"syllable-lyrics":{"data":[{"id":"1726892625","type":"syllable-lyrics","attributes":{"ttmlLocalizations":"<tt itunes:timing=\"Line\"><body><p begin=\"3.133\" end=\"8.100\">想要和你低空飞行</p></body></tt>"}}]}}}]}`,
	}

	cached, err := readAppleCachedLyrics(entry)
	if err != nil {
		t.Fatalf("read: %v", err)
	}
	if cached.SongID != "1726892625" {
		t.Fatalf("songID=%q", cached.SongID)
	}
	if !cached.HasMeta {
		t.Fatal("expected catalog attributes to provide metadata")
	}
	if cached.Meta.Name != "失眠飞行" || cached.Meta.Artist != "接个吻,开一枪" {
		t.Fatalf("meta=%+v", cached.Meta)
	}
	if cached.Meta.Duration != 207025*time.Millisecond {
		t.Fatalf("duration=%s", cached.Meta.Duration)
	}

	lines := parseTTML(cached.TTML)
	if len(lines) != 1 || lines[0].Text != "想要和你低空飞行" {
		t.Fatalf("lines=%+v", lines)
	}
}

func TestReadAppleCachedLyricsLegacyPayload(t *testing.T) {
	entry := appleCacheEntry{
		RequestKey: "https://se2.itunes.apple.com/WebObjects/MZStoreElements2.woa/wa/ttmlLyrics?id=200476335",
		Data:       `{"lyricsId":"200476335","ttml":"<tt><body><p begin=\"21.211\">已经为了变得更好去掉锋芒</p></body></tt>","status":0}`,
	}

	cached, err := readAppleCachedLyrics(entry)
	if err != nil {
		t.Fatalf("read: %v", err)
	}
	if cached.SongID != "200476335" {
		t.Fatalf("songID=%q", cached.SongID)
	}
	if cached.HasMeta {
		t.Fatal("legacy payload carries no song attributes")
	}
	if len(parseTTML(cached.TTML)) != 1 {
		t.Fatalf("ttml=%q", cached.TTML)
	}
}

func TestReadAppleCachedLyricsRejectsPayloadWithoutLyrics(t *testing.T) {
	entry := appleCacheEntry{
		RequestKey: "https://amp-api.music.apple.com/v1/catalog/cn/songs?filter%5Bequivalents%5D=1&include=syllable-lyrics",
		Data:       `{"data":[{"id":"1","attributes":{"name":"x"},"relationships":{"syllable-lyrics":{"data":[]}}}]}`,
	}
	if _, err := readAppleCachedLyrics(entry); err == nil {
		t.Fatal("expected error for payload without ttml")
	}
}

func TestDurationAgrees(t *testing.T) {
	cases := []struct {
		expected, actual time.Duration
		want             bool
	}{
		{275913 * time.Millisecond, 277 * time.Second, true},
		{291373 * time.Millisecond, 291 * time.Second, true},
		{275913 * time.Millisecond, 328 * time.Second, false},
		{291373 * time.Millisecond, 244 * time.Second, false},
		{0, 277 * time.Second, false},
		{275913 * time.Millisecond, 0, false},
	}
	for _, tc := range cases {
		if got := durationAgrees(tc.expected, tc.actual); got != tc.want {
			t.Fatalf("durationAgrees(%s,%s)=%v want %v", tc.expected, tc.actual, got, tc.want)
		}
	}
}

func TestFetchAppleCatalogLyricsFromLocalCache(t *testing.T) {
	np := nowPlaying{Track: "忽然之间", Artist: "莫文蔚"}
	doc, err := fetchAppleCatalogLyrics(context.Background(), np)
	if err != nil {
		t.Skipf("local Apple Music cache not usable: %v", err)
	}
	if doc.SourceKind != lyricSourceApple {
		t.Fatalf("kind=%q", doc.SourceKind)
	}
	if len(doc.Lines) == 0 {
		t.Fatal("expected timed apple lyrics")
	}
}

func TestAppleMatchScorePrefersSameTitle(t *testing.T) {
	np := nowPlaying{Track: "忽然之间", Artist: "莫文蔚", Duration: 200 * time.Second}
	hit := itunesSong{Name: "忽然之间", Artist: "莫文蔚", Duration: 201 * time.Second}
	miss := itunesSong{Name: "戒烟", Artist: "李荣浩", Duration: 240 * time.Second}
	if appleMatchScore(np, hit) < appleLyricsMatchThreshold {
		t.Fatalf("expected hit to match, score=%d", appleMatchScore(np, hit))
	}
	if appleMatchScore(np, miss) >= appleLyricsMatchThreshold {
		t.Fatalf("expected miss to stay below threshold, score=%d", appleMatchScore(np, miss))
	}
}
