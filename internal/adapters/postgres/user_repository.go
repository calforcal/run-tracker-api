package postgres

import (
	"context"
	"database/sql"
	"fmt"
	"time"

	"run-tracker-api/internal/domain"
	"run-tracker-api/internal/ports"
	"run-tracker-api/internal/tokencipher"
)

// Column names double as the AEAD associated data for each token, so an
// encrypted value only decrypts in the column it was written to.
const (
	colStravaAccess   = "strava_access_token"
	colStravaRefresh  = "strava_refresh_token"
	colSpotifyAccess  = "spotify_access_token"
	colSpotifyRefresh = "spotify_refresh_token"
)

type userRepository struct {
	db     *sql.DB
	cipher *tokencipher.Cipher
}

// NewUserRepository builds a ports.UserRepository backed by Postgres. OAuth
// tokens are encrypted with cipher before being written and decrypted on
// read; nothing outside this file ever sees the stored form.
func NewUserRepository(db *sql.DB, cipher *tokencipher.Cipher) ports.UserRepository {
	return &userRepository{db: db, cipher: cipher}
}

var _ ports.UserRepository = (*userRepository)(nil)

// returningColumns is the column list/order used consistently by every
// query in this file, paired with scanUser, so no query can silently drift
// out of sync with its Scan() call.
const returningColumns = `
	id, uuid, name, username, strava_id, strava_access_token, strava_refresh_token, strava_expires_at,
	spotify_id, spotify_access_token, spotify_refresh_token, spotify_expires_at, created_at, updated_at
`

// scanner is satisfied by both *sql.Row and *sql.Rows.
type scanner interface {
	Scan(dest ...interface{}) error
}

func (r *userRepository) scanUser(s scanner) (domain.User, error) {
	var (
		u                                                  domain.User
		spotifyID, spotifyAccessToken, spotifyRefreshToken sql.NullString
		spotifyExpiresAt                                   sql.NullInt64
		stravaExpiresAt                                    int64
	)

	if err := s.Scan(
		&u.ID, &u.UUID, &u.Name, &u.Username,
		&u.Strava.AthleteID, &u.Strava.AccessToken, &u.Strava.RefreshToken, &stravaExpiresAt,
		&spotifyID, &spotifyAccessToken, &spotifyRefreshToken, &spotifyExpiresAt,
		&u.CreatedAt, &u.UpdatedAt,
	); err != nil {
		return domain.User{}, err
	}

	u.Strava.ExpiresAt = time.Unix(stravaExpiresAt, 0)

	var err error
	if u.Strava.AccessToken, err = r.cipher.Decrypt(colStravaAccess, u.Strava.AccessToken); err != nil {
		return domain.User{}, err
	}
	if u.Strava.RefreshToken, err = r.cipher.Decrypt(colStravaRefresh, u.Strava.RefreshToken); err != nil {
		return domain.User{}, err
	}

	if spotifyID.Valid && spotifyID.String != "" {
		access, err := r.cipher.Decrypt(colSpotifyAccess, spotifyAccessToken.String)
		if err != nil {
			return domain.User{}, err
		}
		refresh, err := r.cipher.Decrypt(colSpotifyRefresh, spotifyRefreshToken.String)
		if err != nil {
			return domain.User{}, err
		}
		u.Spotify = &domain.SpotifyCredentials{
			SpotifyID:    spotifyID.String,
			AccessToken:  access,
			RefreshToken: refresh,
		}
		if spotifyExpiresAt.Valid {
			u.Spotify.ExpiresAt = time.Unix(spotifyExpiresAt.Int64, 0)
		}
	}

	return u, nil
}

func (r *userRepository) UpsertFromStrava(ctx context.Context, athlete domain.Athlete, creds domain.StravaCredentials) (domain.User, error) {
	query := fmt.Sprintf(`
		INSERT INTO users (name, username, strava_id, strava_access_token, strava_refresh_token, strava_expires_at)
		VALUES ($1, $2, $3, $4, $5, $6)
		ON CONFLICT (strava_id) DO UPDATE SET
			name = EXCLUDED.name,
			username = EXCLUDED.username,
			strava_access_token = EXCLUDED.strava_access_token,
			strava_refresh_token = EXCLUDED.strava_refresh_token,
			strava_expires_at = EXCLUDED.strava_expires_at,
			updated_at = NOW()
		RETURNING %s`, returningColumns)

	access, refresh, err := r.encryptStrava(creds)
	if err != nil {
		return domain.User{}, fmt.Errorf("error encrypting strava tokens: %w", err)
	}

	row := r.db.QueryRowContext(ctx, query,
		athlete.Firstname+athlete.Lastname,
		athlete.Username,
		creds.AthleteID,
		access,
		refresh,
		creds.ExpiresAt.Unix(),
	)

	user, err := r.scanUser(row)
	if err != nil {
		return domain.User{}, fmt.Errorf("error upserting user from strava: %w", err)
	}
	return user, nil
}

func (r *userRepository) GetByStravaID(ctx context.Context, stravaID int64) (domain.User, error) {
	query := fmt.Sprintf(`SELECT %s FROM users WHERE strava_id = $1`, returningColumns)
	user, err := r.scanUser(r.db.QueryRowContext(ctx, query, stravaID))
	if err != nil {
		return domain.User{}, err
	}
	return user, nil
}

func (r *userRepository) GetByUUID(ctx context.Context, uuid string) (domain.User, error) {
	query := fmt.Sprintf(`SELECT %s FROM users WHERE uuid = $1`, returningColumns)
	user, err := r.scanUser(r.db.QueryRowContext(ctx, query, uuid))
	if err != nil {
		return domain.User{}, err
	}
	return user, nil
}

func (r *userRepository) GetBySpotifyID(ctx context.Context, spotifyID string) (domain.User, error) {
	query := fmt.Sprintf(`SELECT %s FROM users WHERE spotify_id = $1`, returningColumns)
	user, err := r.scanUser(r.db.QueryRowContext(ctx, query, spotifyID))
	if err != nil {
		return domain.User{}, err
	}
	return user, nil
}

func (r *userRepository) CreateSpotifyUser(ctx context.Context, spotifyID string, creds domain.SpotifyCredentials) (domain.User, error) {
	query := fmt.Sprintf(`
		INSERT INTO users (spotify_id, spotify_access_token, spotify_refresh_token, spotify_expires_at)
		VALUES ($1, $2, $3, $4)
		RETURNING %s`, returningColumns)

	access, refresh, err := r.encryptSpotify(creds)
	if err != nil {
		return domain.User{}, fmt.Errorf("error encrypting spotify tokens: %w", err)
	}

	row := r.db.QueryRowContext(ctx, query, spotifyID, access, refresh, creds.ExpiresAt.Unix())

	user, err := r.scanUser(row)
	if err != nil {
		return domain.User{}, fmt.Errorf("error saving spotify user: %w", err)
	}
	return user, nil
}

func (r *userRepository) UpdateSpotifyCredentials(ctx context.Context, spotifyID string, creds domain.SpotifyCredentials) (domain.User, error) {
	query := fmt.Sprintf(`
		UPDATE users
		SET spotify_access_token = $1, spotify_refresh_token = $2, spotify_expires_at = $3, updated_at = NOW()
		WHERE spotify_id = $4
		RETURNING %s`, returningColumns)

	access, refresh, err := r.encryptSpotify(creds)
	if err != nil {
		return domain.User{}, fmt.Errorf("error encrypting spotify tokens: %w", err)
	}

	row := r.db.QueryRowContext(ctx, query, access, refresh, creds.ExpiresAt.Unix(), spotifyID)

	user, err := r.scanUser(row)
	if err != nil {
		return domain.User{}, fmt.Errorf("error updating spotify credentials: %w", err)
	}
	return user, nil
}

func (r *userRepository) LinkSpotifyAccount(ctx context.Context, uuid string, spotifyID string, creds domain.SpotifyCredentials) (domain.User, error) {
	query := fmt.Sprintf(`
		UPDATE users
		SET spotify_id = $1, spotify_access_token = $2, spotify_refresh_token = $3, spotify_expires_at = $4, updated_at = NOW()
		WHERE uuid = $5
		RETURNING %s`, returningColumns)

	access, refresh, err := r.encryptSpotify(creds)
	if err != nil {
		return domain.User{}, fmt.Errorf("error encrypting spotify tokens: %w", err)
	}

	row := r.db.QueryRowContext(ctx, query, spotifyID, access, refresh, creds.ExpiresAt.Unix(), uuid)

	user, err := r.scanUser(row)
	if err != nil {
		return domain.User{}, fmt.Errorf("error linking spotify account: %w", err)
	}
	return user, nil
}

func (r *userRepository) UpdateStravaCredentials(ctx context.Context, stravaID int64, creds domain.StravaCredentials) (domain.User, error) {
	query := fmt.Sprintf(`
		UPDATE users
		SET strava_access_token = $1, strava_refresh_token = $2, strava_expires_at = $3, updated_at = NOW()
		WHERE strava_id = $4
		RETURNING %s`, returningColumns)

	access, refresh, err := r.encryptStrava(creds)
	if err != nil {
		return domain.User{}, fmt.Errorf("error encrypting strava tokens: %w", err)
	}

	row := r.db.QueryRowContext(ctx, query, access, refresh, creds.ExpiresAt.Unix(), stravaID)

	user, err := r.scanUser(row)
	if err != nil {
		return domain.User{}, fmt.Errorf("error updating strava credentials: %w", err)
	}
	return user, nil
}

func (r *userRepository) encryptStrava(creds domain.StravaCredentials) (access, refresh string, err error) {
	if access, err = r.cipher.Encrypt(colStravaAccess, creds.AccessToken); err != nil {
		return "", "", err
	}
	if refresh, err = r.cipher.Encrypt(colStravaRefresh, creds.RefreshToken); err != nil {
		return "", "", err
	}
	return access, refresh, nil
}

func (r *userRepository) encryptSpotify(creds domain.SpotifyCredentials) (access, refresh string, err error) {
	if access, err = r.cipher.Encrypt(colSpotifyAccess, creds.AccessToken); err != nil {
		return "", "", err
	}
	if refresh, err = r.cipher.Encrypt(colSpotifyRefresh, creds.RefreshToken); err != nil {
		return "", "", err
	}
	return access, refresh, nil
}
