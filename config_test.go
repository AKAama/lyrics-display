package main

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestSlotWidthModesRoundTrip(t *testing.T) {
	for _, tc := range []struct {
		input   string
		width   int
		encoded string
	}{
		{`{}`, autoSlotWidth, `"auto"`},
		{`{"slot_width":"auto"}`, autoSlotWidth, `"auto"`},
		{`{"slot_width":18}`, 18, `18`},
		{`{"slot_width":40}`, 40, `40`},
		{`{"slot_width":100000}`, 40, `40`},
		{`{"slot_width":0}`, defaultSlotWidth, `18`},
		{`{"slot_width":-1}`, defaultSlotWidth, `18`},
	} {
		t.Run(tc.input, func(t *testing.T) {
			cfg := defaultConfig()
			if err := json.Unmarshal([]byte(tc.input), &cfg); err != nil {
				t.Fatal(err)
			}
			cfg.normalize()
			if cfg.SlotWidth != tc.width {
				t.Fatalf("width = %d", cfg.SlotWidth)
			}
			if !cfg.ShowEmoji || !cfg.CheckUpdates {
				t.Fatal("omitted settings lost their defaults")
			}
			data, err := json.Marshal(cfg)
			if err != nil {
				t.Fatal(err)
			}
			var raw map[string]json.RawMessage
			if err := json.Unmarshal(data, &raw); err != nil {
				t.Fatal(err)
			}
			if string(raw["slot_width"]) != tc.encoded {
				t.Fatalf("encoded width = %s", raw["slot_width"])
			}
			var restored config
			if err := json.Unmarshal(data, &restored); err != nil || restored != cfg {
				t.Fatalf("round trip: %+v, %v", restored, err)
			}
		})
	}
}

func TestInvalidSlotWidthKeepsPreviousConfig(t *testing.T) {
	for _, value := range []string{`"automatic"`, `"18"`, `18.5`, `null`, `true`, `[]`, `{}`} {
		cfg := defaultConfig()
		previous := cfg
		if err := json.Unmarshal([]byte(`{"show_emoji":false,"slot_width":`+value+`}`), &cfg); err == nil {
			t.Fatalf("accepted %s", value)
		}
		if cfg != previous {
			t.Fatal("invalid width partially changed config")
		}
	}
}

func TestCLISwitchesWidthModesAndPreservesAuto(t *testing.T) {
	store := &configStore{path: filepath.Join(t.TempDir(), "config.json")}
	cfg := defaultConfig()
	for _, tc := range []struct {
		key, value string
		want       int
	}{
		{"slot-width", "18", 18},
		{"slot-width", "auto", autoSlotWidth},
		{"emoji", "off", autoSlotWidth},
		{"slot-width", "24", 24},
	} {
		var out bytes.Buffer
		handleConfigCommand(&out, store, cfg, []string{"set", tc.key, tc.value})
		var err error
		cfg, err = store.load()
		if err != nil || cfg.SlotWidth != tc.want {
			t.Fatalf("%s %s: %+v, %v, %s", tc.key, tc.value, cfg, err, out.String())
		}
	}
	before, _ := os.ReadFile(store.path)
	var out bytes.Buffer
	handleConfigCommand(&out, store, cfg, []string{"set", "slot-width", "bad"})
	after, _ := os.ReadFile(store.path)
	if !bytes.Equal(before, after) || !strings.Contains(out.String(), `"auto"`) {
		t.Fatal("invalid CLI value must explain auto and leave config unchanged")
	}
}
