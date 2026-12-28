package postgres

import (
	"context"
	"database/sql"
	"fmt"

	"run-tracker-api/internal/tokencipher"
)

// EncryptLegacyTokens encrypts any OAuth tokens still stored as plaintext
// from before token encryption was introduced. It is idempotent and safe to
// run on every startup: once all rows are encrypted it selects nothing.
//
// Rows are locked (FOR UPDATE) for the duration, so a concurrent token
// refresh can't be overwritten with a stale value, and two app instances
// starting at once can't both rewrite the same row.
func EncryptLegacyTokens(ctx context.Context, db *sql.DB, cipher *tokencipher.Cipher) (int, error) {
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return 0, err
	}
	defer tx.Rollback()

	rows, err := tx.QueryContext(ctx, `
		SELECT id, strava_access_token, strava_refresh_token, spotify_access_token, spotify_refresh_token
		FROM users
		WHERE (strava_access_token <> '' AND strava_access_token NOT LIKE 'enc:v1:%')
		   OR (strava_refresh_token <> '' AND strava_refresh_token NOT LIKE 'enc:v1:%')
		   OR (spotify_access_token <> '' AND spotify_access_token NOT LIKE 'enc:v1:%')
		   OR (spotify_refresh_token <> '' AND spotify_refresh_token NOT LIKE 'enc:v1:%')
		FOR UPDATE`)
	if err != nil {
		return 0, fmt.Errorf("selecting plaintext tokens: %w", err)
	}

	type legacyRow struct {
		id                            int
		stravaAccess, stravaRefresh   string
		spotifyAccess, spotifyRefresh sql.NullString
	}
	var pending []legacyRow
	for rows.Next() {
		var lr legacyRow
		if err := rows.Scan(&lr.id, &lr.stravaAccess, &lr.stravaRefresh, &lr.spotifyAccess, &lr.spotifyRefresh); err != nil {
			rows.Close()
			return 0, err
		}
		pending = append(pending, lr)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return 0, err
	}

	encrypt := func(col, v string) (string, error) {
		if v == "" || tokencipher.IsEncrypted(v) {
			return v, nil
		}
		return cipher.Encrypt(col, v)
	}
	encryptNull := func(col string, v sql.NullString) (sql.NullString, error) {
		if !v.Valid {
			return v, nil
		}
		s, err := encrypt(col, v.String)
		return sql.NullString{String: s, Valid: true}, err
	}

	for _, lr := range pending {
		sa, err := encrypt(colStravaAccess, lr.stravaAccess)
		if err != nil {
			return 0, err
		}
		sr, err := encrypt(colStravaRefresh, lr.stravaRefresh)
		if err != nil {
			return 0, err
		}
		pa, err := encryptNull(colSpotifyAccess, lr.spotifyAccess)
		if err != nil {
			return 0, err
		}
		pr, err := encryptNull(colSpotifyRefresh, lr.spotifyRefresh)
		if err != nil {
			return 0, err
		}

		if _, err := tx.ExecContext(ctx, `
			UPDATE users
			SET strava_access_token = $1, strava_refresh_token = $2,
			    spotify_access_token = $3, spotify_refresh_token = $4
			WHERE id = $5`, sa, sr, pa, pr, lr.id); err != nil {
			return 0, fmt.Errorf("encrypting tokens for user %d: %w", lr.id, err)
		}
	}

	if err := tx.Commit(); err != nil {
		return 0, err
	}
	return len(pending), nil
}
