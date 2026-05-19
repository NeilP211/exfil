CREATE TABLE IF NOT EXISTS item_catalog (
    item_type SMALLINT PRIMARY KEY,
    name      TEXT NOT NULL
);

INSERT INTO item_catalog (item_type, name) VALUES
    (1, 'ammo'), (2, 'medkit'), (3, 'valuable')
ON CONFLICT (item_type) DO NOTHING;

CREATE TABLE IF NOT EXISTS player_stash (
    id          BIGSERIAL PRIMARY KEY,
    player_id   TEXT NOT NULL,
    item_type   SMALLINT NOT NULL REFERENCES item_catalog(item_type),
    acquired_at TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX IF NOT EXISTS idx_player_stash_player ON player_stash(player_id);

CREATE TABLE IF NOT EXISTS match_history (
    id         BIGSERIAL PRIMARY KEY,
    started_at TIMESTAMPTZ NOT NULL,
    ended_at   TIMESTAMPTZ NOT NULL
);

CREATE TABLE IF NOT EXISTS match_result (
    id              BIGSERIAL PRIMARY KEY,
    match_id        BIGINT NOT NULL REFERENCES match_history(id),
    player_id       TEXT NOT NULL,
    outcome         TEXT NOT NULL,
    items_extracted INT NOT NULL DEFAULT 0
);
