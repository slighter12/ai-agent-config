package agenteval

import (
	"bytes"
	"os"
	"path/filepath"
	"strconv"
	"syscall"
)

// stopProcesses kills every process started in the seat, including ones that
// left the agent's process group. A process belongs to the seat when its HOME
// is inside it.
func stopProcesses(seatRoot string) {
	marker := []byte("HOME=" + seatRoot + string(filepath.Separator))
	// A process can start another between the scan and the kill, so repeat
	// until a scan finds nothing.
	for range 10 {
		found := false
		entries, _ := filepath.Glob("/proc/[0-9]*/environ")
		for _, entry := range entries {
			env, err := os.ReadFile(entry)
			if err != nil || !bytes.HasPrefix(env, marker) && !bytes.Contains(env, append([]byte{0}, marker...)) {
				continue
			}
			pid, err := strconv.Atoi(filepath.Base(filepath.Dir(entry)))
			if err == nil && pid != os.Getpid() && syscall.Kill(pid, syscall.SIGKILL) == nil {
				found = true
			}
		}
		if !found {
			return
		}
	}
}
