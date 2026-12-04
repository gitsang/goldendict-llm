package main

import "testing"

// A dictionary lookup word must never be mistaken for a subcommand name.
func TestRootCommandTreatsWordsAsArguments(t *testing.T) {
	for _, word := range []string{"abandon", "serve", "help", "completion"} {
		cmd, args, err := rootCmd.Find([]string{word})
		if err != nil {
			t.Fatalf("Find(%q): %v", word, err)
		}
		if cmd != rootCmd {
			t.Fatalf("word %q was routed to subcommand %q", word, cmd.Name())
		}
		if len(args) != 1 || args[0] != word {
			t.Fatalf("word %q: args = %v", word, args)
		}
	}
}
