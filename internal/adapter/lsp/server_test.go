package lsp

import (
	"os"
	"path/filepath"
	"testing"

	protocol "github.com/tliron/glsp/protocol_3_16"
	"github.com/zk-org/zk/internal/adapter/fs"
	"github.com/zk-org/zk/internal/adapter/markdown"
	"github.com/zk-org/zk/internal/adapter/sqlite"
	"github.com/zk-org/zk/internal/core"
	"github.com/zk-org/zk/internal/util"
	"github.com/zk-org/zk/internal/util/fixtures"
	"github.com/zk-org/zk/internal/util/ptr"
	"github.com/zk-org/zk/internal/util/test/assert"
)

type mockFileStorage struct {
	core.FileStorage
}

func (m *mockFileStorage) Canonical(path string) string {
	return path
}

func getNotebookFixture(name string) notebookFixture {
	p := fixtures.Path(name)
	return newNotebookFixture(p)
}

type notebookFixture struct {
	Path string
	FS   *fs.FileStorage
}

func newNotebookFixture(path string) notebookFixture {
	return notebookFixture{
		Path: path,
	}
}

// Read content and create parameter for DidOpen
func (notebook *notebookFixture) MakeDidOpenParam(noteName string) (protocol.DidOpenTextDocumentParams, error) {
	path := filepath.Join(notebook.Path, noteName)
	u := pathToURI(path)
	content, err := notebook.FS.Read(path)
	if err != nil {
		return protocol.DidOpenTextDocumentParams{}, err
	}

	return protocol.DidOpenTextDocumentParams{
		TextDocument: protocol.TextDocumentItem{
			URI:        u,
			LanguageID: "markdown",
			Version:    1,
			Text:       string(content),
		},
	}, nil
}

func TestServer_buildInvokedCompletionList(t *testing.T) {
	fixture := getNotebookFixture("completion")

	fs, err := fs.NewFileStorage(fixture.Path, &util.NullLogger)
	if err != nil {
		t.Fatal(err)
	}
	fixture.FS = fs

	// Setup DB
	db, err := sqlite.OpenInMemory()
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()

	config := core.NewDefaultConfig()
	index := sqlite.NewNoteIndex(fixture.Path, db, &util.NullLogger, config.Note.Extension)

	// Initialize markdown parser directly
	parser := markdown.NewParser(markdown.ParserOpts{
		HashtagEnabled: true,
	}, &util.NullLogger)

	notebook := core.NewNotebook(fixture.Path, config, core.NotebookPorts{
		NoteIndex:         index,
		NoteContentParser: parser,
		FS:                fs,
		TemplateLoaderFactory: func(lang string) (core.TemplateLoader, error) {
			return &core.NullTemplateLoader, nil
		},
		Logger: &util.NullLogger,
	})
	notebook.Index(core.NoteIndexOpts{
		Force:   true,
		Verbose: false,
	})

	docStore := newDocumentStore(fs, &util.NullLogger)
	server := &Server{
		documents: docStore,
	}

	didOpenParam, err := fixture.MakeDidOpenParam("Item1.md")
	if err != nil {
		t.Fatal(err)
	}

	doc, err := docStore.DidOpen(didOpenParam, nil)
	if err != nil {
		t.Fatal(err)
	}

	didOpenParam, err = fixture.MakeDidOpenParam("Item2.md")
	if err != nil {
		t.Fatal(err)
	}

	docItem2, err := docStore.DidOpen(didOpenParam, nil)
	if err != nil {
		t.Fatal(err)
	}

	tests := []struct {
		name           string
		doc            *document
		pos            protocol.Position
		noteFilter     *string
		expectedLabels []string
		// check that returns completions.
		checkItem bool
	}{{
		name:      "Panic protection line (out of bounds)",
		doc:       doc,
		pos:       protocol.Position{Line: 100, Character: 100},
		checkItem: false,
	}, {
		name:      "Panic protection character (out of bounds)",
		doc:       doc,
		pos:       protocol.Position{Line: 0, Character: 100},
		checkItem: false,
	}, {
		name:      "Tag completion trigger",
		doc:       doc,
		pos:       protocol.Position{Line: 0, Character: 7},
		checkItem: false,
	}, {
		name:      "Return all link completion",
		doc:       doc,
		pos:       protocol.Position{Line: 3, Character: 2},
		checkItem: true,
	}, {
		name:      "Return all link completion even line starts with non-ascii characters",
		doc:       docItem2,
		pos:       protocol.Position{Line: 3, Character: 6},
		checkItem: true,
	}, {
		name:           "Filter link completion notes from config",
		doc:            doc,
		pos:            protocol.Position{Line: 3, Character: 2},
		noteFilter:     ptr.String("--tag project"),
		expectedLabels: []string{"Item 4 that has tag 'project'"},
	}}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			notebook.Config.LSP.Completion.NoteFilter = tt.noteFilter

			// Use a defer to catch panics
			defer func() {
				if r := recover(); r != nil {
					t.Errorf("Function panicked: %v", r)
				}
			}()
			item, err1 := server.buildInvokedCompletionList(notebook, tt.doc, tt.pos)
			assert.Nil(t, err1)
			if tt.checkItem && len(item) < 1 {
				t.Error("Number of completion items should be greater than 0")
			}
			if tt.expectedLabels != nil {
				labels := make([]string, len(item))
				for i, completionItem := range item {
					labels[i] = completionItem.Label
				}
				assert.Equal(t, labels, tt.expectedLabels)
			}
		})
	}
}

func TestDefinitionLinkSupport_NilCapabilities(t *testing.T) {
	caps := protocol.ClientCapabilities{}
	assert.Equal(t, definitionLinkSupport(caps), false)

	caps = protocol.ClientCapabilities{
		TextDocument: &protocol.TextDocumentClientCapabilities{},
	}
	assert.Equal(t, definitionLinkSupport(caps), false)

	caps = protocol.ClientCapabilities{
		TextDocument: &protocol.TextDocumentClientCapabilities{
			Definition: &protocol.DefinitionClientCapabilities{},
		},
	}
	assert.Equal(t, definitionLinkSupport(caps), false)

	flag := false
	caps = protocol.ClientCapabilities{
		TextDocument: &protocol.TextDocumentClientCapabilities{
			Definition: &protocol.DefinitionClientCapabilities{
				LinkSupport: &flag,
			},
		},
	}
	assert.Equal(t, definitionLinkSupport(caps), false)

	flag = true
	caps = protocol.ClientCapabilities{
		TextDocument: &protocol.TextDocumentClientCapabilities{
			Definition: &protocol.DefinitionClientCapabilities{
				LinkSupport: &flag,
			},
		},
	}
	assert.Equal(t, definitionLinkSupport(caps), true)
}

func TestServer_noteForHref(t *testing.T) {
	fixture := getNotebookFixture("links")

	fs, err := fs.NewFileStorage(fixture.Path, &util.NullLogger)
	if err != nil {
		t.Fatal(err)
	}
	fixture.FS = fs

	// Setup DB
	db, err := sqlite.OpenInMemory()
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()

	config := core.NewDefaultConfig()
	index := sqlite.NewNoteIndex(fixture.Path, db, &util.NullLogger, config.Note.Extension)

	// Initialize markdown parser directly
	parser := markdown.NewParser(markdown.ParserOpts{
		HashtagEnabled: true,
	}, &util.NullLogger)

	notebook := core.NewNotebook(fixture.Path, config, core.NotebookPorts{
		NoteIndex:         index,
		NoteContentParser: parser,
		FS:                fs,
		TemplateLoaderFactory: func(lang string) (core.TemplateLoader, error) {
			return &core.NullTemplateLoader, nil
		},
		Logger: &util.NullLogger,
	})
	if _, err := notebook.Index(core.NoteIndexOpts{
		Force:   true,
		Verbose: false,
	}); err != nil {
		t.Fatal(err)
	}

	server := &Server{
		documents: newDocumentStore(fs, &util.NullLogger),
		logger:    &util.NullLogger,
	}

	tests := []struct {
		name          string
		href          string
		relativeToDir string
		// Expected note path relative to the notebook root, or "" when no
		// note should be found.
		wantPath string
	}{{
		name:          "relative to the note's directory",
		href:          "note-a",
		relativeToDir: filepath.Join(fixture.Path, "sub"),
		wantPath:      "sub/note-a.md",
	}, {
		name:          "relative with parent traversal",
		href:          "../top",
		relativeToDir: filepath.Join(fixture.Path, "sub"),
		wantPath:      "top.md",
	}, {
		name:          "notebook-root path from a nested directory",
		href:          "/sub/note-a",
		relativeToDir: filepath.Join(fixture.Path, "sub", "nested"),
		wantPath:      "sub/note-a.md",
	}, {
		name:          "notebook-root path with extension",
		href:          "/sub/nested/note-b.md",
		relativeToDir: fixture.Path,
		wantPath:      "sub/nested/note-b.md",
	}, {
		name:          "notebook-root path to a top-level note",
		href:          "/top",
		relativeToDir: filepath.Join(fixture.Path, "sub", "nested"),
		wantPath:      "top.md",
	}, {
		name:          "filesystem absolute path fallback",
		href:          filepath.Join(fixture.Path, "sub", "note-a.md"),
		relativeToDir: filepath.Join(fixture.Path, "sub"),
		wantPath:      "sub/note-a.md",
	}, {
		name:          "dead notebook-root link",
		href:          "/does-not-exist",
		relativeToDir: filepath.Join(fixture.Path, "sub"),
		wantPath:      "",
	}, {
		name:          "URL is ignored",
		href:          "https://example.com/foo",
		relativeToDir: filepath.Join(fixture.Path, "sub"),
		wantPath:      "",
	}}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			note, err := server.noteForHref(tt.href, tt.relativeToDir, notebook)
			assert.Nil(t, err)
			if tt.wantPath == "" {
				if note != nil {
					t.Errorf("expected no note for %s, got %s", tt.href, note.Path)
				}
			} else {
				if note == nil {
					t.Fatalf("expected note %s for %s, got nil", tt.wantPath, tt.href)
				}
				assert.Equal(t, note.Path, tt.wantPath)
			}
		})
	}
}

func TestServer_fileExistsForLink(t *testing.T) {
	dir := t.TempDir()

	err := os.WriteFile(filepath.Join(dir, "image.png"), []byte("png"), 0o644)
	assert.Nil(t, err)
	err = os.MkdirAll(filepath.Join(dir, "sub"), 0o755)
	assert.Nil(t, err)
	err = os.WriteFile(filepath.Join(dir, "sub", "doc.pdf"), []byte("pdf"), 0o644)
	assert.Nil(t, err)

	f, err := fs.NewFileStorage(dir, &util.NullLogger)
	assert.Nil(t, err)

	server := &Server{fs: f}
	notebook := &core.Notebook{Path: dir}
	subDir := filepath.Join(dir, "sub")

	tests := []struct {
		name          string
		href          string
		relativeToDir string
		want          bool
	}{{
		name:          "relative link to existing file",
		href:          "doc.pdf",
		relativeToDir: subDir,
		want:          true,
	}, {
		name:          "relative link with parent traversal",
		href:          "../image.png",
		relativeToDir: subDir,
		want:          true,
	}, {
		name:          "relative link to missing file",
		href:          "missing.png",
		relativeToDir: subDir,
		want:          false,
	}, {
		name:          "notebook-root path to existing file",
		href:          "/image.png",
		relativeToDir: subDir,
		want:          true,
	}, {
		name:          "notebook-root path to missing file",
		href:          "/missing.png",
		relativeToDir: subDir,
		want:          false,
	}, {
		name:          "filesystem absolute path to existing file",
		href:          filepath.Join(dir, "image.png"),
		relativeToDir: subDir,
		want:          true,
	}, {
		name:          "filesystem absolute path to missing file",
		href:          filepath.Join(dir, "missing.png"),
		relativeToDir: subDir,
		want:          false,
	}, {
		name:          "directory is not a file",
		href:          ".",
		relativeToDir: subDir,
		want:          false,
	}, {
		name:          "URL is ignored",
		href:          "https://example.com/image.png",
		relativeToDir: subDir,
		want:          false,
	}}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			link := documentLink{Href: tt.href, RelativeToDir: tt.relativeToDir}
			assert.Equal(t, server.fileExistsForLink(link, notebook), tt.want)
		})
	}
}

// Opening a notebook for the first time through the server must refresh its
// index, like the CLI does before running a command. Otherwise, a notebook
// opened on demand stays unindexed and link completion returns no items until
// a note is saved.
func TestServer_notebookOf_refreshesIndexOnFirstUse(t *testing.T) {
	fixture := getNotebookFixture("completion")

	fs, err := fs.NewFileStorage(fixture.Path, &util.NullLogger)
	if err != nil {
		t.Fatal(err)
	}
	fixture.FS = fs

	// Empty index: the notebook was never indexed.
	db, err := sqlite.OpenInMemory()
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()

	config := core.NewDefaultConfig()
	parser := markdown.NewParser(markdown.ParserOpts{
		HashtagEnabled: true,
	}, &util.NullLogger)

	store := core.NewNotebookStore(config, core.NotebookStorePorts{
		FS:             fs,
		TemplateLoader: &core.NullTemplateLoader,
		NotebookFactory: func(path string, config core.Config) (*core.Notebook, error) {
			return core.NewNotebook(path, config, core.NotebookPorts{
				NoteIndex:         sqlite.NewNoteIndex(path, db, &util.NullLogger, config.Note.Extension),
				NoteContentParser: parser,
				FS:                fs,
				TemplateLoaderFactory: func(lang string) (core.TemplateLoader, error) {
					return &core.NullTemplateLoader, nil
				},
				Logger: &util.NullLogger,
			}), nil
		},
	})

	server := &Server{
		notebooks: store,
		documents: newDocumentStore(fs, &util.NullLogger),
		logger:    &util.NullLogger,
	}

	path := filepath.Join(fixture.Path, "Item1.md")
	content, err := os.ReadFile(path)
	assert.Nil(t, err)
	doc := &document{Path: path, Content: string(content)}

	notebook, err := server.notebookOf(doc)
	assert.Nil(t, err)

	notes, err := notebook.FindMinimalNotes(core.NoteFindOpts{})
	assert.Nil(t, err)
	if len(notes) < 1 {
		t.Fatalf("expected the notebook to be indexed, got %d notes", len(notes))
	}

	items, err := server.buildInvokedCompletionList(notebook, doc, protocol.Position{Line: 3, Character: 2})
	assert.Nil(t, err)
	if len(items) < 1 {
		t.Fatal("expected link completion items after opening the notebook")
	}
}
