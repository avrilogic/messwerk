// Package testtool finds the programs that tests need.
package testtool

import (
	"os"
	"os/exec"
	"testing"
)

// FFmpeg returns the path of ffmpeg: MESSWERK_FFMPEG or the one on the PATH.
// Without one the test is skipped, or fails if MESSWERK_TEST_REQUIRE_FFMPEG
// is 1 (CI).
func FFmpeg(t *testing.T) string {
	t.Helper()
	name := os.Getenv("MESSWERK_FFMPEG")
	if name == "" {
		name = "ffmpeg"
	}
	path, err := exec.LookPath(name)
	if err != nil {
		if os.Getenv("MESSWERK_TEST_REQUIRE_FFMPEG") == "1" {
			t.Fatal(err)
		}
		t.Skip("no ffmpeg: ", err)
	}
	return path
}
