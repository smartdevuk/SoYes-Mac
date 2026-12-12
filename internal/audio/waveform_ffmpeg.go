package audio

import (
	"context"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

// The decoder is opt-in. No PATH lookup, shell, filename, network protocols
// or playlist demuxers. Only an already-opened indexed track reaches stdin.
func ffmpegBars(ctx context.Context, r io.Reader, ext string) []int {
	exe := os.Getenv("SOYES_FFMPEG")
	if !filepath.IsAbs(exe) || strings.HasPrefix(filepath.ToSlash(exe), "//") {
		return nil
	}
	if filepath.Base(exe) != "ffmpeg" {
		return nil
	}
	demux := map[string]string{
		".ogg": "ogg", ".oga": "ogg", ".opus": "ogg", ".aac": "aac", ".m4a": "mov",
		".m4b": "mov", ".mp4": "mov", ".alac": "mov", ".wma": "asf", ".aif": "aiff", ".aiff": "aiff",
	}[ext]
	if demux == "" {
		return nil
	}
	cmd := exec.CommandContext(ctx, exe, "-hide_banner", "-loglevel", "error", "-nostdin", "-xerror",
		"-threads", "1", "-filter_threads", "1", "-max_alloc", "16777216", "-protocol_whitelist", "pipe",
		"-f", demux, "-i", "pipe:0", "-map", "0:a:0", "-vn", "-sn", "-dn", "-ac", "1", "-ar", "8000",
		"-t", strconv.Itoa(maxWaveSeconds+1), "-f", "s16le", "pipe:1")
	cmd.Stdin = r
	cmd.Dir = filepath.Dir(exe)
	cmd.WaitDelay = time.Second
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return nil
	}
	if err = cmd.Start(); err != nil {
		return nil
	}
	const limit = maxWaveSeconds * 8000 * 2
	pcm, err := io.ReadAll(io.LimitReader(stdout, limit+1))
	if err != nil || len(pcm) > limit || len(pcm) < waveBins*2 {
		_ = cmd.Process.Kill()
		_ = cmd.Wait()
		return nil
	}
	if cmd.Wait() != nil {
		return nil
	}
	var bins levels
	for i := range bins {
		bins[i].pcm16(pcm[(i*(len(pcm)/2)/waveBins)*2 : ((i+1)*(len(pcm)/2)/waveBins)*2])
	}
	return bins.bars()
}
