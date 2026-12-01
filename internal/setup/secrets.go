package setup

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// Provider is a model provider caves can use with a key from its
// environment.
type Provider struct {
	Title  string
	EnvVar string
}

// Providers are the ones ds setup offers, with the variables caves reads
// their keys from (caves' crates/uh-ai/src/env_api_keys.rs). caves knows
// more; /login in caves takes any of them, and subscriptions.
var Providers = []Provider{
	{"Anthropic (Claude)", "ANTHROPIC_API_KEY"},
	{"OpenAI", "OPENAI_API_KEY"},
	{"Google Gemini", "GEMINI_API_KEY"},
	{"OpenRouter", "OPENROUTER_API_KEY"},
	{"xAI (Grok)", "XAI_API_KEY"},
	{"Mistral", "MISTRAL_API_KEY"},
	{"DeepSeek", "DEEPSEEK_API_KEY"},
	{"Groq", "GROQ_API_KEY"},
}

// ProviderFor returns the provider whose key is in envVar.
func ProviderFor(envVar string) (Provider, bool) {
	for _, p := range Providers {
		if p.EnvVar == envVar {
			return p, true
		}
	}
	return Provider{}, false
}

// secretsHeader opens a new secrets file, saying what it is to whoever finds it.
const secretsHeader = `# Model keys for caves, written by ds setup caves. devbox-caves serve reads
# them into caves' environment; only you can read this file.
`

// CheckKey says why key can't be saved, after trimming the spaces a paste
// brings. Its message never repeats the key: it is shown on screen.
func CheckKey(key string) error {
	key = strings.TrimSpace(key)
	switch {
	case key == "":
		return errors.New("paste the key, or press Ctrl-C to stop")
	// One line per key: a line break would start another variable, and
	// devbox-caves reads every byte up to the end of the line.
	case strings.ContainsFunc(key, func(r rune) bool { return r <= ' ' || r >= 0x7f }):
		return errors.New("a key has no spaces, line breaks or accents: copy it again")
	}
	return nil
}

// WithKey returns the secrets file content with name set to key: a line
// that sets name already is replaced, everything else is kept.
func WithKey(content []byte, name, key string) []byte {
	line := name + "=" + strings.TrimSpace(key)
	var lines []string
	replaced := false
	for l := range strings.Lines(string(content)) {
		l = strings.TrimRight(l, "\r\n")
		if strings.HasPrefix(l, name+"=") {
			if replaced {
				continue // a second line for name would hide the new key
			}
			l, replaced = line, true
		}
		lines = append(lines, l)
	}
	if len(lines) == 0 {
		lines = strings.Split(strings.TrimSuffix(secretsHeader, "\n"), "\n")
	}
	if !replaced {
		lines = append(lines, line)
	}
	return []byte(strings.Join(lines, "\n") + "\n")
}

// SavedKeys returns the names that have a value in the secrets file content,
// never the values.
func SavedKeys(content []byte) []string {
	var names []string
	for l := range strings.Lines(string(content)) {
		name, value, ok := strings.Cut(strings.TrimSpace(l), "=")
		if ok && value != "" && !strings.HasPrefix(name, "#") {
			names = append(names, name)
		}
	}
	return names
}

// WriteSecrets replaces path with data, readable by the developer only: the
// folder is 0700 and the file 0600 from the moment it exists, whatever the
// umask or an older file's mode.
func WriteSecrets(path string, data []byte) error {
	return writeFile(path, data, 0o700, 0o600)
}

// writeFile replaces path with data through a file beside it, renamed into
// place, so a crash leaves the old file or the new one and never half of
// either. The folder is made with dirMode, or narrowed to it when it lets
// more people in; a narrower one is left as it is.
func writeFile(path string, data []byte, dirMode, mode os.FileMode) error {
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, dirMode); err != nil {
		return fmt.Errorf("create %s: %w", dir, err)
	}
	fi, err := os.Stat(dir)
	if err != nil {
		return fmt.Errorf("create %s: %w", dir, err)
	}
	if extra := fi.Mode().Perm() &^ dirMode; extra != 0 {
		if err := os.Chmod(dir, fi.Mode().Perm()&dirMode); err != nil {
			return fmt.Errorf("restrict %s: %w", dir, err)
		}
	}
	// CreateTemp makes the file 0600 before anything is written to it.
	tmp, err := os.CreateTemp(dir, "."+filepath.Base(path)+"-*")
	if err != nil {
		return fmt.Errorf("write %s: %w", path, err)
	}
	defer func() { _ = os.Remove(tmp.Name()) }() // gone already once renamed
	if _, err := tmp.Write(data); err != nil {
		_ = tmp.Close()
		return fmt.Errorf("write %s: %w", path, err)
	}
	if err := tmp.Chmod(mode); err != nil {
		_ = tmp.Close()
		return fmt.Errorf("write %s: %w", path, err)
	}
	if err := tmp.Close(); err != nil {
		return fmt.Errorf("write %s: %w", path, err)
	}
	if err := os.Rename(tmp.Name(), path); err != nil {
		return fmt.Errorf("write %s: %w", path, err)
	}
	return nil
}
