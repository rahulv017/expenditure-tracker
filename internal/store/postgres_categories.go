package store

import (
	"context"
	"time"

	"github.com/google/uuid"
)

type postgresRowScanner interface {
	Scan(dest ...any) error
}

func scanPostgresCategory(scanner postgresRowScanner) (Category, error) {
	var category Category
	var id string
	var createdAt, updatedAt time.Time
	if err := scanner.Scan(&id, &category.Name, &createdAt, &updatedAt); err != nil {
		return Category{}, err
	}
	parsedID, err := uuid.Parse(id)
	if err != nil {
		return Category{}, err
	}
	category.ID = parsedID
	category.CreatedAt = createdAt.UTC()
	category.UpdatedAt = updatedAt.UTC()
	return category, nil
}

func (s *PostgresStore) CreateCategory(ctx context.Context, category Category) (Category, error) {
	_, err := s.db.ExecContext(ctx,
		`INSERT INTO categories (id, name, created_at, updated_at) VALUES ($1::uuid, $2, $3, $4)`,
		category.ID.String(), category.Name, category.CreatedAt.UTC(), category.UpdatedAt.UTC(),
	)
	if err != nil {
		return Category{}, mapPostgresError(err)
	}
	return category, nil
}

func (s *PostgresStore) GetCategory(ctx context.Context, id uuid.UUID) (Category, error) {
	category, err := scanPostgresCategory(s.db.QueryRowContext(ctx,
		`SELECT id::text, name, created_at, updated_at FROM categories WHERE id = $1::uuid`,
		id.String(),
	))
	if err != nil {
		return Category{}, mapPostgresError(err)
	}
	return category, nil
}

func (s *PostgresStore) ListCategories(ctx context.Context, limit, offset int) ([]Category, int64, error) {
	var total int64
	if err := s.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM categories`).Scan(&total); err != nil {
		return nil, 0, mapPostgresError(err)
	}
	rows, err := s.db.QueryContext(ctx,
		`SELECT id::text, name, created_at, updated_at FROM categories
		 ORDER BY name COLLATE "C" ASC, id ASC LIMIT $1 OFFSET $2`,
		limit, offset,
	)
	if err != nil {
		return nil, 0, mapPostgresError(err)
	}
	defer rows.Close()

	categories := make([]Category, 0)
	for rows.Next() {
		category, err := scanPostgresCategory(rows)
		if err != nil {
			return nil, 0, mapPostgresError(err)
		}
		categories = append(categories, category)
	}
	if err := rows.Err(); err != nil {
		return nil, 0, mapPostgresError(err)
	}
	return categories, total, nil
}

func (s *PostgresStore) UpdateCategory(ctx context.Context, category Category) (Category, error) {
	result, err := s.db.ExecContext(ctx,
		`UPDATE categories SET name = $1, updated_at = $2 WHERE id = $3::uuid`,
		category.Name, category.UpdatedAt.UTC(), category.ID.String(),
	)
	if err != nil {
		return Category{}, mapPostgresError(err)
	}
	affected, err := result.RowsAffected()
	if err != nil {
		return Category{}, err
	}
	if affected == 0 {
		return Category{}, ErrNotFound
	}
	return s.GetCategory(ctx, category.ID)
}

func (s *PostgresStore) DeleteCategory(ctx context.Context, id uuid.UUID) error {
	result, err := s.db.ExecContext(ctx,
		`DELETE FROM categories WHERE id = $1::uuid`, id.String(),
	)
	if err != nil {
		return mapPostgresError(err)
	}
	affected, err := result.RowsAffected()
	if err != nil {
		return err
	}
	if affected == 0 {
		return ErrNotFound
	}
	return nil
}
