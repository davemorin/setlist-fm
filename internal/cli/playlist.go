package cli

import (
	"context"
	"fmt"
	"net/url"
	"strings"
	"time"

	"github.com/davemorin/setlist-fm/internal/config"
	"github.com/davemorin/setlist-fm/internal/spotify"
	"github.com/spf13/cobra"
)

type playlistSong struct {
	Name      string `json:"name"`
	Artist    string `json:"artist"`
	SearchURI string `json:"spotify_search_uri,omitempty"`
}

func newPlaylistCmd(flags *rootFlags) *cobra.Command {
	var last int
	var outputFmt string
	var spotifyCreate bool
	var spotifyPublic bool
	var spotifyDesc string

	cmd := &cobra.Command{
		Use:   "playlist <artist>",
		Short: "Export songs from recent setlists as CSV, M3U, or Spotify search URIs",
		Long: `Generates a playlist from the artist's most recent full setlist, or merged
from the last N setlists. Output formats: table (default), csv, m3u,
or spotify-search.

With --spotify, creates a real playlist on your Spotify account named after
the venue. Connect first with: auth set-spotify --client-id <id>`,
		Example: `  setlist-fm-pp-cli playlist "Ella Langley"
  setlist-fm-pp-cli playlist "Ella Langley" --spotify
  setlist-fm-pp-cli playlist "Ella Langley" --spotify --spotify-public
  setlist-fm-pp-cli playlist "Radiohead" --last 5 --output spotify-search
  setlist-fm-pp-cli playlist "Radiohead" --output m3u`,
		Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			if dryRunOK(flags) {
				return nil
			}
			db, err := openStoreOrFail(cmd)
			if err != nil {
				return err
			}
			defer db.Close()

			mbid, name, err := resolveArtistFromStore(db, args[0])
			if err != nil {
				return err
			}

			setlists, err := db.GetSetlistsByArtistLimit(mbid, last)
			if err != nil {
				return err
			}
			if len(setlists) == 0 {
				return fmt.Errorf("no setlists found for %s", name)
			}

			// For --spotify, find the most recent show with a real setlist (>1 song)
			// so we skip partially-logged entries.
			var showSetlist = setlists[0]
			if spotifyCreate {
				found := false
				for _, sl := range setlists {
					if sl.SongCount > 1 {
						showSetlist = sl
						found = true
						break
					}
				}
				if !found {
					showSetlist = setlists[0]
				}
			}

			// Collect unique songs maintaining order
			seen := map[string]bool{}
			var songs []playlistSong

			// For --spotify mode, only use the single target setlist
			targetSetlists := setlists
			if spotifyCreate {
				targetSetlists = targetSetlists[:0]
				targetSetlists = append(targetSetlists, showSetlist)
			}

			for _, sl := range targetSetlists {
				items, err := db.GetSetlistSongs(sl.ID)
				if err != nil {
					continue
				}
				for _, song := range items {
					if song.Name == "" {
						continue
					}
					key := strings.ToLower(song.Name)
					if seen[key] {
						continue
					}
					seen[key] = true

					searchQuery := url.QueryEscape(fmt.Sprintf("%s %s", song.Name, name))
					songs = append(songs, playlistSong{
						Name:      song.Name,
						Artist:    name,
						SearchURI: fmt.Sprintf("https://open.spotify.com/search/%s", searchQuery),
					})
				}
			}

			if len(songs) == 0 {
				return fmt.Errorf("no songs found in setlists for %s", name)
			}

			// --- Spotify playlist creation ---
			if spotifyCreate {
				return createSpotifyPlaylist(cmd, flags, name, showSetlist.VenueName, showSetlist.CityName, showSetlist.EventDate, spotifyPublic, spotifyDesc, songs)
			}

			// --- Standard output modes ---
			if flags.asJSON {
				return outputJSON(cmd, map[string]any{
					"artist":   name,
					"based_on": len(targetSetlists),
					"songs":    songs,
				}, flags)
			}

			switch outputFmt {
			case "csv":
				fmt.Fprintln(cmd.OutOrStdout(), "song,artist,spotify_search")
				for _, s := range songs {
					songEsc := strings.ReplaceAll(s.Name, ",", " ")
					fmt.Fprintf(cmd.OutOrStdout(), "%s,%s,%s\n", songEsc, s.Artist, s.SearchURI)
				}
			case "m3u":
				fmt.Fprintln(cmd.OutOrStdout(), "#EXTM3U")
				for _, s := range songs {
					fmt.Fprintf(cmd.OutOrStdout(), "#EXTINF:-1,%s - %s\n", s.Artist, s.Name)
					fmt.Fprintln(cmd.OutOrStdout(), s.SearchURI)
				}
			case "spotify-search":
				for _, s := range songs {
					fmt.Fprintln(cmd.OutOrStdout(), s.SearchURI)
				}
			default:
				fmt.Fprintf(cmd.OutOrStdout(), "Playlist from %s (last %d setlists, %d songs):\n\n", name, len(targetSetlists), len(songs))
				headers := []string{"#", "SONG", "SPOTIFY SEARCH"}
				var rows [][]string
				for i, s := range songs {
					rows = append(rows, []string{
						fmt.Sprintf("%d", i+1),
						s.Name,
						s.SearchURI,
					})
				}
				return flags.printTable(cmd, headers, rows)
			}
			return nil
		},
	}

	cmd.Flags().IntVar(&last, "last", 1, "Number of recent setlists to merge")
	cmd.Flags().StringVar(&outputFmt, "output", "table", "Output format: table, csv, m3u, spotify-search")
	cmd.Flags().BoolVar(&spotifyCreate, "spotify", false, "Create a real Spotify playlist from the last full show")
	cmd.Flags().BoolVar(&spotifyPublic, "spotify-public", false, "Make the Spotify playlist public (default: private)")
	cmd.Flags().StringVar(&spotifyDesc, "spotify-description", "", "Custom playlist description")
	return cmd
}

func createSpotifyPlaylist(cmd *cobra.Command, flags *rootFlags, artistName, venueName, cityName, eventDate string, public bool, customDesc string, songs []playlistSong) error {
	cfg, err := config.Load(flags.configPath)
	if err != nil {
		return configErr(err)
	}

	if cfg.SpotifyAccessToken == "" {
		return fmt.Errorf("Spotify not connected. Run:\n  setlist-fm-pp-cli auth set-spotify --client-id <your-client-id>\n\nGet a Client ID at https://developer.spotify.com/dashboard")
	}

	// Refresh token if expired
	accessToken := cfg.SpotifyAccessToken
	if cfg.SpotifyTokenExpiry.Before(time.Now()) && cfg.SpotifyRefreshToken != "" {
		fmt.Fprintln(cmd.ErrOrStderr(), "Refreshing Spotify token...")
		tokens, err := spotify.RefreshAccessToken(cfg.SpotifyClientID, cfg.SpotifyRefreshToken)
		if err != nil {
			return fmt.Errorf("token refresh failed (re-run auth set-spotify): %w", err)
		}
		accessToken = tokens.AccessToken
		if saveErr := cfg.SaveSpotifyTokens(tokens.ClientID, tokens.AccessToken, tokens.RefreshToken, tokens.Expiry); saveErr != nil {
			fmt.Fprintf(cmd.ErrOrStderr(), "warning: could not save refreshed tokens: %v\n", saveErr)
		}
	}

	client := spotify.NewClient(accessToken)
	ctx := context.Background()

	// Get user ID
	userID, err := client.GetCurrentUserID(ctx)
	if err != nil {
		return fmt.Errorf("getting Spotify user: %w", err)
	}

	// Build playlist name: "Artist — Venue, City — MM/DD/YYYY"
	displayDate := eventDate
	if t := parseSetlistDate(eventDate); !t.IsZero() {
		displayDate = t.Format("01/02/2006")
	}
	playlistName := fmt.Sprintf("%s — %s, %s — %s", artistName, venueName, cityName, displayDate)

	description := customDesc
	if description == "" {
		description = fmt.Sprintf("Setlist from %s at %s, %s on %s. Generated by setlist-fm-pp-cli.", artistName, venueName, cityName, displayDate)
	}

	fmt.Fprintf(cmd.ErrOrStderr(), "Creating playlist: %s\n", playlistName)
	fmt.Fprintf(cmd.ErrOrStderr(), "Searching for %d tracks on Spotify...\n\n", len(songs))

	// Search for each track
	var trackURIs []string
	var matched []string
	var missed []string

	for _, song := range songs {
		// Use the original artist for covers if available, otherwise the performer
		searchArtist := song.Artist
		track, err := client.SearchTrack(ctx, song.Name, searchArtist)
		if err != nil {
			fmt.Fprintf(cmd.ErrOrStderr(), "  ✗ %s — search error: %v\n", song.Name, err)
			missed = append(missed, song.Name)
			continue
		}
		if track == nil {
			fmt.Fprintf(cmd.ErrOrStderr(), "  ✗ %s — not found on Spotify\n", song.Name)
			missed = append(missed, song.Name)
			continue
		}
		fmt.Fprintf(cmd.ErrOrStderr(), "  ✓ %s → %s\n", song.Name, track.Name)
		trackURIs = append(trackURIs, track.URI)
		matched = append(matched, song.Name)
	}

	if len(trackURIs) == 0 {
		return fmt.Errorf("no tracks found on Spotify")
	}

	// Create the playlist
	fmt.Fprintf(cmd.ErrOrStderr(), "\nCreating playlist with %d/%d tracks...\n", len(trackURIs), len(songs))

	playlist, err := client.CreatePlaylist(ctx, userID, playlistName, description, public)
	if err != nil {
		return fmt.Errorf("creating playlist: %w", err)
	}

	// Add tracks
	if err := client.AddTracks(ctx, playlist.ID, trackURIs); err != nil {
		return fmt.Errorf("adding tracks: %w", err)
	}

	// Output
	result := map[string]any{
		"playlist_name": playlistName,
		"playlist_url":  playlist.ExternalURL,
		"playlist_id":   playlist.ID,
		"tracks_found":  len(matched),
		"tracks_missed": len(missed),
		"total_songs":   len(songs),
		"venue":         venueName,
		"city":          cityName,
		"date":          eventDate,
	}
	if len(missed) > 0 {
		result["missed_songs"] = missed
	}

	if flags.asJSON {
		return outputJSON(cmd, result, flags)
	}

	fmt.Fprintf(cmd.OutOrStdout(), "\n✓ Playlist created: %s\n", playlistName)
	fmt.Fprintf(cmd.OutOrStdout(), "  %s\n", playlist.ExternalURL)
	fmt.Fprintf(cmd.OutOrStdout(), "  %d/%d tracks added\n", len(matched), len(songs))
	if len(missed) > 0 {
		fmt.Fprintf(cmd.OutOrStdout(), "\n  Not found on Spotify:\n")
		for _, m := range missed {
			fmt.Fprintf(cmd.OutOrStdout(), "    • %s\n", m)
		}
	}
	return nil
}
