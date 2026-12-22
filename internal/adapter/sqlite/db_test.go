package sqlite

import (
	"context"
	"database/sql"
	"path/filepath"
	"testing"

	"github.com/zk-org/zk/internal/util/fixtures"
	"github.com/zk-org/zk/internal/util/test/assert"
)

func TestOpen(t *testing.T) {
	_, err := Open(fixtures.Path("sample.db"))
	assert.Nil(t, err)
}

func TestClose(t *testing.T) {
	db, err := Open(fixtures.Path("sample.db"))
	assert.Nil(t, err)
	err = db.Close()
	assert.Nil(t, err)
}

func TestMigrateFrom0(t *testing.T) {
	db, err := OpenInMemory()
	assert.Nil(t, err)

	err = db.WithTransaction(func(tx Transaction) error {
		var version int
		err := tx.QueryRow("PRAGMA user_version").Scan(&version)
		assert.Nil(t, err)
		assert.Equal(t, version, 8)

		_, err = tx.Exec(`
			INSERT INTO notes (path, sortable_path, filename, title, body, word_count, checksum)
			VALUES ("ref/tx1.md", "reftx1.md", "tx1.md", "A reference", "Content", 1, "qwfpg")
		`)
		assert.Nil(t, err)

		return nil
	})
	assert.Nil(t, err)
}

func TestOpenEnablesForeignKeysOnEveryConnection(t *testing.T) {
	db, err := Open(filepath.Join(t.TempDir(), "notebook.db"))
	assert.Nil(t, err)
	defer db.Close()

	ctx := context.Background()
	conns := make([]*sql.Conn, 3)
	for i := range conns {
		conns[i], err = db.db.Conn(ctx)
		assert.Nil(t, err)
		defer conns[i].Close()
	}

	for _, conn := range conns {
		var enabled int
		err = conn.QueryRowContext(ctx, "PRAGMA foreign_keys").Scan(&enabled)
		assert.Nil(t, err)
		assert.Equal(t, enabled, 1)
	}
}

func TestDeletingNoteCascadesToItsLinksOnAnyConnection(t *testing.T) {
	db, err := Open(filepath.Join(t.TempDir(), "notebook.db"))
	assert.Nil(t, err)
	defer db.Close()

	ctx := context.Background()
	first, err := db.db.Conn(ctx)
	assert.Nil(t, err)
	defer first.Close()
	second, err := db.db.Conn(ctx)
	assert.Nil(t, err)
	defer second.Close()

	_, err = first.ExecContext(ctx, `
		INSERT INTO notes (id, path, sortable_path, filename, title, body, word_count, checksum)
		VALUES (1, "a.md", "a.md", "a.md", "A", "", 0, "a")
	`)
	assert.Nil(t, err)
	_, err = first.ExecContext(ctx, `INSERT INTO links (source_id, href) VALUES (1, "b.md")`)
	assert.Nil(t, err)

	_, err = second.ExecContext(ctx, "DELETE FROM notes WHERE id = 1")
	assert.Nil(t, err)

	var count int
	err = first.QueryRowContext(ctx, "SELECT COUNT(*) FROM links").Scan(&count)
	assert.Nil(t, err)
	assert.Equal(t, count, 0)

	var orphans int
	err = first.QueryRowContext(ctx, "SELECT COUNT(*) FROM resolved_links WHERE source_path IS NULL").Scan(&orphans)
	assert.Nil(t, err)
	assert.Equal(t, orphans, 0)
}
