package repository

import (
	"context"
	"database/sql"
	"fmt"

	"expense-tracker/internal/models"
)

// CategoryRepository работает с категориями.
type CategoryRepository struct{ db *sql.DB }

// NewCategoryRepository создаёт репозиторий категорий.
func NewCategoryRepository(db *sql.DB) *CategoryRepository { return &CategoryRepository{db: db} }

// GetAll возвращает все категории.
func (r *CategoryRepository) GetAll(ctx context.Context) ([]models.Category, error) {
	rows, err := r.db.QueryContext(ctx, `SELECT id, name FROM categories ORDER BY id`)
	if err != nil {
		return nil, fmt.Errorf("список категорий: %w", err)
	}
	defer rows.Close()

	var list []models.Category
	for rows.Next() {
		var c models.Category
		if err := rows.Scan(&c.ID, &c.Name); err != nil {
			return nil, fmt.Errorf("список категорий: %w", err)
		}
		list = append(list, c)
	}
	return list, rows.Err()
}
