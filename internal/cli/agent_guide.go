package cli

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"

	"github.com/spf13/cobra"

	"github.com/castrowithcee/qatlas-host/agentguide"
	"github.com/castrowithcee/qatlas-host/internal/nofollow"
)

// newAgentGuideCommand prints the guide for agents of this version, or writes it as a skill file.
func newAgentGuideCommand() *cobra.Command {
	var write string
	var overwrite bool
	cmd := &cobra.Command{
		Use:   "agent-guide [--write <folder> [--overwrite]]",
		Short: "Print the guide for agents of this version as a SKILL.md",
		Long: "agent-guide prints the guide for agents that matches this version of qhost: what an agent may read, change\n" +
			"and propose, the rules for every module, the machine-readable outputs and a map to the help of each module. It is Markdown in the open SKILL.md format,\n" +
			"with the frontmatter name and description, so any agent that reads that format can take it over. It needs no sudo.\n" +
			"With --write <folder> it writes <folder>/qhost/SKILL.md instead of printing: the folder must exist, the folder\n" +
			"qhost is created, and no link is followed. An existing SKILL.md is never replaced unless --overwrite is given.",
		RunE: func(c *cobra.Command, _ []string) error {
			text := agentguide.Text(version)
			if write == "" {
				_, err := fmt.Fprint(c.OutOrStdout(), text)
				return err
			}
			return writeAgentGuide(write, text, overwrite)
		},
	}
	cmd.Flags().StringVar(&write, "write", "", "write <folder>/qhost/SKILL.md instead of printing the guide")
	cmd.Flags().BoolVar(&overwrite, "overwrite", false, "with --write: replace an existing SKILL.md")
	return cmd
}

// writeAgentGuide writes text to <folder>/qhost/SKILL.md without following a link on or below the folder.
func writeAgentGuide(folder, text string, overwrite bool) (err error) {
	abs, err := filepath.Abs(folder)
	if err != nil {
		return err
	}
	root, err := nofollow.Open(abs, "")
	if err != nil {
		return err
	}
	defer root.Close()
	dir, err := root.MkdirSub("qhost", 0o755)
	if err != nil {
		return err
	}
	defer dir.Close()
	const name = "SKILL.md"
	if !overwrite {
		f, err := dir.Create(name, 0o644)
		if errors.Is(err, fs.ErrExist) {
			return fmt.Errorf("%s already exists; use --overwrite to replace it", filepath.Join(dir.Path(), name))
		}
		if err != nil {
			return err
		}
		return writeAndClose(f, text)
	}
	tmp, err := dir.CreateTemp(".SKILL-*.tmp", 0o644)
	if err != nil {
		return err
	}
	tmpName := filepath.Base(tmp.Name())
	if err := writeAndClose(tmp, text); err != nil {
		_ = dir.Remove(tmpName)
		return err
	}
	if err := dir.Rename(tmpName, name); err != nil {
		_ = dir.Remove(tmpName)
		return err
	}
	return nil
}

func writeAndClose(f *os.File, text string) error {
	_, err := f.WriteString(text)
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	return err
}
