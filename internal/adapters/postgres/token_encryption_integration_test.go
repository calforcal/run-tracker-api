package postgres

import (
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/base64"
	"os"
	"strings"
	"testing"
	"time"

	"run-tracker-api/internal/domain"
	"run-tracker-api/internal/tokencipher"

	"github.com/pressly/goose"
)

// TestTokenEncryptionAgainstPostgres runs the migrations, the legacy
// backfill, and the repository read/write paths against a real, disposable
// Postgres database. It is skipped unless TEST_DATABASE_URL is set; never
// point it at a database whose data you care about.
func TestTokenEncryptionAgainstPostgres(t *testing.T) {
	dsn := os.Getenv("TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("TEST_DATABASE_URL not set")
	}
	ctx := context.Background()

	db, err := sql.Open("postgres", dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()

	goose.SetDialect("postgres")
	if err := goose.Up(db, "migrations"); err != nil {
		t.Fatal(err)
	}

	key := make([]byte, tokencipher.KeySize)
	rand.Read(key)
	cipher, err := tokencipher.New(base64.StdEncoding.EncodeToString(key))
	if err != nil {
		t.Fatal(err)
	}

	// A row written before encryption existed.
	var uuid string
	if err := db.QueryRowContext(ctx, `
		INSERT INTO users (name, username, strava_id, strava_access_token, strava_refresh_token, strava_expires_at,
		                   spotify_id, spotify_access_token, spotify_refresh_token, spotify_expires_at)
		VALUES ('legacy', 'legacy', 1001, 'plain-strava-access', 'plain-strava-refresh', 0,
		        'sp1', 'plain-spotify-access', 'plain-spotify-refresh', 0)
		RETURNING uuid`).Scan(&uuid); err != nil {
		t.Fatal(err)
	}

	n, err := EncryptLegacyTokens(ctx, db, cipher)
	if err != nil || n != 1 {
		t.Fatalf("first backfill: n=%d err=%v", n, err)
	}
	if n, err = EncryptLegacyTokens(ctx, db, cipher); err != nil || n != 0 {
		t.Fatalf("second backfill should be a no-op: n=%d err=%v", n, err)
	}

	var stored string
	db.QueryRowContext(ctx, `SELECT strava_refresh_token || spotify_refresh_token FROM users WHERE uuid = $1`, uuid).Scan(&stored)
	if strings.Contains(stored, "plain") {
		t.Fatalf("plaintext still stored: %q", stored)
	}

	repo := NewUserRepository(db, cipher)
	u, err := repo.GetByUUID(ctx, uuid)
	if err != nil {
		t.Fatal(err)
	}
	if u.Strava.RefreshToken != "plain-strava-refresh" || u.Spotify.AccessToken != "plain-spotify-access" {
		t.Fatalf("decrypted values wrong: %+v %+v", u.Strava, u.Spotify)
	}

	// A Spotify-length access token must fit after encryption.
	long := strings.Repeat("x", 400)
	u, err = repo.UpdateSpotifyCredentials(ctx, "sp1", domain.SpotifyCredentials{
		AccessToken: long, RefreshToken: "new-refresh", ExpiresAt: time.Now().Add(time.Hour),
	})
	if err != nil {
		t.Fatal(err)
	}
	if u.Spotify.AccessToken != long || u.Spotify.RefreshToken != "new-refresh" {
		t.Fatal("round trip through UpdateSpotifyCredentials failed")
	}

	u, err = repo.UpsertFromStrava(ctx, domain.Athlete{Firstname: "a"}, domain.StravaCredentials{
		AthleteID: 1001, AccessToken: "sa2", RefreshToken: "sr2", ExpiresAt: time.Now(),
	})
	if err != nil || u.Strava.AccessToken != "sa2" || u.Strava.RefreshToken != "sr2" {
		t.Fatalf("UpsertFromStrava round trip: %+v %v", u.Strava, err)
	}
	db.QueryRowContext(ctx, `SELECT strava_access_token FROM users WHERE uuid = $1`, uuid).Scan(&stored)
	if !tokencipher.IsEncrypted(stored) {
		t.Fatalf("UpsertFromStrava stored plaintext: %q", stored)
	}
}
