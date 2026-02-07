CREATE TABLE IF NOT EXISTS sessions_v2 (
  id BIGSERIAL PRIMARY KEY,
  user_id BIGINT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
  token_hash TEXT NOT NULL UNIQUE,
  created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
  last_seen TIMESTAMPTZ NOT NULL DEFAULT NOW(),
  expires_at TIMESTAMPTZ NOT NULL,
  revoked_at TIMESTAMPTZ
);

CREATE INDEX IF NOT EXISTS sessions_v2_user_id_idx ON sessions_v2 (user_id);
CREATE INDEX IF NOT EXISTS sessions_v2_token_hash_idx ON sessions_v2 (token_hash);
CREATE INDEX IF NOT EXISTS sessions_v2_expires_at_idx ON sessions_v2 (expires_at);
