-- +goose Up

-- A search for suppliers of a category in a region. Results are public data, so one search
-- serves every visitor who asks the same thing while it is fresh; query_key is the normalized
-- category and region.
CREATE TABLE searches (
    id          uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    query_key   text NOT NULL,
    category    text NOT NULL CHECK (length(category) BETWEEN 2 AND 100),
    region      text NOT NULL CHECK (length(region) BETWEEN 2 AND 80),
    status      text NOT NULL DEFAULT 'running' CHECK (status IN ('running', 'done', 'failed')),
    stage       text NOT NULL DEFAULT 'queued',
    -- found is how many candidates the sources returned; checked how many of them were read.
    found       int NOT NULL DEFAULT 0,
    checked     int NOT NULL DEFAULT 0,
    error_code  text,
    advice      jsonb,
    cost_usd    numeric(10, 6) NOT NULL DEFAULT 0,
    created_at  timestamptz NOT NULL DEFAULT now(),
    finished_at timestamptz
);

CREATE INDEX searches_fresh ON searches (query_key, created_at DESC) WHERE status <> 'failed';

-- The searches a visitor made. A visitor is the SHA-256 of the random value of its cookie.
CREATE TABLE visitor_searches (
    visitor    bytea NOT NULL CHECK (length(visitor) = 32),
    search_id  uuid NOT NULL REFERENCES searches (id) ON DELETE CASCADE,
    created_at timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (visitor, search_id)
);

CREATE INDEX visitor_searches_recent ON visitor_searches (visitor, created_at DESC);

CREATE TABLE suppliers (
    id         uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    search_id  uuid NOT NULL REFERENCES searches (id) ON DELETE CASCADE,
    position   int NOT NULL,
    score      int NOT NULL CHECK (score BETWEEN 0 AND 100),
    card       jsonb NOT NULL,
    UNIQUE (search_id, position)
);

-- The suppliers a visitor saved, with where the conversation with each stands and a note.
CREATE TABLE shortlist (
    visitor     bytea NOT NULL CHECK (length(visitor) = 32),
    supplier_id uuid NOT NULL REFERENCES suppliers (id) ON DELETE CASCADE,
    status      text NOT NULL DEFAULT 'new' CHECK (status IN ('new', 'contacted', 'negotiating', 'rejected')),
    note        text NOT NULL DEFAULT '' CHECK (length(note) <= 2000),
    created_at  timestamptz NOT NULL DEFAULT now(),
    updated_at  timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (visitor, supplier_id)
);

CREATE INDEX shortlist_recent ON shortlist (visitor, updated_at DESC);

-- Fixed-window counters of the rate limits, shared by restarts.
CREATE TABLE rate_limits (
    key       bytea PRIMARY KEY,
    hits      int NOT NULL,
    resets_at timestamptz NOT NULL
);

-- +goose Down
DROP TABLE rate_limits;
DROP TABLE shortlist;
DROP TABLE suppliers;
DROP TABLE visitor_searches;
DROP TABLE searches;
