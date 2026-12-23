package repository

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"

	"expense-tracker/internal/models"
)

// ExpenseRepository работает с тратами. Каждый метод принимает userID или
// Expense.UserID, поэтому получить или изменить чужую трату нельзя.
type ExpenseRepository struct{ db *sql.DB }

// NewExpenseRepository создаёт репозиторий трат.
func NewExpenseRepository(db *sql.DB) *ExpenseRepository { return &ExpenseRepository{db: db} }

// Название категории приходит тем же запросом через JOIN, без N+1 запросов.
const selectExpense = `
	SELECT e.id, e.user_id, e.category_id, c.name, e.amount, e.description, e.date
	FROM expenses e
	JOIN categories c ON c.id = e.category_id`

// Create добавляет трату и записывает её новый ID в e.
func (r *ExpenseRepository) Create(ctx context.Context, e *models.Expense) error {
	res, err := r.db.ExecContext(ctx,
		`INSERT INTO expenses (user_id, category_id, amount, description, date) VALUES (?, ?, ?, ?, ?)`,
		e.UserID, e.CategoryID, int64(e.Amount), e.Description, e.Date.Format(models.DateLayout))
	if err != nil {
		return fmt.Errorf("создание траты: %w", err)
	}
	e.ID, err = res.LastInsertId()
	return err
}

// GetAll возвращает траты пользователя, подходящие под фильтр, новые сверху.
func (r *ExpenseRepository) GetAll(ctx context.Context, userID int64, f models.ExpenseFilter) ([]models.Expense, error) {
	where, args := buildWhere(userID, f)
	rows, err := r.db.QueryContext(ctx, selectExpense+where+` ORDER BY e.date DESC, e.id DESC`, args...)
	if err != nil {
		return nil, fmt.Errorf("список трат: %w", err)
	}
	defer rows.Close()

	var list []models.Expense
	for rows.Next() {
		e, err := scanExpense(rows)
		if err != nil {
			return nil, fmt.Errorf("список трат: %w", err)
		}
		list = append(list, e)
	}
	return list, rows.Err()
}

// GetByID возвращает одну трату пользователя или ErrNotFound.
func (r *ExpenseRepository) GetByID(ctx context.Context, userID, id int64) (models.Expense, error) {
	e, err := scanExpense(r.db.QueryRowContext(ctx, selectExpense+` WHERE e.id = ? AND e.user_id = ?`, id, userID))
	if errors.Is(err, sql.ErrNoRows) {
		return models.Expense{}, ErrNotFound
	}
	if err != nil {
		return models.Expense{}, fmt.Errorf("получение траты: %w", err)
	}
	return e, nil
}

// Update сохраняет изменения траты.
func (r *ExpenseRepository) Update(ctx context.Context, e models.Expense) error {
	res, err := r.db.ExecContext(ctx,
		`UPDATE expenses SET category_id = ?, amount = ?, description = ?, date = ? WHERE id = ? AND user_id = ?`,
		e.CategoryID, int64(e.Amount), e.Description, e.Date.Format(models.DateLayout), e.ID, e.UserID)
	if err != nil {
		return fmt.Errorf("изменение траты: %w", err)
	}
	return requireAffected(res)
}

// Delete удаляет трату.
func (r *ExpenseRepository) Delete(ctx context.Context, userID, id int64) error {
	res, err := r.db.ExecContext(ctx, `DELETE FROM expenses WHERE id = ? AND user_id = ?`, id, userID)
	if err != nil {
		return fmt.Errorf("удаление траты: %w", err)
	}
	return requireAffected(res)
}

// SumByCategory считает суммы по категориям; группирует и складывает сама база.
func (r *ExpenseRepository) SumByCategory(ctx context.Context, userID int64, from, to time.Time) ([]models.CategoryTotal, error) {
	where, args := buildWhere(userID, models.ExpenseFilter{From: from, To: to})
	rows, err := r.db.QueryContext(ctx, `
		SELECT c.id, c.name, SUM(e.amount) AS total, COUNT(*)
		FROM expenses e
		JOIN categories c ON c.id = e.category_id`+where+`
		GROUP BY c.id, c.name
		ORDER BY total DESC, c.id`, args...)
	if err != nil {
		return nil, fmt.Errorf("статистика по категориям: %w", err)
	}
	defer rows.Close()

	var list []models.CategoryTotal
	for rows.Next() {
		var t models.CategoryTotal
		if err := rows.Scan(&t.CategoryID, &t.Category, &t.Total, &t.Count); err != nil {
			return nil, fmt.Errorf("статистика по категориям: %w", err)
		}
		list = append(list, t)
	}
	return list, rows.Err()
}

// SumByMonth возвращает ровно 12 значений; месяцы без трат равны нулю.
func (r *ExpenseRepository) SumByMonth(ctx context.Context, userID int64, year int) ([]models.MonthTotal, error) {
	months := make([]models.MonthTotal, 12)
	for i := range months {
		months[i].Month = i + 1
	}

	rows, err := r.db.QueryContext(ctx, `
		SELECT CAST(strftime('%m', date) AS INTEGER) AS month, SUM(amount), COUNT(*)
		FROM expenses
		WHERE user_id = ? AND date >= ? AND date <= ?
		GROUP BY month
		ORDER BY month`,
		userID, fmt.Sprintf("%04d-01-01", year), fmt.Sprintf("%04d-12-31", year))
	if err != nil {
		return nil, fmt.Errorf("статистика по месяцам: %w", err)
	}
	defer rows.Close()

	for rows.Next() {
		var t models.MonthTotal
		if err := rows.Scan(&t.Month, &t.Total, &t.Count); err != nil {
			return nil, fmt.Errorf("статистика по месяцам: %w", err)
		}
		months[t.Month-1] = t
	}
	return months, rows.Err()
}

// Years возвращает годы, за которые у пользователя есть траты, новые сверху.
func (r *ExpenseRepository) Years(ctx context.Context, userID int64) ([]int, error) {
	rows, err := r.db.QueryContext(ctx, `
		SELECT DISTINCT CAST(strftime('%Y', date) AS INTEGER) AS year
		FROM expenses WHERE user_id = ? ORDER BY year DESC`, userID)
	if err != nil {
		return nil, fmt.Errorf("список годов: %w", err)
	}
	defer rows.Close()

	var years []int
	for rows.Next() {
		var y int
		if err := rows.Scan(&y); err != nil {
			return nil, fmt.Errorf("список годов: %w", err)
		}
		years = append(years, y)
	}
	return years, rows.Err()
}

// buildWhere собирает WHERE только из заданных условий. В текст запроса
// попадают лишь постоянные строки, а значения передаются отдельно через «?».
func buildWhere(userID int64, f models.ExpenseFilter) (string, []any) {
	conds := []string{"e.user_id = ?"}
	args := []any{userID}
	if f.CategoryID != 0 {
		conds = append(conds, "e.category_id = ?")
		args = append(args, f.CategoryID)
	}
	if !f.From.IsZero() {
		conds = append(conds, "e.date >= ?")
		args = append(args, f.From.Format(models.DateLayout))
	}
	if !f.To.IsZero() {
		conds = append(conds, "e.date <= ?")
		args = append(args, f.To.Format(models.DateLayout))
	}
	return " WHERE " + strings.Join(conds, " AND "), args
}

// scanner — общее у *sql.Row и *sql.Rows.
type scanner interface{ Scan(dest ...any) error }

func scanExpense(s scanner) (models.Expense, error) {
	var e models.Expense
	var date string
	if err := s.Scan(&e.ID, &e.UserID, &e.CategoryID, &e.CategoryName, &e.Amount, &e.Description, &date); err != nil {
		return e, err
	}
	var err error
	e.Date, err = time.Parse(models.DateLayout, date)
	return e, err
}

func requireAffected(res sql.Result) error {
	n, err := res.RowsAffected()
	if err != nil {
		return err
	}
	if n == 0 {
		return ErrNotFound
	}
	return nil
}
