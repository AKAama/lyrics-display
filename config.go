package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"
)

const autoSlotWidth = -1

type config struct {
	CheckUpdates bool   `json:"check_updates"`
	ShowEmoji    bool   `json:"show_emoji"`
	Emoji        string `json:"emoji"`
	OffsetMS     int    `json:"offset_ms"`
	SlotWidth    int    `json:"slot_width"`
}

func defaultConfig() config {
	return config{
		CheckUpdates: true,
		ShowEmoji:    true,
		Emoji:        defaultEmoji,
		OffsetMS:     int(defaultOffset / time.Millisecond),
		SlotWidth:    autoSlotWidth,
	}
}

// The public setting accepts a number or "auto". Internally a sentinel keeps
// the rest of the config comparable and preserves numeric config compatibility.
type configJSON config

func (c config) MarshalJSON() ([]byte, error) {
	var width any = c.SlotWidth
	if c.SlotWidth == autoSlotWidth {
		width = "auto"
	}
	return json.Marshal(struct {
		configJSON
		SlotWidth any `json:"slot_width"`
	}{configJSON(c), width})
}

func (c *config) UnmarshalJSON(data []byte) error {
	decoded := configJSON(*c)
	payload := struct {
		*configJSON
		SlotWidth json.RawMessage `json:"slot_width"`
	}{configJSON: &decoded}
	if err := json.Unmarshal(data, &payload); err != nil {
		return err
	}
	if len(payload.SlotWidth) > 0 {
		if string(payload.SlotWidth) == `"auto"` {
			decoded.SlotWidth = autoSlotWidth
		} else {
			var width int
			if string(payload.SlotWidth) == "null" || json.Unmarshal(payload.SlotWidth, &width) != nil {
				return fmt.Errorf("slot_width must be an integer or \"auto\"")
			}
			// Non-positive legacy numeric values retain their previous default.
			if width <= 0 {
				width = defaultSlotWidth
			}
			decoded.SlotWidth = width
		}
	}
	*c = config(decoded)
	return nil
}

func (c config) slotWidthLabel() string {
	if c.SlotWidth == autoSlotWidth {
		return "auto"
	}
	return strconv.Itoa(c.SlotWidth)
}

type configStore struct {
	path string
	mu   sync.Mutex
}

func newConfigStore() (*configStore, error) {
	configDir, err := os.UserConfigDir()
	if err != nil {
		return nil, err
	}

	return &configStore{
		path: filepath.Join(configDir, appName, "config.json"),
	}, nil
}

func (s *configStore) pathString() string {
	return s.path
}

func (s *configStore) ensureDir() error {
	return os.MkdirAll(filepath.Dir(s.path), 0o755)
}

func (s *configStore) load() (config, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	cfg := defaultConfig()

	data, err := os.ReadFile(s.path)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return cfg, nil
		}
		return cfg, err
	}

	cleaned, err := stripJSONComments(data)
	if err != nil {
		return cfg, err
	}

	if err := json.Unmarshal(cleaned, &cfg); err != nil {
		return cfg, err
	}

	cfg.normalize()
	return cfg, nil
}

func (s *configStore) save(cfg config) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	cfg.normalize()

	if err := s.ensureDir(); err != nil {
		return err
	}

	data, err := json.MarshalIndent(cfg, "", "  ")
	if err != nil {
		return err
	}

	data = append(data, '\n')
	return os.WriteFile(s.path, data, 0o644)
}

func (c *config) normalize() {
	if strings.TrimSpace(c.Emoji) == "" {
		c.Emoji = defaultEmoji
	}
	if c.OffsetMS < -5000 {
		c.OffsetMS = -5000
	}
	if c.OffsetMS > 5000 {
		c.OffsetMS = 5000
	}
	if c.SlotWidth == autoSlotWidth {
		return
	}
	if c.SlotWidth <= 0 {
		c.SlotWidth = defaultSlotWidth
	}
	if c.SlotWidth < minSlotWidth {
		c.SlotWidth = minSlotWidth
	}
	if c.SlotWidth > maxSlotWidth {
		c.SlotWidth = maxSlotWidth
	}
}

func (c config) titlePrefix() string {
	if !c.ShowEmoji {
		return ""
	}
	return strings.TrimSpace(c.Emoji) + " "
}

func (c config) offsetDuration() time.Duration {
	return time.Duration(c.OffsetMS) * time.Millisecond
}

func (c config) slotCells() int {
	width := c.SlotWidth
	if width == autoSlotWidth {
		width = maxSlotWidth
	}
	if width <= 0 {
		width = defaultSlotWidth
	}
	return normalizeSlotCells(width * 2)
}

func stripJSONComments(input []byte) ([]byte, error) {
	var out bytes.Buffer

	inString := false
	escaped := false
	inLineComment := false
	inBlockComment := false

	for i := 0; i < len(input); i++ {
		ch := input[i]

		if inLineComment {
			if ch == '\n' {
				inLineComment = false
				out.WriteByte(ch)
			}
			continue
		}

		if inBlockComment {
			if ch == '*' && i+1 < len(input) && input[i+1] == '/' {
				inBlockComment = false
				i++
			}
			continue
		}

		if inString {
			out.WriteByte(ch)
			if escaped {
				escaped = false
				continue
			}
			if ch == '\\' {
				escaped = true
				continue
			}
			if ch == '"' {
				inString = false
			}
			continue
		}

		if ch == '"' {
			inString = true
			out.WriteByte(ch)
			continue
		}

		if ch == '/' && i+1 < len(input) {
			next := input[i+1]
			if next == '/' {
				inLineComment = true
				i++
				continue
			}
			if next == '*' {
				inBlockComment = true
				i++
				continue
			}
		}

		out.WriteByte(ch)
	}

	if inBlockComment {
		return nil, errors.New("unterminated block comment in config file")
	}

	return out.Bytes(), nil
}
