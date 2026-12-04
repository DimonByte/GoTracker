package core

import (
	"os"
	"path/filepath"
	"runtime"
)

// Crash safety: a file that replaces another is written to a temporary file,
// flushed to the disk, and only then renamed over the old one. Without the
// flush, a power cut or system crash right after the rename can leave an empty
// or half-written file where the good one was.

// writeFileSynced writes data to path through path+".partial", flushed to disk
// before the rename.
func writeFileSynced(path string, data []byte, perm os.FileMode) error {
	tmp := path + ".partial"
	f, err := os.OpenFile(tmp, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, perm) // #nosec G304 -- next to a file in the data folder
	if err != nil {
		return err
	}
	if _, err := f.Write(data); err != nil {
		_ = f.Close()
		_ = os.Remove(tmp)
		return err
	}
	if err := f.Sync(); err != nil {
		_ = f.Close()
		_ = os.Remove(tmp)
		return err
	}
	if err := f.Close(); err != nil {
		_ = os.Remove(tmp)
		return err
	}
	if err := os.Rename(tmp, path); err != nil {
		return err
	}
	syncDir(filepath.Dir(path))
	return nil
}

// syncFile flushes a finished file to disk.
func syncFile(path string) error {
	f, err := os.OpenFile(path, os.O_RDWR, 0) // #nosec G304 -- a file GoTracker just wrote in its data folder
	if err != nil {
		return err
	}
	err = f.Sync()
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	return err
}

// syncDir makes a rename in dir survive a crash (Linux/macOS; Windows has no
// directory flush and keeps renames in its journal).
func syncDir(dir string) {
	if runtime.GOOS == "windows" {
		return
	}
	if d, err := os.Open(dir); err == nil { // #nosec G304 -- the data folder
		_ = d.Sync()
		_ = d.Close()
	}
}
