package cmd

import (
	"errors"
	"fmt"
	"os"

	"github.com/spf13/cobra"
	"tomclient/auth"
	"tomclient/tomapi"
)

var (
	apiURL    string
	configDir string
	profile   string
	resolve   bool
	client    *tomapi.Client
	Version   = "3.3.0"
)

var rootCmd = &cobra.Command{
	Use:     "tomclient",
	Short:   "Tom Smykowski network automation client",
	Version: Version,
	Long: `A CLI client for the Tom Smykowski network automation broker service.

Features:
  - Authentication: OAuth (PKCE), API keys, or none
  - Device commands: Execute commands on network devices
  - Inventory: Export and cache device lists
  - Autocomplete: Shell completion for device names`,
	SilenceUsage: false,
	PersistentPreRun: func(cmd *cobra.Command, args []string) {
		if cmd.Name() == "auth" || cmd.Parent() != nil && cmd.Parent().Name() == "auth" {
			return
		}

		cfg, err := loadConfig()
		if err != nil {
			fmt.Fprintf(os.Stderr, "Error loading config: %v\n", err)
			os.Exit(1)
		}

		if err := cfg.Validate(); err != nil {
			fmt.Fprintf(os.Stderr, "Configuration error: %v\n", err)
			os.Exit(1)
		}

		client = createClient(getAPIURL(cfg), cfg)
		if !cmd.Flags().Changed("resolve") {
			resolve = cfg.ResolveDNS
		}
	},
}

func Execute() {
	err := rootCmd.Execute()
	if errors.Is(err, errNoResultYet) {
		os.Exit(2)
	}
	if err != nil {
		os.Exit(1)
	}
}

func init() {
	rootCmd.PersistentFlags().StringVarP(&apiURL, "api-url", "a", getDefaultAPIURL(), "Tom API server URL")
	rootCmd.PersistentFlags().StringVar(&configDir, "config-dir", auth.GetConfigDir(), "Config directory path")
	rootCmd.PersistentFlags().StringVar(&profile, "profile", os.Getenv("TOM_PROFILE"), "Configuration profile to use instead of the active one")
	rootCmd.PersistentFlags().BoolVar(&resolve, "resolve", false, "Look the device name up in DNS here, and give Tom its address (default from the profile's resolve_dns)")
}

func loadConfig() (*auth.Config, error) {
	return auth.LoadConfigForProfile(configDir, profile)
}

func getDefaultAPIURL() string {
	if url := os.Getenv("TOM_API_URL"); url != "" {
		return url
	}
	return "http://localhost:8000"
}

func handleError(err error) {
	if err != nil {
		fmt.Fprintf(os.Stderr, "Error: %v\n", err)
		os.Exit(1)
	}
}

func createClient(apiURL string, cfg *auth.Config) *tomapi.Client {
	authProvider := auth.NewCLIAuthProvider(cfg)
	return tomapi.NewClient(apiURL, authProvider)
}
