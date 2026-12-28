package sysfs

import (
	"io"
	"io/fs"
	"os"
	"path"
	"runtime"
	"testing"
	"time"

	experimentalsys "github.com/tetratelabs/wazero/experimental/sys"
	"github.com/tetratelabs/wazero/internal/testing/require"
)

// kqueueName is an entry whose stat fails with EBADF, like the Go runtime's
// kqueue descriptor in darwin's /dev/fd. See https://go.dev/issue/80143
const kqueueName = "kqueue"

// fakeInfo is a regular file named by its value.
type fakeInfo string

func (i fakeInfo) Name() string       { return string(i) }
func (i fakeInfo) Size() int64        { return 0 }
func (i fakeInfo) Mode() fs.FileMode  { return 0 }
func (i fakeInfo) ModTime() time.Time { return time.Time{} }
func (i fakeInfo) IsDir() bool        { return false }
func (i fakeInfo) Sys() any           { return nil }

// fakeDir follows the contract of os.File.Readdir. Stat of kqueueName fails:
// Readdir consumes the entry and returns the entries before it and the error.
type fakeDir struct{ names []string }

func (d *fakeDir) Readdir(n int) (infos []fs.FileInfo, err error) {
	if n > 0 && len(d.names) == 0 {
		return nil, io.EOF
	}

	for len(d.names) > 0 && (n <= 0 || len(infos) < n) {
		name := d.names[0]
		d.names = d.names[1:]
		if name == kqueueName {
			return infos, &fs.PathError{Op: "fstatat", Path: "dir/" + name, Err: experimentalsys.EBADF}
		}
		infos = append(infos, fakeInfo(name))
	}
	return infos, nil
}

// closedDir fails reading the directory itself.
type closedDir struct{}

func (closedDir) Readdir(int) ([]fs.FileInfo, error) {
	return nil, &fs.PathError{Op: "readdir", Path: "dir", Err: experimentalsys.EBADF}
}

func direntNames(dirents []experimentalsys.Dirent) (names []string) {
	for _, d := range dirents {
		names = append(names, d.Name)
	}
	return
}

func TestReaddir(t *testing.T) {
	t.Run("skips entries whose stat returns EBADF", func(t *testing.T) {
		dir := &fakeDir{names: []string{"a", kqueueName, "b"}}

		dirents, errno := readdir(dir, "", -1)
		require.EqualErrno(t, 0, errno)
		require.Equal(t, []string{"a", "b"}, direntNames(dirents))
	})

	// A short batch means end of directory, so a skip must not shorten it.
	t.Run("fills the batch after a skipped entry", func(t *testing.T) {
		dir := &fakeDir{names: []string{"a", kqueueName, "b", "c"}}

		dirents, errno := readdir(dir, "", 2)
		require.EqualErrno(t, 0, errno)
		require.Equal(t, []string{"a", "b"}, direntNames(dirents))

		dirents, errno = readdir(dir, "", 2)
		require.EqualErrno(t, 0, errno)
		require.Equal(t, []string{"c"}, direntNames(dirents))
	})

	t.Run("returns no entries when it skips every entry", func(t *testing.T) {
		dir := &fakeDir{names: []string{kqueueName}}

		dirents, errno := readdir(dir, "", 1)
		require.EqualErrno(t, 0, errno)
		require.Zero(t, len(dirents))
	})

	t.Run("returns EBADF of the directory itself", func(t *testing.T) {
		_, errno := readdir(closedDir{}, "", 1)
		require.EqualErrno(t, experimentalsys.EBADF, errno)
	})
}

// TestOsFile_ReaddirAfterRename ensures entries are read relative to the open
// directory, not its path, which may now name another directory or nothing.
func TestOsFile_ReaddirAfterRename(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("windows can't rename an open directory")
	}

	tests := []struct {
		name    string
		replace bool
	}{
		{name: "renamed"},
		{name: "replaced", replace: true},
	}

	for _, tt := range tests {
		tc := tt
		t.Run(tc.name, func(t *testing.T) {
			tmpDir := t.TempDir()
			dir := path.Join(tmpDir, "dir")
			require.NoError(t, os.Mkdir(dir, 0o700))
			for _, n := range []string{"a", "b", "c"} {
				require.NoError(t, os.WriteFile(path.Join(dir, n), nil, 0o600))
			}

			f, errno := DirFS(tmpDir).OpenFile("dir", experimentalsys.O_RDONLY, 0)
			require.EqualErrno(t, 0, errno)
			defer f.Close()

			_, errno = f.Readdir(1)
			require.EqualErrno(t, 0, errno)

			require.NoError(t, os.Rename(dir, path.Join(tmpDir, "moved")))

			// Put directories with the same names at the old path.
			if tc.replace {
				require.NoError(t, os.Mkdir(dir, 0o700))
				for _, n := range []string{"a", "b", "c"} {
					require.NoError(t, os.Mkdir(path.Join(dir, n), 0o700))
				}
			}

			rest, errno := f.Readdir(-1)
			require.EqualErrno(t, 0, errno)
			require.Equal(t, 2, len(rest))
			for _, d := range rest {
				require.Equal(t, fs.FileMode(0), d.Type, d.Name)
			}
		})
	}
}
