-- +goose Up

-- The journal of a search: what each step found, read, kept or dropped, and what it cost. It is
-- the source of the live feed of the interface, which a reloaded page replays from any id.
CREATE TABLE search_events (
    id        bigserial PRIMARY KEY,
    search_id uuid NOT NULL REFERENCES searches (id) ON DELETE CASCADE,
    at        timestamptz NOT NULL DEFAULT now(),
    kind      text NOT NULL,
    data      jsonb NOT NULL
);

CREATE INDEX search_events_feed ON search_events (search_id, id);

-- What a search cost, by service, in US dollars; the model's cost is exact, the others are
-- estimated from the tariffs.
ALTER TABLE searches ADD COLUMN costs jsonb NOT NULL DEFAULT '{}';

-- +goose Down
ALTER TABLE searches DROP COLUMN costs;
DROP TABLE search_events;
