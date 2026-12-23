-- Этап 4. Категории и внешний ключ expenses.category_id.
CREATE TABLE categories (
    id   INTEGER PRIMARY KEY AUTOINCREMENT,
    name TEXT NOT NULL UNIQUE
);

INSERT INTO categories (name) VALUES
    ('Еда'),
    ('Транспорт'),
    ('Жильё'),
    ('Развлечения'),
    ('Здоровье'),
    ('Одежда'),
    ('Образование'),
    ('Другое');

ALTER TABLE expenses ADD COLUMN category_id INTEGER REFERENCES categories (id);
