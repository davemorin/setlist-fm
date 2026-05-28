package cli

import (
	"context"
	"fmt"
	"time"

	"github.com/davemorin/setlist-fm/internal/config"
	"github.com/davemorin/setlist-fm/internal/spotify"
	"github.com/spf13/cobra"
)

func newAuthSetSpotifyCmd(flags *rootFlags) *cobra.Command {
	var clientID string

	cmd := &cobra.Command{
		Use:   "set-spotify",
		Short: "Connect your Spotify account for playlist creation",
		Long: `Connects your Spotify account using OAuth PKCE (no client secret needed).

1. Create an app at https://developer.spotify.com/dashboard
2. Add a redirect URI (any http://localhost URL works — the CLI picks a free port)
3. Copy your Client ID and run this command`,
		Example: "  setlist-fm-pp-cli auth set-spotify --client-id YOUR_CLIENT_ID",
		RunE: func(cmd *cobra.Command, args []string) error {
			if clientID == "" {
				return fmt.Errorf("--client-id is required\n\nCreate a Spotify app at https://developer.spotify.com/dashboard and copy the Client ID")
			}

			cfg, err := config.Load(flags.configPath)
			if err != nil {
				return configErr(err)
			}

			ctx := context.Background()
			tokens, err := spotify.AuthorizePKCE(ctx, clientID)
			if err != nil {
				return fmt.Errorf("spotify authorization failed: %w", err)
			}

			if err := cfg.SaveSpotifyTokens(tokens.ClientID, tokens.AccessToken, tokens.RefreshToken, tokens.Expiry); err != nil {
				return configErr(fmt.Errorf("saving spotify tokens: %w", err))
			}

			// Verify by fetching user ID
			client := spotify.NewClient(tokens.AccessToken)
			userID, err := client.GetCurrentUserID(ctx)
			if err != nil {
				fmt.Fprintf(cmd.OutOrStdout(), "Spotify tokens saved but could not verify user: %v\n", err)
				return nil
			}

			if flags.asJSON {
				return printJSONFiltered(cmd.OutOrStdout(), map[string]any{
					"connected":    true,
					"spotify_user": userID,
					"config_path":  cfg.Path,
				}, flags)
			}

			fmt.Fprintf(cmd.OutOrStdout(), "✓ Connected to Spotify as %s\n", userID)
			fmt.Fprintf(cmd.OutOrStdout(), "  Tokens saved to %s\n", cfg.Path)
			fmt.Fprintf(cmd.OutOrStdout(), "\nYou can now use: setlist-fm-pp-cli playlist <artist> --spotify\n")
			return nil
		},
	}

	cmd.Flags().StringVar(&clientID, "client-id", "", "Spotify app Client ID")
	return cmd
}

func newAuthSpotifyStatusCmd(flags *rootFlags) *cobra.Command {
	return &cobra.Command{
		Use:   "spotify-status",
		Short: "Show Spotify connection status",
		RunE: func(cmd *cobra.Command, args []string) error {
			cfg, err := config.Load(flags.configPath)
			if err != nil {
				return configErr(err)
			}

			connected := cfg.SpotifyAccessToken != ""
			expired := connected && cfg.SpotifyTokenExpiry.Before(time.Now())

			if flags.asJSON {
				return printJSONFiltered(cmd.OutOrStdout(), map[string]any{
					"connected": connected,
					"expired":   expired,
					"client_id": cfg.SpotifyClientID,
				}, flags)
			}

			if !connected {
				fmt.Fprintln(cmd.OutOrStdout(), "Spotify: not connected")
				fmt.Fprintln(cmd.OutOrStdout(), "  Run: setlist-fm-pp-cli auth set-spotify --client-id <id>")
				return nil
			}

			if expired {
				fmt.Fprintln(cmd.OutOrStdout(), "Spotify: connected (token expired — will auto-refresh)")
			} else {
				fmt.Fprintln(cmd.OutOrStdout(), "Spotify: connected")
			}
			if len(cfg.SpotifyClientID) > 12 {
				fmt.Fprintf(cmd.OutOrStdout(), "  Client ID: %s...%s\n", cfg.SpotifyClientID[:8], cfg.SpotifyClientID[len(cfg.SpotifyClientID)-4:])
			}
			return nil
		},
	}
}
