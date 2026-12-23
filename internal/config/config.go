// Package config читает настройки приложения из переменных окружения и файла .env.
package config

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"strconv"

	"github.com/joho/godotenv"
)

const minSecretLen = 16

// Config — параметры запуска. Значений по умолчанию для обязательных
// параметров в коде нет намеренно: они задаются только в окружении.
type Config struct {
	Port          string
	DBPath        string
	SessionSecret string
	Debug         bool
}

// Load читает .env (если он есть), а затем переменные окружения.
// Уже заданные переменные окружения важнее значений из файла.
func Load() (Config, error) {
	if err := godotenv.Load(); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return Config{}, fmt.Errorf("чтение .env: %w", err)
	}

	cfg := Config{
		Port:          os.Getenv("PORT"),
		DBPath:        os.Getenv("DB_PATH"),
		SessionSecret: os.Getenv("SESSION_SECRET"),
		Debug:         os.Getenv("DEBUG") == "true",
	}

	const hint = "скопируйте .env.example в .env и проверьте значения"
	if p, err := strconv.Atoi(cfg.Port); err != nil || p < 1 || p > 65535 {
		return Config{}, fmt.Errorf("PORT должен быть числом от 1 до 65535: %s", hint)
	}
	if cfg.DBPath == "" {
		return Config{}, fmt.Errorf("не задан DB_PATH: %s", hint)
	}
	if len(cfg.SessionSecret) < minSecretLen {
		return Config{}, fmt.Errorf("SESSION_SECRET должен быть не короче %d символов: %s", minSecretLen, hint)
	}
	return cfg, nil
}
