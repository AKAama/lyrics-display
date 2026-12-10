package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

const appleLyricsMatchThreshold = 200

type appleLyricsPayload struct {
	LyricsID string `json:"lyricsId"`
	TTML     string `json:"ttml"`
	Status   int    `json:"status"`
}

// Music.app caches the AMP catalog response, not a bare lyrics payload. The
// syllable-lyrics relationship carries the full TTML document and the song
// attributes already contain the metadata we need to match against now playing.
type appleCatalogResponse struct {
	Data []appleCatalogSong `json:"data"`
}

type appleCatalogSong struct {
	ID            string              `json:"id"`
	Attributes    appleSongAttributes `json:"attributes"`
	Relationships struct {
		SyllableLyrics struct {
			Data []struct {
				Attributes struct {
					TTMLLocalizations string `json:"ttmlLocalizations"`
				} `json:"attributes"`
			} `json:"data"`
		} `json:"syllable-lyrics"`
	} `json:"relationships"`
}

type appleSongAttributes struct {
	Name                string `json:"name"`
	ArtistName          string `json:"artistName"`
	AlbumName           string `json:"albumName"`
	DurationInMillis    int64  `json:"durationInMillis"`
	HasLyrics           bool   `json:"hasLyrics"`
	HasTimeSyncedLyrics bool   `json:"hasTimeSyncedLyrics"`
}

type appleCachedLyrics struct {
	SongID  string
	Meta    itunesSong
	HasMeta bool
	TTML    string
}

type appleCacheEntry struct {
	RequestKey string `json:"request_key"`
	IsDataOnFS int    `json:"isDataOnFS"`
	Data       string `json:"data"`
	TimeStamp  string `json:"time_stamp"`
}

type itunesSong struct {
	ID       int64
	Name     string
	Artist   string
	Album    string
	Duration time.Duration
}

var appleHTTP = &http.Client{Timeout: 5 * time.Second}

// appleMatchLocalThreshold is the bar a cache entry must clear on its own
// metadata, without the iTunes id bonus. It is deliberately stricter than
// appleLyricsMatchThreshold: the iTunes search adds 80+ points to a confirmed
// id, so a score that only clears the base threshold without it is a title-only
// match, which is exactly how a same-titled cover gets picked by mistake.
const appleMatchLocalThreshold = 380

func fetchAppleCatalogLyrics(ctx context.Context, np nowPlaying) (lyricDocument, error) {
	if strings.TrimSpace(np.Track) == "" {
		return lyricDocument{}, fmt.Errorf("no current track")
	}

	entries, err := listAppleTTMLCache()
	if err != nil {
		return lyricDocument{}, err
	}
	if len(entries) == 0 {
		return lyricDocument{}, fmt.Errorf("Apple Music 歌词缓存为空，请在「音乐」里打开一次歌词面板")
	}

	// Read the cache first: the catalog payload carries its own song metadata,
	// so a cached track usually matches with no network at all. The iTunes
	// search below is only a fallback for entries that cannot be matched
	// locally, and it costs 1-9s across the four storefronts.
	if best := matchCachedLyrics(entries, np, nil); best != nil && best.score >= appleMatchLocalThreshold {
		return buildAppleLyricDocument(np, best.lyrics)
	}

	wantedIDs := map[string]int{}
	if ids, searchErr := searchAppleSongIDs(ctx, np.Track, np.Artist); searchErr == nil {
		for i, id := range ids {
			wantedIDs[id] = len(ids) - i
		}
	}

	best := matchCachedLyrics(entries, np, wantedIDs)
	if best == nil || best.score < appleLyricsMatchThreshold {
		return lyricDocument{}, fmt.Errorf("Apple Music 歌词缓存未命中当前歌曲")
	}

	return buildAppleLyricDocument(np, best.lyrics)
}

type appleScoredLyrics struct {
	lyrics appleCachedLyrics
	score  int
}

// matchCachedLyrics picks the best scoring cache entry. wantedIDs holds iTunes
// search results with a rank-based bonus; pass nil to score on cached metadata
// alone, which also skips entries that have no metadata to score against.
func matchCachedLyrics(entries []appleCacheEntry, np nowPlaying, wantedIDs map[string]int) *appleScoredLyrics {
	var best *appleScoredLyrics
	seen := map[string]bool{}

	for _, entry := range entries {
		cached, decodeErr := readAppleCachedLyrics(entry)
		if decodeErr != nil {
			continue
		}
		if cached.SongID == "" || seen[cached.SongID] {
			continue
		}
		seen[cached.SongID] = true

		meta := cached.Meta
		if !cached.HasMeta {
			// Without catalog attributes we can only trust an iTunes id match.
			if _, ok := wantedIDs[cached.SongID]; !ok {
				continue
			}
			meta = itunesSong{ID: parseInt64(cached.SongID), Name: np.Track, Artist: np.Artist}
		}

		score := appleMatchScore(np, meta)
		if bonus, ok := wantedIDs[cached.SongID]; ok {
			score += 80 + bonus
		}
		if best == nil || score > best.score {
			best = &appleScoredLyrics{lyrics: cached, score: score}
		}
	}

	return best
}

func buildAppleLyricDocument(np nowPlaying, lyrics appleCachedLyrics) (lyricDocument, error) {
	lines := parseTTML(lyrics.TTML)
	if len(lines) == 0 {
		return lyricDocument{}, fmt.Errorf("Apple Music TTML 没有时间轴歌词")
	}

	return lyricDocument{
		Track:        np.Track,
		Artist:       np.Artist,
		SourceID:     lyrics.Meta.ID,
		Lines:        lines,
		FetchedAt:    time.Now(),
		DisplayName:  fallbackLine(lyrics.Meta.Name, lyrics.Meta.Artist),
		SourceKind:   lyricSourceApple,
		HadBuiltin:   true,
		BuiltinLines: lines,
		BuiltinKind:  lyricSourceApple,
	}, nil
}

func listAppleTTMLCache() ([]appleCacheEntry, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return nil, err
	}
	src := filepath.Join(home, "Library", "Caches", "com.apple.Music", "Cache.db")
	if _, err := os.Stat(src); err != nil {
		return nil, fmt.Errorf("Apple Music cache not found")
	}

	tmpDir, err := os.MkdirTemp("", "lyrics-display-music-cache-")
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(tmpDir)

	dst := filepath.Join(tmpDir, "Cache.db")
	if err := copyFile(src, dst); err != nil {
		return nil, err
	}
	for _, suffix := range []string{"-wal", "-shm"} {
		sidecar := src + suffix
		if _, err := os.Stat(sidecar); err == nil {
			_ = copyFile(sidecar, dst+suffix)
		}
	}

	query := `SELECT r.request_key AS request_key, d.isDataOnFS AS isDataOnFS, CAST(d.receiver_data AS TEXT) AS data, r.time_stamp AS time_stamp
FROM cfurl_cache_response r
JOIN cfurl_cache_receiver_data d USING(entry_ID)
WHERE r.request_key LIKE '%syllable-lyrics%'
ORDER BY r.time_stamp DESC
LIMIT 40;`

	cmd := exec.Command("sqlite3", "-json", dst, query)
	out, err := cmd.Output()
	if err != nil {
		var exitErr *exec.ExitError
		if errors.As(err, &exitErr) {
			return nil, fmt.Errorf("sqlite3: %s", strings.TrimSpace(string(exitErr.Stderr)))
		}
		return nil, err
	}
	if strings.TrimSpace(string(out)) == "" {
		return nil, nil
	}

	var rows []appleCacheEntry
	if err := json.Unmarshal(out, &rows); err != nil {
		return nil, err
	}
	return rows, nil
}

func readAppleCachedLyrics(entry appleCacheEntry) (appleCachedLyrics, error) {
	var body []byte
	if entry.IsDataOnFS == 1 {
		home, err := os.UserHomeDir()
		if err != nil {
			return appleCachedLyrics{}, err
		}
		uuid := strings.TrimSpace(entry.Data)
		path := filepath.Join(home, "Library", "Caches", "com.apple.Music", "fsCachedData", uuid)
		data, err := os.ReadFile(path)
		if err != nil {
			return appleCachedLyrics{}, err
		}
		body = data
	} else {
		body = []byte(entry.Data)
	}

	songID := appleSongIDFromURL(entry.RequestKey)

	// Legacy ttmlLyrics payload: a flat object with the document under "ttml".
	var legacy appleLyricsPayload
	if err := json.Unmarshal(body, &legacy); err == nil && strings.TrimSpace(legacy.TTML) != "" {
		if songID == "" {
			songID = strings.TrimSpace(legacy.LyricsID)
		}
		return appleCachedLyrics{SongID: songID, TTML: legacy.TTML}, nil
	}

	var payload appleCatalogResponse
	if err := json.Unmarshal(body, &payload); err != nil {
		return appleCachedLyrics{}, err
	}

	for _, song := range payload.Data {
		ttml := ""
		for _, item := range song.Relationships.SyllableLyrics.Data {
			if strings.TrimSpace(item.Attributes.TTMLLocalizations) != "" {
				ttml = item.Attributes.TTMLLocalizations
				break
			}
		}
		if ttml == "" {
			continue
		}

		if songID == "" {
			songID = strings.TrimSpace(song.ID)
		}
		cached := appleCachedLyrics{SongID: songID, TTML: ttml}
		if song.Attributes.Name != "" {
			cached.HasMeta = true
			cached.Meta = itunesSong{
				ID:       parseInt64(song.ID),
				Name:     song.Attributes.Name,
				Artist:   song.Attributes.ArtistName,
				Album:    song.Attributes.AlbumName,
				Duration: time.Duration(song.Attributes.DurationInMillis) * time.Millisecond,
			}
		}
		return cached, nil
	}

	return appleCachedLyrics{}, fmt.Errorf("cached response has no syllable-lyrics ttml")
}

func searchAppleSongIDs(ctx context.Context, track, artist string) ([]string, error) {
	query := strings.TrimSpace(track + " " + artist)
	if query == "" {
		return nil, fmt.Errorf("empty search")
	}

	var ids []string
	seen := map[string]bool{}
	for _, country := range []string{"cn", "hk", "tw", "us"} {
		endpoint := "https://itunes.apple.com/search?term=" + url.QueryEscape(query) + "&entity=song&limit=8&country=" + country
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
		if err != nil {
			continue
		}
		req.Header.Set("User-Agent", "lyrics-display/0.2")
		resp, err := appleHTTP.Do(req)
		if err != nil {
			continue
		}
		func() {
			defer resp.Body.Close()
			if resp.StatusCode != http.StatusOK {
				io.Copy(io.Discard, io.LimitReader(resp.Body, 256))
				return
			}
			var payload struct {
				Results []struct {
					TrackID    int64  `json:"trackId"`
					TrackName  string `json:"trackName"`
					ArtistName string `json:"artistName"`
				} `json:"results"`
			}
			if err := json.NewDecoder(resp.Body).Decode(&payload); err != nil {
				return
			}
			for _, item := range payload.Results {
				id := strconv.FormatInt(item.TrackID, 10)
				if seen[id] {
					continue
				}
				seen[id] = true
				ids = append(ids, id)
			}
		}()
		if len(ids) > 0 {
			break
		}
	}
	if len(ids) == 0 {
		return nil, fmt.Errorf("itunes search returned no songs")
	}
	return ids, nil
}

func appleMatchScore(np nowPlaying, meta itunesSong) int {
	title := similarityScore(normalizeSongName(np.Track), normalizeSongName(meta.Name))
	artist := similarityScore(normalizeArtistName(np.Artist), normalizeArtistName(meta.Artist))
	score := title*3 + artist*2
	if np.Duration > 0 && meta.Duration > 0 {
		diff := np.Duration - meta.Duration
		if diff < 0 {
			diff = -diff
		}
		if diff <= 2*time.Second {
			score += 25
		} else if diff > 6*time.Second {
			score -= 40
		}
	}
	return score
}

func copyFile(src, dst string) error {
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	out, err := os.Create(dst)
	if err != nil {
		return err
	}
	defer out.Close()
	if _, err := io.Copy(out, in); err != nil {
		return err
	}
	return out.Close()
}

func parseInt64(raw string) int64 {
	value, _ := strconv.ParseInt(raw, 10, 64)
	return value
}
