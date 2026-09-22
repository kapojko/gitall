package main

import (
	"fmt"
	"os"
	"path/filepath"

	"gitall/internal/status"

	"github.com/spf13/cobra"
)

var (
	dirFlag      []string
	parallelFlag int
)

var rootCmd = &cobra.Command{
	Use:   "gitall",
	Short: "gitall is a CLI utility to recursively walk directories with git projects",
	Long:  `gitall recursively walks subdirectories and collects git status from all repositories.`,
	RunE: func(cmd *cobra.Command, args []string) error {
		if parallelFlag < 1 {
			return fmt.Errorf("invalid value for --parallel: must be at least 1 (got %d)", parallelFlag)
		}

		dirs := dirFlag
		if len(dirs) == 0 {
			dirs = []string{"."}
		}

		for i, dir := range dirs {
			absDir, err := filepath.Abs(dir)
			if err != nil {
				return fmt.Errorf("invalid directory %q: %w", dir, err)
			}

			if err := status.RunStatus(absDir, parallelFlag); err != nil {
				return err
			}

			if i < len(dirs)-1 {
				fmt.Fprintln(cmd.OutOrStdout())
			}
		}

		return nil
	},
}

func main() {
	rootCmd.Flags().StringSliceVar(&dirFlag, "dir", nil, "starting directory; can be specified multiple times (default: current directory)")
	rootCmd.Flags().IntVar(&parallelFlag, "parallel", 8, "number of parallel workers used to walk each directory tree (default: 8)")

	if err := rootCmd.Execute(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
