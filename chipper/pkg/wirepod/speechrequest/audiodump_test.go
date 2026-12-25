package speechrequest

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// resetAudioDump clears the once-initialized dump-dir cache so a test can
// flip WIREPOD_DUMP_AUDIO. Tests in this package run sequentially.
func resetAudioDump(t *testing.T) {
	t.Cleanup(func() {
		audioDumpMu.Lock()
		audioDumpDir = ""
		audioDumpInited = false
		audioDumpMu.Unlock()
	})
}

func TestAudioDumpDisabledByDefault(t *testing.T) {
	resetAudioDump(t)
	os.Unsetenv("WIREPOD_DUMP_AUDIO")
	if dir := audioDumpEnabled(); dir != "" {
		t.Fatalf("expected dump disabled, got dir %q", dir)
	}
	// writeAudioDump must be a no-op: no file, no panic.
	req := SpeechRequest{Device: "TESTBOT"}
	req.writeAudioDump([]byte{1, 2, 3, 4})
	req.finishAudioDump()
	if req.dumpFile != nil {
		t.Fatal("dumpFile should be nil when disabled")
	}
	if _, err := os.Stat(filepath.Join("audio-dump", "should-not-exist.pcm")); err == nil {
		t.Fatal("unexpected audio-dump directory entry")
	}
}

func TestAudioDumpWritesPCMFile(t *testing.T) {
	resetAudioDump(t)
	dir := t.TempDir()
	t.Setenv("WIREPOD_DUMP_AUDIO", dir)

	req := SpeechRequest{Device: "00802d1e"}
	// Two chunks, as GetNextStreamChunk would deliver them.
	chunk := make([]byte, 320) // one VAD frame of silence-ish PCM
	for i := range chunk {
		chunk[i] = byte(i)
	}
	req.writeAudioDump(chunk)
	req.writeAudioDump(chunk)
	req.finishAudioDump()

	if req.dumpFile != nil {
		t.Fatal("dump file should be closed by finishAudioDump")
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 1 {
		t.Fatalf("expected 1 dump file, got %d", len(entries))
	}
	name := entries[0].Name()
	if !strings.HasPrefix(name, "20") || !strings.HasSuffix(name, "-00802d1e.pcm") {
		t.Fatalf("unexpected dump filename %q", name)
	}
	data, err := os.ReadFile(filepath.Join(dir, name))
	if err != nil {
		t.Fatal(err)
	}
	if len(data) != 2*len(chunk) {
		t.Fatalf("expected %d bytes, got %d", 2*len(chunk), len(data))
	}
}

func TestAudioDumpBadDirDisablesSilently(t *testing.T) {
	resetAudioDump(t)
	// A path under a file is not creatable as a directory.
	f := filepath.Join(t.TempDir(), "not-a-dir")
	if err := os.WriteFile(f, []byte("x"), 0600); err != nil {
		t.Fatal(err)
	}
	bad := filepath.Join(f, "sub")
	t.Setenv("WIREPOD_DUMP_AUDIO", bad)

	if dir := audioDumpEnabled(); dir != "" {
		t.Fatalf("expected dump disabled on unusable dir, got %q", dir)
	}
	// Must not panic or create a file handle.
	req := SpeechRequest{Device: "TESTBOT"}
	req.writeAudioDump([]byte{1, 2, 3, 4})
	req.finishAudioDump()
	if req.dumpFile != nil {
		t.Fatal("dumpFile should stay nil when dir is unusable")
	}
}

func TestAudioDumpTrueUsesDefaultDir(t *testing.T) {
	resetAudioDump(t)
	t.Setenv("WIREPOD_DUMP_AUDIO", "true")
	dir := t.TempDir()
	// Run in a temp working dir so "audio-dump" lands there, not in the repo.
	orig, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Chdir(dir); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.Chdir(orig) })

	if got := audioDumpEnabled(); got != "audio-dump" {
		t.Fatalf("expected audio-dump, got %q", got)
	}
	if _, err := os.Stat(filepath.Join(dir, "audio-dump")); err != nil {
		t.Fatalf("default dump dir not created: %v", err)
	}
}

func TestDeviceSafe(t *testing.T) {
	cases := map[string]string{
		"00802d1e":     "00802d1e",
		"":             "nodevice",
		"bot/one two":  "bot-one-two",
		"weird:name!":  "weird-name-",
	}
	for in, want := range cases {
		if got := deviceSafe(in); got != want {
			t.Errorf("deviceSafe(%q) = %q, want %q", in, got, want)
		}
	}
}