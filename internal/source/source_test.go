package source

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"testing"
)

func TestCheckPath(t *testing.T) {
	tests := []struct {
		kind Kind
		path string
		want error
	}{
		{EnvExample, ".env.example", nil},
		{EnvExample, "config/.env.example", nil},
		{EnvExample, `config\.env.example`, nil},
		{Schema, "app.contract.json", nil},
		{Docs, "docs/CONFIG.md", nil},

		{EnvExample, ".env", ErrRealEnv},
		{EnvExample, "config/.env", ErrRealEnv},
		{EnvExample, `config\.env`, ErrRealEnv},
		{EnvExample, ".ENV", ErrRealEnv},
		{EnvExample, ".env.local", ErrRealEnv},
		{EnvExample, ".env.production", ErrRealEnv},
		{EnvExample, ".env.example.local", ErrRealEnv},
		{EnvExample, ".env.example/../.env", ErrRealEnv},
		{EnvExample, "app.env", ErrRealEnv},
		{Schema, ".env", ErrRealEnv},
		{Schema, ".env.contract.json", ErrRealEnv},
		{Docs, ".env.md", ErrRealEnv},

		{EnvExample, "settings.txt", ErrName},
		{EnvExample, "", ErrName},
		{EnvExample, "app.contract.json", ErrName},
		{Schema, "config.json", ErrName},
		{Schema, ".contract.json", ErrName},
		{Schema, ".env.example", ErrName},
		{Docs, "CONFIG.txt", ErrName},

		{EnvExample, "*/.env.example", ErrGlob},
		{Schema, "[ab].contract.json", ErrGlob},
		{Schema, "app-prod.contract.json", ErrSensitive},
		{EnvExample, "deploy/production/.env.example", ErrSensitive},
		{Schema, "Secrets/app.contract.json", ErrSensitive},
		{EnvExample, "//host/share/.env.example", ErrNetwork},
		{EnvExample, `\\host\share\.env.example`, ErrNetwork},
	}
	for _, tt := range tests {
		if got := CheckPath(tt.kind, tt.path); got != tt.want {
			t.Errorf("CheckPath(%d, %q) = %v, want %v", tt.kind, tt.path, got, tt.want)
		}
	}
}

func TestRead(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "app.contract.json")
	if _, err := Read(Schema, path); !errors.Is(err, ErrUnreadable) {
		t.Fatalf("missing file: %v", err)
	}
	if err := os.WriteFile(path, []byte("{}"), 0o600); err != nil {
		t.Fatal(err)
	}
	if data, err := Read(Schema, path); err != nil || string(data) != "{}" {
		t.Fatalf("regular file: %q, %v", data, err)
	}
	if err := os.WriteFile(path, bytes.Repeat([]byte(" "), maxSize+1), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := Read(Schema, path); !errors.Is(err, ErrTooLarge) {
		t.Fatalf("large file: %v", err)
	}
	folder := filepath.Join(dir, "folder.contract.json")
	if err := os.Mkdir(folder, 0o700); err != nil {
		t.Fatal(err)
	}
	if _, err := Read(Schema, folder); !errors.Is(err, ErrNotRegular) {
		t.Fatalf("directory: %v", err)
	}
}

func TestReadRefusesSymlinkToRealEnv(t *testing.T) {
	dir := t.TempDir()
	target := filepath.Join(dir, ".env")
	if err := os.WriteFile(target, []byte("A=synthetic-canary\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := Read(EnvExample, target); !errors.Is(err, ErrRealEnv) {
		t.Fatalf("real .env: %v", err)
	}
	link := filepath.Join(dir, ".env.example")
	if err := os.Symlink(target, link); err != nil {
		// A temporary directory on Linux always allows symbolic links, and
		// Linux CI is the gate for this refusal, so a skip there would let
		// it go unchecked.
		if runtime.GOOS == "linux" {
			t.Fatalf("cannot create a symbolic link on Linux: %v", err)
		}
		t.Skip("symbolic links are not available here")
	}
	if _, err := Read(EnvExample, link); !errors.Is(err, ErrNotRegular) {
		t.Fatalf("symlink: %v", err)
	}
}
