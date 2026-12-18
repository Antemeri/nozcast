package downloads

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"os"
	"syscall"
)

// Hash reads a file of the downloads folder and returns its size and its SHA-256.
func (a *Folder) Hash(rel string) (size int64, sum string, err error) {
	f, err := os.Open(a.Path(rel))
	if err != nil {
		return 0, "", err
	}
	defer f.Close()
	h := sha256.New()
	size, err = io.Copy(h, f)
	return size, hex.EncodeToString(h.Sum(nil)), err
}

// FreeBytes returns the space available to the server on the disk of the downloads folder.
func (a *Folder) FreeBytes() (int64, error) {
	var st syscall.Statfs_t
	if err := syscall.Statfs(a.root, &st); err != nil {
		return 0, fmt.Errorf("free space of %s: %w", a.root, err)
	}
	return int64(st.Bavail) * st.Bsize, nil
}
