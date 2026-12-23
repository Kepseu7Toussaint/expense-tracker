-- Этап 5. Пользователи, сессии и владелец траты.
CREATE TABLE users (
    id            INTEGER PRIMARY KEY AUTOINCREMENT,
    email         TEXT NOT NULL UNIQUE,
    password_hash TEXT NOT NULL
);

-- session_id — это HMAC от токена из cookie, а не сам токен.
-- expires_at — Unix-время в секундах.
CREATE TABLE sessions (
    session_id TEXT    PRIMARY KEY,
    user_id    INTEGER NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    expires_at INTEGER NOT NULL
);

-- SQLite не умеет добавить столбец NOT NULL с внешним ключом через ALTER TABLE,
-- поэтому таблица создаётся заново. Траты, записанные до появления
-- пользователей, никому не принадлежат и не переносятся.
DROP TABLE expenses;

CREATE TABLE expenses (
    id          INTEGER PRIMARY KEY AUTOINCREMENT,
    user_id     INTEGER NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    category_id INTEGER NOT NULL REFERENCES categories (id),
    amount      INTEGER NOT NULL CHECK (amount > 0),
    description TEXT    NOT NULL,
    date        TEXT    NOT NULL
);

CREATE INDEX idx_expenses_user_date ON expenses (user_id, date);
