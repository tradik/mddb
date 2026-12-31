package main

import (
	"os"

	"github.com/spf13/cobra"
)

// Global flags. They are package-level because cobra binds them once per
// command tree; newRootCmd resets them so a second tree — which only tests
// build — starts from the documented defaults rather than the previous run's.
var (
	serverURL  string
	outputJSON bool
	verbose    bool
	apiKey     string // API key for authentication
	token      string // JWT token for authentication
)

// defaultServerURL is where the CLI looks for a server when told nothing else.
const defaultServerURL = "http://localhost:11023"

// serverEnv overrides defaultServerURL; --server overrides both. The README
// documented it for years before the CLI read it (fixed in 2.18.9).
const serverEnv = "MDDB_SERVER"

// apiKeyEnv is the default for --api-key: a git hook (AGT-006) reads the key
// from the environment instead of holding it in a file.
const apiKeyEnv = "MDDB_API_KEY" // #nosec G101 -- the name of a variable, not a key

// defaultServer is MDDB_SERVER when set, defaultServerURL otherwise.
func defaultServer() string {
	if u := os.Getenv(serverEnv); u != "" {
		return u
	}
	return defaultServerURL
}

// newRootCmd builds the whole command tree.
func newRootCmd() *cobra.Command {
	serverURL, outputJSON, verbose, apiKey, token = defaultServer(), false, false, os.Getenv(apiKeyEnv), ""

	rootCmd := &cobra.Command{
		Use:   "mddb-cli",
		Short: "MDDB command-line client",
		Long: `mddb-cli is a command-line client for MDDB (Markdown Database).
It provides an interface similar to mysql-client for managing markdown documents.`,
		// OPS-019: the release workflow's -X main.Version had nothing to
		// write to, so this literal was every released binary's answer.
		// #467: the commit follows the version, so local builds differ.
		Version: VersionLine(),
	}

	rootCmd.PersistentFlags().StringVarP(&serverURL, "server", "s", defaultServer(), "MDDB server URL (env "+serverEnv+")")
	rootCmd.PersistentFlags().BoolVarP(&outputJSON, "json", "j", false, "Output raw JSON")
	rootCmd.PersistentFlags().BoolVarP(&verbose, "verbose", "v", false, "Verbose output")
	rootCmd.PersistentFlags().StringVar(&apiKey, "api-key", os.Getenv(apiKeyEnv), "API key for authentication (env "+apiKeyEnv+")")
	rootCmd.PersistentFlags().StringVar(&token, "token", "", "JWT token for authentication")

	rootCmd.AddCommand(
		newAddCmd(), newGetCmd(), newImportURLCmd(), newSetTTLCmd(),
		newSearchCmd(), newFTSCmd(), newVectorSearchCmd(), newAutoindexCmd(), newReferenceCmd(), newEvalCmd(), newGainCmd(), newAliasCmd(), newReindexSwapCmd(),
		newVectorReindexCmd(), newVectorStatsCmd(),
		newExportCmd(), newBackupCmd(), newRestoreCmd(), newTruncateCmd(), newStatsCmd(), newReplicationCmd(), newPlacementCmd(),
		newWebhookCmd(), newSyncCmd(), newSchemaCmd(), newValidateCmd(),
		newLoginCmd(), newAPIKeyCmd(),
		newGraphQLCmd(), newPlaygroundCmd(), newCorpusCmd(), newDicomCmd(),
		newDiagnoseCmd(), newSelfUpdateCmd(), newPlanCmd(),
	)

	return rootCmd
}
