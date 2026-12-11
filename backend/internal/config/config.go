package config

import (
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/knadh/koanf/providers/confmap"
	"github.com/knadh/koanf/providers/env/v2"
	"github.com/knadh/koanf/v2"
)

type HTTPConfig struct {
	Address      string        `koanf:"address"`
	ReadTimeout  time.Duration `koanf:"read_timeout"`
	WriteTimeout time.Duration `koanf:"write_timeout"`
	IdleTimeout  time.Duration `koanf:"idle_timeout"`
}
type JWTConfig struct {
	Secret     string        `koanf:"secret"`
	AccessTTL  time.Duration `koanf:"access_ttl"`
	RefreshTTL time.Duration `koanf:"refresh_ttl"`
}
type Config struct {
	HTTP     HTTPConfig     `koanf:"http"`
	Postgres PostgresConfig `koanf:"postgres"`
	JWT      JWTConfig      `koanf:"jwt"`
	MinIO    MinIOConfig    `koanf:"minio"`
}

type PostgresConfig struct {
	DSN            string        `koanf:"dsn"`
	ConnectTimeout time.Duration `koanf:"connect_timeout"`
	QueryTimeout   time.Duration `koanf:"query_timeout"`
}

type MinIOConfig struct {
	PublicEndpoint   string        `koanf:"public_endpoint"`
	Region           string        `koanf:"region"`
	Endpoint         string        `koanf:"endpoint"`
	AccessKey        string        `koanf:"access_key"`
	SecretKey        string        `koanf:"secret_key"`
	Bucket           string        `koanf:"bucket"`
	UseSSL           bool          `koanf:"use_ssl"`
	OperationTimeout time.Duration `koanf:"operation_timeout"`
}

func Load() (Config, error) {
	k := koanf.New(".")

	err := k.Load(confmap.Provider(map[string]interface{}{
		"http.address":             ":8080",
		"http.read_timeout":        10 * time.Second,
		"http.write_timeout":       10 * time.Second,
		"http.idle_timeout":        60 * time.Second,
		"postgres.connect_timeout": 5 * time.Second,
		"jwt.access_ttl":           15 * time.Minute,
		"minio.endpoint":           "localhost:9000",
		"minio.region":             "us-east-1",
		"minio.bucket":             "product-images",
		"minio.use_ssl":            false,
		"minio.operation_timeout":  10 * time.Second,
		"jwt.refresh_ttl":          7 * 24 * time.Hour,
		"postgres.query_timeout":   5 * time.Second,
	}, "."), nil)

	if err != nil {
		return Config{}, err
	}

	err = k.Load(env.Provider(".", env.Opt{
		Prefix: "MARKETPLACE_",
		TransformFunc: func(key, value string) (string, any) {
			key = strings.TrimPrefix(key, "MARKETPLACE_")
			key = strings.ToLower(key)
			key = strings.ReplaceAll(key, "__", ".")
			return key, value
		},
	}), nil)

	if err != nil {
		return Config{}, err
	}

	var cfg Config

	err = k.Unmarshal("", &cfg)
	if err != nil {
		return Config{}, fmt.Errorf("не удалось преобразовать конфиг: %w", err)
	}

	err = cfg.Validate()
	if err != nil {
		return Config{}, fmt.Errorf("не пройдена валидация: %w", err)
	}

	return cfg, nil
}

func (c Config) Validate() error {
	if strings.TrimSpace(c.HTTP.Address) == "" {
		return errors.New("адрес не может быть пустым")
	}
	if c.HTTP.ReadTimeout <= 0 {
		return fmt.Errorf("ReadTimeout должен быть больше нуля. Получено : %s", c.HTTP.ReadTimeout)
	}
	if c.HTTP.WriteTimeout <= 0 {
		return fmt.Errorf("WriteTimeout должен быть больше нуля. Получено : %s", c.HTTP.WriteTimeout)
	}
	if c.HTTP.IdleTimeout <= 0 {
		return fmt.Errorf("IdleTimeout должен быть больше нуля. Получено : %s", c.HTTP.IdleTimeout)
	}
	if strings.TrimSpace(c.Postgres.DSN) == "" {
		return errors.New("строка подключения к бд не может быть пустая")
	}
	if c.Postgres.ConnectTimeout <= 0 {
		return fmt.Errorf("ConnectTimeout бд должен быть больше нуля. Получено : %s", c.Postgres.ConnectTimeout)
	}
	if strings.TrimSpace(c.JWT.Secret) == "" {
		return errors.New("jwt.secret  не должен быть пустым")
	}
	if c.JWT.AccessTTL <= 0 {
		return fmt.Errorf("jwt.access_ttl  должен быть больше 0. Получено : %s", c.JWT.AccessTTL)
	}
	if strings.TrimSpace(c.MinIO.Bucket) == "" {
		return fmt.Errorf("minio.bucket  не должен быть пустым. Получено : %s", c.MinIO.Bucket)
	}
	if strings.TrimSpace(c.MinIO.AccessKey) == "" {
		return errors.New("minio.access_key  не должен быть пустым.")
	}
	if strings.TrimSpace(c.MinIO.SecretKey) == "" {
		return errors.New("minio.secret_key не должен быть пустым.")
	}
	if strings.TrimSpace(c.MinIO.Endpoint) == "" {
		return fmt.Errorf("minio.endpoint  не должен быть пустым. Получено : %s", c.MinIO.Endpoint)
	}
	if c.MinIO.OperationTimeout <= 0 {
		return fmt.Errorf("minio.operation_timeout должен быть больше 0. Получено : %s", c.MinIO.OperationTimeout)
	}
	if c.JWT.RefreshTTL <= 0 {
		return fmt.Errorf("jwt.refresh_ttl должен быть больше 0. Получено : %s", c.JWT.RefreshTTL)
	}
	if c.Postgres.QueryTimeout < time.Millisecond {
		return fmt.Errorf("Postgres.QueryTimeout  должен быть не меньше 1 мс. Получено : %s", c.Postgres.QueryTimeout)
	}
	return nil
}
