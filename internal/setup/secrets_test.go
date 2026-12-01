package setup

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"syscall"
	"testing"
)

// Ways a typed key goes wrong: nothing typed; a line break that would start
// a second variable (LD_PRELOAD=…) in the file devbox-caves reads; a space,
// tab or accent from a bad copy; the spaces and newline a paste brings
// refused instead of trimmed; the key repeated in the message on screen.
func TestCheckKey(t *testing.T) {
	cases := []struct {
		key string
		ok  bool
	}{
		{"sk-ant-api03-abc_DEF-123", true},
		{"  test-key-not-real\n", true},
		{"", false},
		{" \t\n", false},
		{"test-key\nLD_PRELOAD=/tmp/x.so", false},
		{"test key", false},
		{"test\tkey", false},
		{"tést-key", false},
		{"test-key\x00", false},
	}
	for _, c := range cases {
		err := CheckKey(c.key)
		if (err == nil) != c.ok {
			t.Errorf("%q: got %v, want ok=%v", c.key, err, c.ok)
		}
		if trimmed := strings.TrimSpace(c.key); err != nil && trimmed != "" && strings.Contains(err.Error(), trimmed) {
			t.Errorf("%q: the message %q repeats the key", c.key, err)
		}
	}
}

// Ways the file's content goes wrong: a second line for the same provider
// (the old key could win), other providers' keys or comments lost, a pasted
// newline kept in the key, CRLF lines doubled, and a new file with no word
// on what it is.
func TestWithKey(t *testing.T) {
	cases := []struct {
		name, in, want string
	}{
		{
			name: "new file",
			in:   "",
			want: secretsHeader + "ANTHROPIC_API_KEY=new-key\n",
		},
		{
			name: "replaced, the rest kept",
			in:   "# mine\nOPENAI_API_KEY=other\nANTHROPIC_API_KEY=old-key\n",
			want: "# mine\nOPENAI_API_KEY=other\nANTHROPIC_API_KEY=new-key\n",
		},
		{
			name: "added after the others",
			in:   "OPENAI_API_KEY=other\n",
			want: "OPENAI_API_KEY=other\nANTHROPIC_API_KEY=new-key\n",
		},
		{
			name: "two lines for it become one",
			in:   "ANTHROPIC_API_KEY=old-1\nX=1\nANTHROPIC_API_KEY=old-2\n",
			want: "ANTHROPIC_API_KEY=new-key\nX=1\n",
		},
		{
			name: "a longer name that starts the same is another variable",
			in:   "ANTHROPIC_API_KEY_OLD=keep\n",
			want: "ANTHROPIC_API_KEY_OLD=keep\nANTHROPIC_API_KEY=new-key\n",
		},
		{
			name: "CRLF and no final newline",
			in:   "OPENAI_API_KEY=other\r\nANTHROPIC_API_KEY=old",
			want: "OPENAI_API_KEY=other\nANTHROPIC_API_KEY=new-key\n",
		},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := string(WithKey([]byte(c.in), "ANTHROPIC_API_KEY", "new-key\n")); got != c.want {
				t.Fatalf("got\n%s\nwant\n%s", got, c.want)
			}
		})
	}
}

// Which providers have a key is shown on screen, so only names come out, and
// comments or an emptied line don't count.
func TestSavedKeys(t *testing.T) {
	in := secretsHeader + "# OLD_API_KEY=x\nOPENAI_API_KEY=other\nGROQ_API_KEY=\nANTHROPIC_API_KEY=k\n"
	if got, want := SavedKeys([]byte(in)), []string{"OPENAI_API_KEY", "ANTHROPIC_API_KEY"}; !slices.Equal(got, want) {
		t.Fatalf("got %v, want %v", got, want)
	}
}

// Ways the file ends up readable by others: created under a permissive
// umask, an older file or folder left 0644/0755, a symlink followed to
// somewhere else; and a temporary file left behind with the key in it.
func TestWriteSecrets(t *testing.T) {
	old := syscall.Umask(0)
	t.Cleanup(func() { syscall.Umask(old) })

	t.Run("new", func(t *testing.T) {
		path := filepath.Join(t.TempDir(), "secrets", "caves.env")
		writeAndCheck(t, path)
	})
	t.Run("older and looser", func(t *testing.T) {
		dir := filepath.Join(t.TempDir(), "secrets")
		path := filepath.Join(dir, "caves.env")
		if err := os.Mkdir(dir, 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte("OLD=1\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		writeAndCheck(t, path)
	})
	t.Run("a symlink", func(t *testing.T) {
		root := t.TempDir()
		elsewhere := filepath.Join(root, "elsewhere")
		if err := os.WriteFile(elsewhere, []byte("untouched\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		path := filepath.Join(root, "secrets", "caves.env")
		if err := os.Mkdir(filepath.Dir(path), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.Symlink(elsewhere, path); err != nil {
			t.Fatal(err)
		}
		writeAndCheck(t, path)
		if data, _ := os.ReadFile(elsewhere); string(data) != "untouched\n" {
			t.Fatalf("the symlink's target was written: %q", data)
		}
	})
}

func writeAndCheck(t *testing.T, path string) {
	t.Helper()
	want := "ANTHROPIC_API_KEY=test-key-not-real\n"
	if err := WriteSecrets(path, []byte(want)); err != nil {
		t.Fatal(err)
	}
	fi, err := os.Lstat(path)
	if err != nil {
		t.Fatal(err)
	}
	if !fi.Mode().IsRegular() || fi.Mode().Perm() != 0o600 {
		t.Errorf("file mode %v, want a regular file 0600", fi.Mode())
	}
	if di, _ := os.Stat(filepath.Dir(path)); di.Mode().Perm() != 0o700 {
		t.Errorf("folder mode %v, want 0700", di.Mode().Perm())
	}
	if data, _ := os.ReadFile(path); string(data) != want {
		t.Errorf("content %q, want %q", data, want)
	}
	if entries, _ := os.ReadDir(filepath.Dir(path)); len(entries) != 1 {
		t.Errorf("%d files in the folder, want only caves.env", len(entries))
	}
}
