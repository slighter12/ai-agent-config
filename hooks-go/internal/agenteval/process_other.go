//go:build !linux

package agenteval

// stopProcesses does nothing here: evaluations with a real agent run only on
// Linux, and the scripted agent starts no processes.
func stopProcesses(string) {}
