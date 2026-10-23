package main

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func TestParseAppleScriptNumber(t *testing.T) {
	tests := map[string]float64{
		"130.516006469727": 130.516006469727,
		"130,516006469727": 130.516006469727,
		"0":                0,
	}

	for input, want := range tests {
		got, err := parseAppleScriptNumber(input)
		if err != nil {
			t.Fatalf("parseAppleScriptNumber(%q): %v", input, err)
		}
		if got != want {
			t.Errorf("parseAppleScriptNumber(%q) = %v, want %v", input, got, want)
		}
	}
}

// Stub the OS commands, not readNowPlaying: verify an already-running app
// notices Music starting later, and recovers when permission is granted.
func TestMusicMayStartAfterLyricsApp(t *testing.T) {
	dir := t.TempDir()
	commands := map[string]string{
		"pgrep": "#!/bin/sh\n[ \"$TEST_MUSIC_RUNNING\" = 1 ]\n",
		"osascript": `#!/bin/sh
/bin/cat >/dev/null
if [ "$TEST_MUSIC_DENIED" = 1 ]; then
 echo 'Not authorized to send Apple events to Music. (-1743)' >&2
 exit 1
fi
printf 'playing\037Song\037Artist\037Album\03712.5\037180'
`,
	}
	for name, script := range commands {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(script), 0700); err != nil {
			t.Fatal(err)
		}
	}
	t.Setenv("PATH", dir)
	t.Setenv("TEST_MUSIC_RUNNING", "0")
	t.Setenv("TEST_MUSIC_DENIED", "0")
	np, err := readNowPlaying(context.Background())
	if err != nil || np.State != stateStopped {
		t.Fatalf("before Music starts: %+v, %v", np, err)
	}
	t.Setenv("TEST_MUSIC_RUNNING", "1")
	t.Setenv("TEST_MUSIC_DENIED", "1")
	if _, err := readNowPlaying(context.Background()); !errors.Is(err, errAutomationDenied) {
		t.Fatalf("permission denial = %v", err)
	}
	t.Setenv("TEST_MUSIC_DENIED", "0")
	np, err = readNowPlaying(context.Background())
	if err != nil || np.State != statePlaying || np.Track != "Song" {
		t.Fatalf("after permission granted: %+v, %v", np, err)
	}
}
