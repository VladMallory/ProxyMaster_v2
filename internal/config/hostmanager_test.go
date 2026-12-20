package config

import (
	"os"
	"os/exec"
	"strings"
	"testing"
)

func TestLoadHostManagerConfig(t *testing.T) {
	t.Parallel()

	if os.Getenv("TEST_HOST_MANAGER_CONFIG") == "1" {
		cfg := LoadHostManager()
		if cfg.RemnawaveBaseURL != "https://panel.example.com" ||
			cfg.RemnawaveAPIKey != "key=abc" ||
			cfg.RemnawaveToken != "token" ||
			cfg.DatabaseURL != "postgres://db" ||
			cfg.LoggerLevel != "info" {
			t.Fatalf("неожиданный конфиг: %+v", cfg)
		}

		return
	}

	env := replaceConfigEnv(os.Environ(), map[string]string{
		"TEST_HOST_MANAGER_CONFIG": "1",
		"REMNA_PANEL":              "https://panel.example.com/auth/login?key=abc",
		"REMNA_TOKEN":              "token",
		"DATABASE_URL":             "postgres://db",
	})
	cmd := exec.Command(os.Args[0], "-test.run=^TestLoadHostManagerConfig$")
	cmd.Env = env

	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("LoadHostManager не прошёл: %v\n%s", err, out)
	}
}

func replaceConfigEnv(env []string, overrides map[string]string) []string {
	result := make([]string, 0, len(env)+len(overrides))
	for _, item := range env {
		key, _, _ := strings.Cut(item, "=")
		if _, replaced := overrides[key]; replaced {
			continue
		}
		result = append(result, item)
	}
	for key, value := range overrides {
		result = append(result, key+"="+value)
	}

	return result
}
