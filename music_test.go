package main

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"
)

// macOS localizes the Apple Events denial, so the message wording differs by
// system language while the error code does not. Cover both codes, the English
// and Simplified Chinese wording, and failures that must NOT be mistaken for a
// permission problem (they would send the user to the wrong settings pane).
func TestIsAutomationDenied(t *testing.T) {
	denied := []string{
		"Not authorized to send Apple events to Music. (-1743)",
		"execution error: Not authorized to send Apple events to Music. (-1743)",
		// Real output captured from a Simplified Chinese system.
		"32:44: execution error: “Music”遇到一个错误：发生权限违例。 (-10004)",
		"execution error: 未获授权将 Apple 事件发送给 Music。 (-1743)",
		"execution error: Music got an error: A privilege violation occurred. (-10004)",
	}
	for _, msg := range denied {
		if !isAutomationDenied(msg) {
			t.Errorf("isAutomationDenied(%q) = false, want true", msg)
		}
	}

	notDenied := []string{
		// Real failures from the app log that are unrelated to permissions.
		"830:865: execution error: “Music”遇到一个错误：不能获得“name of current track”。 (-1728)",
		"648:652: execution error: “Music”遇到一个错误：连接无效。 (-609)",
		"unexpected player payload: \"\"",
		"",
	}
	for _, msg := range notDenied {
		if isAutomationDenied(msg) {
			t.Errorf("isAutomationDenied(%q) = true, want false", msg)
		}
	}
}

// A denied permission must surface as errAutomationDenied from readNowPlaying
// even when macOS answers in Simplified Chinese, so the menu can point the user
// at the automation settings instead of showing a generic error.
func TestReadNowPlayingDenialInChinese(t *testing.T) {
	dir := t.TempDir()
	commands := map[string]string{
		"pgrep": "#!/bin/sh\nexit 0\n",
		"osascript": `#!/bin/sh
/bin/cat >/dev/null
echo '32:44: execution error: “Music”遇到一个错误：发生权限违例。 (-10004)' >&2
exit 1
`,
	}
	for name, script := range commands {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(script), 0700); err != nil {
			t.Fatal(err)
		}
	}
	t.Setenv("PATH", dir)

	if _, err := readNowPlaying(context.Background()); !errors.Is(err, errAutomationDenied) {
		t.Fatalf("Chinese denial = %v, want errAutomationDenied", err)
	}
}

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
