package main

import (
	"fmt"

	"github.com/spf13/cobra"
)

func removedPaneStub(verb, replacement string) *cobra.Command {
	return removedStub(verb, fmt.Sprintf("`fab pane %s` was removed. Use `%s`", verb, replacement))
}
