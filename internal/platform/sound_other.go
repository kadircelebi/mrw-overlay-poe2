//go:build !windows

package platform

import (
	"errors"
	"fmt"
	"os/exec"
	"sync"
)

var (
	soundMu     sync.Mutex
	activeSound *exec.Cmd
)

func normalizeVolume(volume, maxVolume int) float64 {
	if volume <= 0 || maxVolume <= 0 || volume >= maxVolume {
		return 1.0
	}
	return float64(volume) / float64(maxVolume)
}

// PlaySound plays an audio file asynchronously using PipeWire, PulseAudio, or
// ffplay at the filter volume (1..maxVolume, 0 for full volume).
func PlaySound(path string, volume, maxVolume int) error {
	vol := normalizeVolume(volume, maxVolume)
	cmd, err := buildSoundCmd(path, vol)
	if err != nil {
		return err
	}

	soundMu.Lock()
	if activeSound != nil && activeSound.Process != nil {
		_ = activeSound.Process.Kill()
		activeSound = nil
	}
	if err := cmd.Start(); err != nil {
		soundMu.Unlock()
		return err
	}
	activeSound = cmd
	soundMu.Unlock()

	go func(c *exec.Cmd) {
		_ = c.Wait()
		soundMu.Lock()
		if activeSound == c {
			activeSound = nil
		}
		soundMu.Unlock()
	}(cmd)

	return nil
}

func buildSoundCmd(path string, vol float64) (*exec.Cmd, error) {
	if bin, err := exec.LookPath("pw-play"); err == nil {
		return exec.Command(bin, "--volume", fmt.Sprintf("%.2f", vol), path), nil
	}
	if bin, err := exec.LookPath("paplay"); err == nil {
		return exec.Command(bin, fmt.Sprintf("--volume=%d", int(vol*65536)), path), nil
	}
	if bin, err := exec.LookPath("ffplay"); err == nil {
		return exec.Command(bin, "-nodisp", "-autoexit", "-loglevel", "quiet", "-volume", fmt.Sprintf("%d", int(vol*100)), path), nil
	}
	return nil, errors.New("no supported audio player found (install pw-play, paplay, or ffplay)")
}
