-- +goose Up

-- Working companies of the region with the activity codes of the product that no source offered as a supplier, best revenue first.
ALTER TABLE searches ADD COLUMN registry jsonb NOT NULL DEFAULT '[]';

-- +goose Down
ALTER TABLE searches DROP COLUMN registry;
