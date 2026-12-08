package rulebox

import "syscall"

// limitMemory limits the data segment (the heap) of this process to n bytes: an
// allocation beyond it fails, and the Go runtime ends the process.
func limitMemory(n int64) error {
	return syscall.Setrlimit(syscall.RLIMIT_DATA, &syscall.Rlimit{Cur: uint64(n), Max: uint64(n)})
}
