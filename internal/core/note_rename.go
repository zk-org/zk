package core

import (
	"errors"
	"fmt"
	"path/filepath"
	"slices"
	"sort"
	"strings"
)

// RenameOpts holds a set of options for renaming notes.
type RenameOpts struct {
	// File/dir to be moved, relative to notebook root.
	OldPath string
	// Destination to move the file/dir to, relative to notebook root.
	NewPath string
	// Whether to apply the edit, or just make and verify a plan.
	DryRun bool
	// Whether to overwrite files at the destination.
	Force bool
}

type RenamePlan struct {
	OldPath string
	NewPath string
	Edits   []FileEdit
}

type FileEdit struct {
	// Path that the edit applies to relative to notebook root.
	Path string
	// List of edits to make to that file,
	// Sorted by EditStart field.
	// Guaranteed to be non-overlapping.
	Edits []Edit
}

type Edit struct {
	// The content before the edit
	// (used for checking and rolling back.)
	OldContent string
	// The content to replace OldContent with
	NewContent string
	// The byte offset of the first byte of OldContent
	EditStart int
	// The byte offset of the byte *after* the last byte of OldContent.
	// (inclusive-exclusive range)
	EditEnd int
}

var errRenameDryRun = errors.New("Rename Dry Run")

// Rename renames a note or directory of notes, keeping note links intact.
// TODO: Currently does not work with non-note links, such as image links.
// Doing so requires much more invasive changes
// If DryRun is set, only returns a RenamePlan.
func (n *Notebook) Rename(opts RenameOpts) (RenamePlan, error) {
	renamePlan := RenamePlan{}
	renamePlan.OldPath = filepath.Clean(opts.OldPath)
	renamePlan.NewPath = filepath.Clean(opts.NewPath)
	if renamePlan.OldPath == renamePlan.NewPath {
		return RenamePlan{}, fmt.Errorf("rename: old path and new path are the same, nothing to move")
	}
	if renamePlan.OldPath == "." {
		return RenamePlan{}, fmt.Errorf("rename: old path is notebook root")
	}
	if renamePlan.NewPath == "." {
		return RenamePlan{}, fmt.Errorf("rename: new path is notebook root")
	}

	if !filepath.IsLocal(renamePlan.NewPath) {
		return RenamePlan{}, fmt.Errorf("rename: newpath is not descendant of notebook root.")
	}

	oldPathIsFile, err := n.fs.FileExists(filepath.Join(n.Path, renamePlan.OldPath))
	if err != nil {
		return RenamePlan{}, fmt.Errorf("rename: %w", err)
	}
	oldPathIsDir, err := n.fs.DirExists(filepath.Join(n.Path, renamePlan.OldPath))
	if err != nil {
		return RenamePlan{}, fmt.Errorf("rename: %w", err)
	}
	if !oldPathIsFile && !oldPathIsDir {
		return RenamePlan{}, fmt.Errorf("rename: %s: does not exist", renamePlan.OldPath)
	}
	newPathIsFile, err := n.fs.FileExists(filepath.Join(n.Path, renamePlan.NewPath))
	if err != nil {
		return RenamePlan{}, fmt.Errorf("rename: %w", err)
	}
	newPathIsDir, err := n.fs.DirExists(filepath.Join(n.Path, renamePlan.NewPath))
	if err != nil {
		return RenamePlan{}, fmt.Errorf("rename: %w", err)
	}

	if oldPathIsDir {
		rel, err := filepath.Rel(renamePlan.OldPath, renamePlan.NewPath)
		if err != nil {
			return RenamePlan{}, fmt.Errorf("rename: %w", err)
		}
		if filepath.IsLocal(rel) {
			return RenamePlan{}, fmt.Errorf("rename: newpath is a descendant of oldpath.")
		}
	}

	if !opts.Force {
		if newPathIsFile || newPathIsDir {
			return RenamePlan{}, fmt.Errorf("rename: %s: path already exists", renamePlan.NewPath)
		}
	} else if newPathIsFile || newPathIsDir {
		if newPathIsFile != oldPathIsFile {
			return RenamePlan{}, fmt.Errorf("rename: %s -> %s: files cannot overwrite directories, and directories cannot overwrite files", renamePlan.OldPath, renamePlan.NewPath)
		}
		if newPathIsDir {
			absNewPath := filepath.Join(n.Path, renamePlan.NewPath)
			newDirIsEmpty, err := n.fs.DirIsEmpty(absNewPath)
			if err != nil {
				return RenamePlan{}, fmt.Errorf("rename: %w", err)
			}
			if !newDirIsEmpty {
				return RenamePlan{}, fmt.Errorf("rename: %s: directory not empty", renamePlan.NewPath)
			}
		}
	}

	err = n.index.Commit(func(idx NoteIndex) error {
		toMove, err := findMoveSet(idx, renamePlan.OldPath, oldPathIsFile)
		if err != nil {
			return err
		}

		if opts.Force && newPathIsFile {
			overwrittenNote, err := findIndexedNoteByPath(idx, renamePlan.NewPath)
			if err != nil {
				return err
			}
			if overwrittenNote != nil {
				err = idx.UpdateLinkTargets(overwrittenNote.ID, toMove[0].ID)
				if err != nil {
					return err
				}
				err = idx.Remove(overwrittenNote.Path)
				if err != nil {
					return err
				}
			}

		}

		affectedLinks, err := findAffected(idx, toMove)
		if err != nil {
			return err
		}

		err = repoint(idx, toMove, renamePlan.OldPath, renamePlan.NewPath)
		if err != nil {
			return err
		}

		renamePlan.Edits, err = n.buildEdits(idx, affectedLinks)
		if err != nil {
			return err
		}

		for _, edit := range renamePlan.Edits {
			err = n.verifyEdit(edit)
			if err != nil {
				return err
			}
		}

		if opts.DryRun {
			return errRenameDryRun
		}

		for _, edit := range renamePlan.Edits {
			err = n.applyEdit(edit)
			if err != nil {
				return err
			}
		}

		err = n.fs.Rename(filepath.Join(n.Path, renamePlan.OldPath), filepath.Join(n.Path, renamePlan.NewPath))
		if err != nil {
			return err
		}

		// reindex all touched notes.
		// This would be so much simpler with proper iterator mapping support.
		pathsToReindex := make(map[string]struct{})
		movedIds := make([]NoteID, 0, len(toMove))
		movedOldPaths := make(map[string]struct{})
		for _, note := range toMove {
			movedIds = append(movedIds, note.ID)
			movedOldPaths[note.Path] = struct{}{}
		}
		// find the notes new path in the index
		moved, err := idx.FindMinimal(NoteFindOpts{IncludeIDs: movedIds})
		if err != nil {
			return err
		}
		for _, note := range moved {
			pathsToReindex[note.Path] = struct{}{}
		}
		for _, edit := range renamePlan.Edits {
			_, moved := movedOldPaths[edit.Path]
			if !moved {
				pathsToReindex[edit.Path] = struct{}{}
			}
		}
		for path, _ := range pathsToReindex {
			note, err := n.ParseNoteAt(filepath.Join(n.Path, path))
			if err != nil {
				return err
			}
			err = idx.Update(*note)
			if err != nil {
				return err
			}
		}

		return nil
	})
	if err != nil {
		if errors.Is(err, errRenameDryRun) {
			return renamePlan, nil
		}
		return RenamePlan{}, fmt.Errorf("rename: %w", err)
	}

	return renamePlan, nil

}

func (n *Notebook) verifyEdit(edit FileEdit) error {

	abspath := filepath.Join(n.Path, edit.Path)
	fileContents, err := n.fs.Read(abspath)
	if err != nil {
		return err
	}
	for _, subEdit := range edit.Edits {
		// could be invalid if the file has shortened since the last index.
		if !(0 <= subEdit.EditStart && subEdit.EditStart < subEdit.EditEnd && subEdit.EditEnd <= len(fileContents)) {
			return fmt.Errorf("editCheck: offsets inconsistent with file size of %s", edit.Path)
		}
		// dont want to mangle things if the file has changed since the last index.
		if string(fileContents[subEdit.EditStart:subEdit.EditEnd]) != subEdit.OldContent {
			return fmt.Errorf("editCheck: %s contents does not match the index between %d:%d", edit.Path, subEdit.EditStart, subEdit.EditEnd)
		}
	}
	return nil
}

func (n *Notebook) applyEdit(edit FileEdit) error {
	abspath := filepath.Join(n.Path, edit.Path)
	fileContents, err := n.fs.Read(abspath)
	if err != nil {
		return err
	}
	// we apply the edits in reverse order in order to keep early edits from modifying the byte offsets of later ones.
	for _, subEdit := range slices.Backward(edit.Edits) {
		fileContents = slices.Replace(fileContents, subEdit.EditStart, subEdit.EditEnd, []byte(subEdit.NewContent)...)
	}
	return n.fs.Replace(abspath, fileContents)
}

func (n *Notebook) buildEdits(idx NoteIndex, affected map[string][]ResolvedLink) ([]FileEdit, error) {
	ret := make([]FileEdit, 0, len(affected))
	formatter, err := n.NewLinkFormatter()
	if err != nil {
		return nil, err
	}
	for path, links := range affected {
		edits := make([]Edit, 0, len(links))
		notes, err := idx.Find(NoteFindOpts{IncludeIDs: []NoteID{links[0].SourceID}})
		if err != nil {
			return nil, err
		}
		// Absent an error, links[0].SourceID will always give a search return of *exactly* one note.
		note := notes[0]
		for _, link := range links {
			// reject neuron links, as we cannot reconstruct them.
			if link.Type == LinkTypeWikiLink && len(link.Rels) > 0 {
				return nil, fmt.Errorf("buildEdits: Neuron links are not supported at this time. (link from %s:%d -> %s)", link.SourcePath, link.LinkStart, link.TargetPath)
			}
			if !(0 <= link.LinkStart && link.LinkStart < link.LinkEnd && link.LinkEnd <= len(note.RawContent)) {
				return nil, fmt.Errorf("buildEdits: miscalculation when building edits for %s -> %s", link.SourcePath, link.TargetPath)
			}
			oldContent := string(note.RawContent[link.LinkStart:link.LinkEnd])
			targets, err := idx.FindMinimal(NoteFindOpts{IncludeIDs: []NoteID{link.TargetID}})
			if err != nil {
				return nil, err
			}
			// same here, ID lookup from an ID we *know* exists.
			target := targets[0]
			ctx, err := NewLinkFormatterContext(
				NotebookPath{
					Path:       target.Path,
					BasePath:   n.Path,
					WorkingDir: filepath.Dir(filepath.Join(n.Path, note.Path)),
				},
				link.Title, target.Metadata)
			if err != nil {
				return nil, err
			}

			newContent, err := formatter(ctx)
			if err != nil {
				return nil, err
			}

			edit := Edit{
				OldContent: oldContent,
				NewContent: newContent,
				EditStart:  link.LinkStart,
				EditEnd:    link.LinkEnd,
			}

			// parse the generated link.
			err = n.CheckLink(idx, edit.NewContent, note.Path, link.TargetID)
			if err != nil {
				return nil, fmt.Errorf("%s:%d: %w", path, link.LinkStart, err)
			}
			if oldContent != newContent {
				edits = append(edits, edit)
			}
		}
		sort.Slice(edits, func(i, j int) bool {
			return edits[i].EditStart < edits[j].EditStart
		})
		ret = append(ret, FileEdit{
			Path:  path,
			Edits: edits,
		})
	}
	sort.Slice(ret, func(i, j int) bool {
		return ret[i].Path < ret[j].Path
	})
	return ret, nil
}

func (n *Notebook) CheckLink(idx NoteIndex, newLink string, sourcePath string, target NoteID) error {
	parsed, err := n.ParseNoteWithContent(
		filepath.Join(n.Path, sourcePath),
		[]byte(newLink),
	)
	if err != nil {
		return fmt.Errorf("parse generated link: %w", err)
	}
	if len(parsed.Links) != 1 {
		return fmt.Errorf("expected one link in generated text %q", newLink)
	}
	generated := parsed.Links[0]

	// check that our new href resolves to the correct note.
	resolvedID, err := idx.ResolveLink(generated.Href, generated.Type)
	if err != nil {
		return err
	}
	if !resolvedID.IsValid() {
		return fmt.Errorf("generated href %s does not resolve", newLink)
	}
	if resolvedID != target {
		return fmt.Errorf("generated href %s resolves to the wrong note", newLink)
	}
	return nil
}

// repoint repoints the notes path columns in the index to the new path.
func repoint(idx NoteIndex, toMove []MinimalNote, oldPath string, newPath string) error {
	for _, note := range toMove {
		newNotePath := newPath + strings.TrimPrefix(note.Path, oldPath)
		err := idx.UpdatePath(note.ID, newNotePath)
		if err != nil {
			return fmt.Errorf("%s -> %s: %w", note.Path, newNotePath, err)
		}
	}
	return nil
}

// findAffected finds all ResolvedLinks that need to be changed,
// grouped by the path for easy edit batching.
// This is a separate step,
// as a repoint alters SourcePath.
func findAffected(idx NoteIndex, movedNotes []MinimalNote) (map[string][]ResolvedLink, error) {
	ids := make([]NoteID, 0, len(movedNotes))
	for _, note := range movedNotes {
		ids = append(ids, note.ID)
	}
	candidates, err := idx.FindLinksTouchingNotes(ids)
	if err != nil {
		return nil, err
	}
	// Moved notes have different rules for including in the rewrite set than notes outside the move.
	movedSet := make(map[NoteID]struct{}, len(movedNotes))
	for _, id := range ids {
		movedSet[id] = struct{}{}
	}

	affected := make(map[string][]ResolvedLink)
	for _, candidate := range candidates {
		// check for links with invalid IDs (external/broken) or offsets.
		if (!candidate.SourceID.IsValid() || !candidate.TargetID.IsValid()) || (candidate.LinkStart < 0 || candidate.LinkEnd < 0) {
			continue
		}

		_, moved := movedSet[candidate.SourceID]
		_, targetsMoved := movedSet[candidate.TargetID]

		// links that point a note being moved always need to be rewritten.
		// Markdown links in notes that are being moved may have relative paths that must be rewritten.
		if targetsMoved || (moved && candidate.Type == LinkTypeMarkdown) {
			affected[candidate.SourcePath] = append(affected[candidate.SourcePath], candidate)
		}
	}
	return affected, nil
}

func findIndexedNoteByPath(idx NoteIndex, path string) (*MinimalNote, error) {
	candidates, err := idx.FindMinimal(NoteFindOpts{
		IncludeHrefs:      []string{path},
		AllowPartialHrefs: false,
	})
	if err != nil {
		return nil, err
	}
	for _, candidate := range candidates {
		if candidate.Path == path {
			return &candidate, nil
		}
	}
	return nil, nil
}

// findMoveSet finds all notes that will be moved.
// In the trivial case of moving a note, will just return that note.
// In the case of moving a directory, will return all notes in that dir and subdirectories.
func findMoveSet(idx NoteIndex, oldPath string, oldPathIsFile bool) ([]MinimalNote, error) {
	if oldPathIsFile {
		note, err := findIndexedNoteByPath(idx, oldPath)
		if err != nil {
			return nil, err
		}
		if note == nil {
			return nil, fmt.Errorf("%s: no indexed notes to move", oldPath)
		}
		return []MinimalNote{*note}, nil
	} else {
		// even with AllowPartialHrefs false, prefixes match.
		candidates, err := idx.FindMinimal(NoteFindOpts{
			IncludeHrefs:      []string{oldPath},
			AllowPartialHrefs: false,
		})
		if err != nil {
			return nil, err
		}
		prefix := oldPath + string(filepath.Separator)
		toMove := []MinimalNote{}
		for _, candidate := range candidates {
			// We use HasPrefix here because FileStorage.IsDescendantOf canonicalizes first,
			// so things get weird with symlinks in a way that can break moving in a notebook with them.
			if strings.HasPrefix(candidate.Path, prefix) {
				toMove = append(toMove, candidate)
			}
		}
		if len(toMove) == 0 {
			return nil, fmt.Errorf("%s: no indexed notes to move", oldPath)
		}
		return toMove, nil
	}
}
