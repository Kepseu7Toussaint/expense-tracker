-- Этап 3. Таблица трат. amount хранится в копейках, date — в виде ГГГГ-ММ-ДД.
CREATE TABLE expenses (
    id          INTEGER PRIMARY KEY AUTOINCREMENT,
    amount      INTEGER NOT NULL CHECK (amount > 0),
    description TEXT    NOT NULL,
    date        TEXT    NOT NULL
);
