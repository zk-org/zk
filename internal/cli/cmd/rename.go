package cmd

import (
	"fmt"

	"github.com/zk-org/zk/internal/cli"
	"github.com/zk-org/zk/internal/core"
)

// Rename moves a note or directory of notes.
type Rename struct {
	OldPath string `arg type:"path" help:"File or directory to move"`
	NewPath string `arg type:"path" help:"Destination of the moved file or directory"`
	Force   bool   `short:f help:"Overwrite file if there is already a file at the destination."`
	DryRun  bool   `help:"Do not affect the filesystem, only show what would be moved and edited."`
}

func (cmd *Rename) Run(container *cli.Container) error {
	notebook, err := container.CurrentNotebook()
	if err != nil {
		return err
	}

	oldPath, err := notebook.RelPath(cmd.OldPath)
	if err != nil {
		return err
	}
	newPath, err := notebook.RelPath(cmd.NewPath)
	if err != nil {
		return err
	}
	renameOpts := core.RenameOpts{
		OldPath: oldPath,
		NewPath: newPath,
		DryRun:  cmd.DryRun,
		Force:   cmd.Force,
	}
	plan, err := notebook.Rename(renameOpts)
	if err != nil {
		return err
	}
	totalLinks := 0
	for _, file := range plan.Edits {
		totalLinks += len(file.Edits)
	}
	if cmd.DryRun {
		fmt.Printf("would move %q -> %q\n", plan.OldPath, plan.NewPath)
		fmt.Printf("would update %d links in %d files\n", totalLinks, len(plan.Edits))
		for _, file := range plan.Edits {
			fmt.Printf("\t%q:\n", file.Path)
			for _, edit := range file.Edits {
				fmt.Printf("\t\t%q -> %q\n", edit.OldContent, edit.NewContent)
			}
		}
	} else {
		fmt.Printf("%q -> %q\n", plan.OldPath, plan.NewPath)
		fmt.Printf("updated %d links in %d files\n", totalLinks, len(plan.Edits))
		for _, file := range plan.Edits {
			fmt.Printf("\t%q: %d links rewritten\n", file.Path, len(file.Edits))
		}
	}
	return nil
}
