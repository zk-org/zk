package fs

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/zk-org/zk/internal/util"
	"github.com/zk-org/zk/internal/util/test/assert"
)

func TestCanonical(t *testing.T) {
	dir, err := filepath.EvalSymlinks(t.TempDir())
	assert.Nil(t, err)
	notes := filepath.Join(dir, "notes")
	assert.Nil(t, os.Mkdir(notes, 0o755))
	assert.Nil(t, os.WriteFile(filepath.Join(notes, "note.md"), []byte(""), 0o644))
	link := filepath.Join(dir, "link")
	if err := os.Symlink(notes, link); err != nil {
		t.Skipf("cannot create a symlink: %v", err)
	}

	fs, err := NewFileStorage(dir, &util.NullLogger)
	assert.Nil(t, err)

	tests := []struct {
		name string
		path string
		want string
	}{{
		name: "existing file",
		path: filepath.Join(link, "note.md"),
		want: filepath.Join(notes, "note.md"),
	}, {
		name: "missing file",
		path: filepath.Join(link, "new.md"),
		want: filepath.Join(notes, "new.md"),
	}, {
		name: "missing file in a missing directory",
		path: filepath.Join(link, "journal", "new.md"),
		want: filepath.Join(notes, "journal", "new.md"),
	}, {
		name: "missing file outside the symlink",
		path: filepath.Join(dir, "new.md"),
		want: filepath.Join(dir, "new.md"),
	}}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			assert.Equal(t, fs.Canonical(tt.path), tt.want)
		})
	}
}
