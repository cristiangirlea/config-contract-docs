// Package source is the only place that opens files. It decides from the path
// alone whether a file may be read, before touching the filesystem.
package source

import (
	"errors"
	"io"
	"os"
	"strings"
)

const maxSize = 1 << 20

// Kind is the role a file plays, which fixes the names it may have.
type Kind int

const (
	EnvExample Kind = iota
	Schema
	Docs
)

// Errors never include the path or an operating system message.
var (
	ErrRealEnv    = errors.New("refused: only a file named exactly .env.example may be read, never a real .env file")
	ErrName       = errors.New("refused: expected .env.example, *.contract.json or *.md for this option")
	ErrGlob       = errors.New("refused: glob characters are not allowed; name one file explicitly")
	ErrSensitive  = errors.New("refused: path names a production, secret or credential location")
	ErrNetwork    = errors.New("refused: network paths are not allowed")
	ErrNotRegular = errors.New("refused: not a regular file (symbolic links are not followed)")
	ErrTooLarge   = errors.New("refused: file is larger than 1 MiB")
	ErrUnreadable = errors.New("file does not exist or cannot be read")
)

// CheckPath applies the name policy without any filesystem access.
func CheckPath(kind Kind, path string) error {
	if strings.ContainsAny(path, "*?[]{}") {
		return ErrGlob
	}
	slashed := strings.ReplaceAll(path, `\`, "/")
	if strings.HasPrefix(slashed, "//") {
		return ErrNetwork
	}
	base := slashed[strings.LastIndex(slashed, "/")+1:]
	if isRealEnv(base) {
		return ErrRealEnv
	}

	var allowed bool
	switch kind {
	case EnvExample:
		allowed = base == ".env.example"
	case Schema:
		allowed = strings.HasSuffix(base, ".contract.json") && base != ".contract.json"
	case Docs:
		allowed = strings.HasSuffix(base, ".md") && base != ".md"
	}
	if !allowed {
		return ErrName
	}

	words := strings.FieldsFunc(strings.ToLower(slashed), func(r rune) bool {
		return (r < 'a' || r > 'z') && (r < '0' || r > '9')
	})
	for _, word := range words {
		switch word {
		case "prod", "production", "secret", "secrets", "credential", "credentials":
			return ErrSensitive
		}
	}
	return nil
}

func isRealEnv(base string) bool {
	if base == ".env.example" {
		return false
	}
	lower := strings.ToLower(base)
	return strings.HasPrefix(lower, ".env") || strings.HasSuffix(lower, ".env")
}

// Read returns the content of one explicitly named, policy-approved file.
func Read(kind Kind, path string) ([]byte, error) {
	if err := CheckPath(kind, path); err != nil {
		return nil, err
	}
	named, err := os.Lstat(path)
	if err != nil {
		return nil, ErrUnreadable
	}
	if !named.Mode().IsRegular() {
		return nil, ErrNotRegular
	}
	f, err := os.Open(path)
	if err != nil {
		return nil, ErrUnreadable
	}
	defer f.Close()
	// Guard against the file being swapped for a link after Lstat.
	opened, err := f.Stat()
	if err != nil {
		return nil, ErrUnreadable
	}
	if !os.SameFile(named, opened) {
		return nil, ErrNotRegular
	}
	data, err := io.ReadAll(io.LimitReader(f, maxSize+1))
	if err != nil {
		return nil, ErrUnreadable
	}
	if len(data) > maxSize {
		return nil, ErrTooLarge
	}
	return data, nil
}
