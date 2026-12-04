package main

import (
	"fmt"
	"os"
	"path/filepath"

	"github.com/sahil87/fab-kit/src/go/fab/internal/dispatch"
	"github.com/spf13/cobra"
)

const (
	reusePublishingMarker = ".publishing"
	reuseReplacementStage = "replacement"
)

func reuseBackupDir(dir, stage string) string {
	return filepath.Join(dir, "."+stage+"-reuse-backup")
}

func reuseTargetFiles(dir, stage string) []string {
	return append([]string{dispatch.YAMLPath(dir, stage), dispatch.PromptPath(dir, stage)}, dispatchAttemptFiles(dir, stage)...)
}

// publishReusedPane keeps the prior attempt on disk until the new record and
// prompt are in place. The backup directory's final rename commits the new
// attempt, so a retry cannot restore a partially deleted backup.
func publishReusedPane(cmd *cobra.Command, dir, stage string, prompt []byte, record *dispatch.Dispatch) (err error) {
	backupDir := reuseBackupDir(dir, stage)
	if err := os.Mkdir(backupDir, 0o700); err != nil {
		return fmt.Errorf("create dispatch backup: %w", err)
	}
	defer func() {
		if err != nil {
			if restoreErr := restoreReusedPaneFiles(dir, stage); restoreErr != nil {
				fmt.Fprintf(cmd.ErrOrStderr(), "warning: %v\n", restoreErr)
			}
		}
	}()

	if err := moveReuseBackup(dir, stage, backupDir); err != nil {
		return err
	}
	if err := os.WriteFile(filepath.Join(backupDir, reusePublishingMarker), nil, 0o600); err != nil {
		return fmt.Errorf("mark dispatch publication: %w", err)
	}
	if err := writeDispatchPrompt(dispatch.PromptPath(dir, stage), prompt); err != nil {
		return err
	}
	// Keep the atomic writer's temporary file in the backup directory so
	// recovery cleans it up if the process stops during the write.
	if err := dispatch.Save(backupDir, reuseReplacementStage, record); err != nil {
		return err
	}
	if err := os.Rename(dispatch.YAMLPath(backupDir, reuseReplacementStage), dispatch.YAMLPath(dir, stage)); err != nil {
		return fmt.Errorf("publish dispatch record: %w", err)
	}

	committedDir := backupDir + "-committed"
	if err := os.Rename(backupDir, committedDir); err != nil {
		return fmt.Errorf("commit dispatch publication: %w", err)
	}
	if err := os.RemoveAll(committedDir); err != nil {
		fmt.Fprintf(cmd.ErrOrStderr(), "warning: could not remove committed dispatch backup %s: %v\n", committedDir, err)
	}
	return nil
}

func moveReuseBackup(dir, stage, backupDir string) error {
	for _, path := range reuseTargetFiles(dir, stage) {
		info, err := os.Lstat(path)
		if os.IsNotExist(err) {
			continue
		}
		if err != nil {
			return fmt.Errorf("inspect %s for backup: %w", path, err)
		}
		if info.IsDir() {
			return fmt.Errorf("back up %s: expected a dispatch file, found a directory", path)
		}
		if err := os.Rename(path, filepath.Join(backupDir, filepath.Base(path))); err != nil {
			return fmt.Errorf("back up %s: %w", path, err)
		}
	}
	return nil
}

func recoverReusedPane(dir, stage string) error {
	if err := restoreReusedPaneFiles(dir, stage); err != nil {
		return err
	}
	committedDir := reuseBackupDir(dir, stage) + "-committed"
	if err := os.RemoveAll(committedDir); err != nil {
		return fmt.Errorf("remove committed dispatch backup %s: %w", committedDir, err)
	}
	return nil
}

func restoreReusedPaneFiles(dir, stage string) error {
	backupDir := reuseBackupDir(dir, stage)
	info, err := os.Lstat(backupDir)
	if os.IsNotExist(err) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("inspect dispatch backup: %w", err)
	}
	if !info.IsDir() {
		return fmt.Errorf("dispatch backup %s is not a directory", backupDir)
	}

	paths := reuseTargetFiles(dir, stage)
	marker := filepath.Join(backupDir, reusePublishingMarker)
	switch _, err := os.Lstat(marker); {
	case err == nil:
		// The marker means all old files have been moved aside. Remove the
		// replacement files before removing the marker, then restore. If
		// interrupted again, the retry will not remove already restored files.
		for _, path := range []string{dispatch.YAMLPath(dir, stage), dispatch.PromptPath(dir, stage), marker} {
			if err := os.Remove(path); err != nil && !os.IsNotExist(err) {
				return fmt.Errorf("discard partial dispatch publication %s: %w", path, err)
			}
		}
	case !os.IsNotExist(err):
		return fmt.Errorf("inspect dispatch publication marker: %w", err)
	}

	// Restore the record last, once its completion signals are back in place.
	for i := len(paths) - 1; i >= 0; i-- {
		path := paths[i]
		backupPath := filepath.Join(backupDir, filepath.Base(path))
		if err := os.Rename(backupPath, path); err != nil && !os.IsNotExist(err) {
			return fmt.Errorf("restore %s from %s: %w", path, backupPath, err)
		}
	}
	if err := os.RemoveAll(backupDir); err != nil {
		return fmt.Errorf("remove dispatch backup %s: %w", backupDir, err)
	}
	return nil
}
