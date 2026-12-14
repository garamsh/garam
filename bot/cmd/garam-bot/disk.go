package main

import (
	"encoding/json"

	"github.com/spf13/cobra"

	"github.com/garamsh/garam/bot/pkg/diskusage"
)

// newDiskCommand prints the room on the volume holding a path, which the default cluster's manager reads
// through a Machine's exec to stop a Bot whose data volume is full (garam ADR-0310).
func newDiskCommand() *cobra.Command {
	return &cobra.Command{
		Use:   diskusage.Command + " PATH",
		Short: "Print the size of the volume holding PATH and the room left on it, as JSON",
		Args:  cobra.ExactArgs(1),
		RunE: func(command *cobra.Command, args []string) error {
			usage, err := diskusage.Measure(args[0])
			if err != nil {
				return err
			}

			return json.NewEncoder(command.OutOrStdout()).Encode(usage)
		},
	}
}
