-- +goose Up
CREATE TABLE categories (
    id UUID PRIMARY KEY,
    name TEXT NOT NULL CHECK (char_length(name) BETWEEN 1 AND 80),
    created_at TIMESTAMPTZ NOT NULL,
    updated_at TIMESTAMPTZ NOT NULL
);

CREATE UNIQUE INDEX categories_name_unique ON categories (lower(name));

CREATE TABLE expenses (
    id UUID PRIMARY KEY,
    amount_minor BIGINT NOT NULL CHECK (amount_minor > 0),
    currency TEXT NOT NULL CHECK (currency ~ '^[A-Z]{3}$'),
    category_id UUID NOT NULL REFERENCES categories (id) ON DELETE RESTRICT,
    spent_on DATE NOT NULL,
    description TEXT,
    created_at TIMESTAMPTZ NOT NULL,
    updated_at TIMESTAMPTZ NOT NULL
);

CREATE INDEX expenses_spent_on_idx ON expenses (spent_on);
CREATE INDEX expenses_category_id_idx ON expenses (category_id);

-- +goose Down
DROP TABLE expenses;
DROP TABLE categories;
