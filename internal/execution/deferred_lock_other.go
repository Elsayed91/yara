//go:build !unix

package execution

// acquireDeferredLock is a no-op on platforms without flock (e.g. Windows). The
// deferred.json read-modify-write cycle is not serialized against concurrent
// processes there, but the atomic write in writeDeferredState still prevents
// torn reads. Yara primarily targets macOS and Linux.
func acquireDeferredLock(workDir string) (func(), error) {
	return func() {}, nil
}
