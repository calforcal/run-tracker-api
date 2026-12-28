-- +goose Up
-- +goose StatementBegin
-- Encrypted tokens ("enc:v1:" + base64(nonce || ciphertext || tag)) are
-- roughly 4/3 the plaintext length plus ~45 bytes, which can overflow the
-- original VARCHAR limits for Spotify access tokens.
ALTER TABLE users
  ALTER COLUMN strava_access_token TYPE TEXT,
  ALTER COLUMN strava_refresh_token TYPE TEXT,
  ALTER COLUMN spotify_access_token TYPE TEXT,
  ALTER COLUMN spotify_refresh_token TYPE TEXT;
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
-- Encrypted values may not fit the old limits; only roll back after
-- decrypting, or this will fail.
ALTER TABLE users
  ALTER COLUMN strava_access_token TYPE VARCHAR(255),
  ALTER COLUMN strava_refresh_token TYPE VARCHAR(255),
  ALTER COLUMN spotify_access_token TYPE VARCHAR(500),
  ALTER COLUMN spotify_refresh_token TYPE VARCHAR(500);
-- +goose StatementEnd
