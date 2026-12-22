package vars

import (
	"net"
	"os"
	"path/filepath"
	"strings"
)

func WriteFileAtomic(path string, data []byte, perm os.FileMode) error {
	// docker/entrypoint.sh symlinks config files (apiConfig.json, botConfig.json,
	// customIntents.json, pico.key) into the persistent data volume. rename(2)
	// replaces a symlink with a regular file instead of writing through it, which
	// would silently move the config back into the container's writable layer and
	// lose it on recreate. Resolve the link first so the atomic swap happens on
	// the volume's real file.
	if resolved, err := filepath.EvalSymlinks(path); err == nil {
		path = resolved
	}
	tmp, err := os.CreateTemp(filepath.Dir(path), "."+filepath.Base(path)+".tmp*")
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	defer os.Remove(tmpName)
	if _, err := tmp.Write(data); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Sync(); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	if err := os.Chmod(tmpName, perm); err != nil {
		return err
	}
	return os.Rename(tmpName, path)
}

func HostOnly(addr string) string {
	host, _, err := net.SplitHostPort(strings.TrimSpace(addr))
	if err != nil {
		return strings.Trim(strings.TrimSpace(addr), "[]")
	}
	return host
}
