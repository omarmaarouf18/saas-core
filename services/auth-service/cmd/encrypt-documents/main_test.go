package main

import (
	"bytes"
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"encoding/hex"
	"io"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"

	"github.com/project/shared/infra/storage"
)

const (
	oldKey   = "0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef"
	newKey   = "fedcba9876543210fedcba9876543210fedcba9876543210fedcba9876543210"
	otherKey = "00112233445566778899aabbccddeeff00112233445566778899aabbccddeeff"
)

var pdf = []byte("%PDF-1.7 passport scan")

// legacy encrypts the way files were stored before the format marker.
func legacy(t *testing.T, hexKey string, plaintext []byte) []byte {
	t.Helper()
	key, err := hex.DecodeString(hexKey)
	if err != nil {
		t.Fatal(err)
	}
	block, err := aes.NewCipher(key)
	if err != nil {
		t.Fatal(err)
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		t.Fatal(err)
	}
	nonce := make([]byte, gcm.NonceSize())
	if _, err := rand.Read(nonce); err != nil {
		t.Fatal(err)
	}
	return gcm.Seal(nonce, nonce, plaintext, nil)
}

func marked(t *testing.T, hexKey string, plaintext []byte) []byte {
	t.Helper()
	c, err := storage.NewDocCipher(hexKey)
	if err != nil {
		t.Fatal(err)
	}
	data, err := c.Seal(plaintext)
	if err != nil {
		t.Fatal(err)
	}
	return data
}

func writeFiles(t *testing.T, files map[string][]byte) string {
	t.Helper()
	dir := t.TempDir()
	for name, data := range files {
		path := filepath.Join(dir, name)
		if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, data, 0600); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

func runTool(t *testing.T, dir, key, old string, dryRun bool) (result, error) {
	t.Helper()
	opts, err := newOptions(dir, key, old, dryRun)
	if err != nil {
		t.Fatal(err)
	}
	return run(opts)
}

// assertServed reads the files the way the services do.
func assertServed(t *testing.T, dir, key string, want map[string][]byte) {
	t.Helper()
	store, err := storage.NewLocalStorage(dir, "http://localhost", "secret", key, "production")
	if err != nil {
		t.Fatal(err)
	}
	for name, plaintext := range want {
		rc, err := store.OpenFile(name)
		if err != nil {
			t.Fatalf("OpenFile(%s): %v", name, err)
		}
		got, err := io.ReadAll(rc)
		if err != nil {
			t.Fatal(err)
		}
		if !bytes.Equal(got, plaintext) {
			t.Fatalf("%s = %q, want %q", name, got, plaintext)
		}
	}
}

func assertUnchanged(t *testing.T, dir string, files map[string][]byte) {
	t.Helper()
	for name, want := range files {
		got, err := os.ReadFile(filepath.Join(dir, name))
		if err != nil {
			t.Fatal(err)
		}
		if !bytes.Equal(got, want) {
			t.Fatalf("%s was changed", name)
		}
	}
}

func TestRun_KeyChange(t *testing.T) {
	jpeg := []byte("\xFF\xD8\xFF\xE0 photo")
	dir := writeFiles(t, map[string][]byte{
		"kyc/legacy.pdf":    legacy(t, oldKey, pdf),
		"kyc/marked.pdf":    marked(t, oldKey, pdf),
		"kyc/converted.pdf": marked(t, newKey, pdf),
		"plain.jpg":         jpeg,
	})
	want := map[string][]byte{"kyc/legacy.pdf": pdf, "kyc/marked.pdf": pdf, "kyc/converted.pdf": pdf, "plain.jpg": jpeg}

	res, err := runTool(t, dir, newKey, oldKey, false)
	if err != nil {
		t.Fatal(err)
	}
	if res != (result{encrypted: 1, rekeyed: 2, skipped: 1}) {
		t.Fatalf("result = %+v", res)
	}
	assertServed(t, dir, newKey, want)

	// A second run, with or without the old key, changes nothing.
	for _, old := range []string{oldKey, ""} {
		if res, err = runTool(t, dir, newKey, old, false); err != nil {
			t.Fatal(err)
		}
		if res != (result{skipped: 4}) {
			t.Fatalf("second run result = %+v", res)
		}
	}
	assertServed(t, dir, newKey, want)
}

// Issue #20: after a key change, running the tool with only the new key used
// to encrypt the already encrypted files a second time.
func TestRun_RefusesFilesOfAnUnknownKey(t *testing.T) {
	cases := map[string][]byte{
		"legacy file":   legacy(t, oldKey, pdf),
		"marked file":   marked(t, oldKey, pdf),
		"unknown bytes": []byte("notes"),
		"empty file":    {},
	}
	for name, data := range cases {
		t.Run(name, func(t *testing.T) {
			files := map[string][]byte{"a-plain.pdf": pdf, "b": data}
			dir := writeFiles(t, files)
			for _, old := range []string{"", otherKey} {
				res, err := runTool(t, dir, newKey, old, false)
				if err == nil {
					t.Fatalf("run = %+v, want an error", res)
				}
				if !strings.Contains(err.Error(), filepath.Join(dir, "b")) {
					t.Fatalf("error does not name the file: %v", err)
				}
				// Not even the plaintext file next to it is touched.
				assertUnchanged(t, dir, files)
			}
		})
	}
}

func TestRun_CurrentKeyOnly(t *testing.T) {
	old := legacy(t, newKey, pdf)
	dir := writeFiles(t, map[string][]byte{"legacy.pdf": old, "plain.pdf": pdf})
	res, err := runTool(t, dir, newKey, "", false)
	if err != nil {
		t.Fatal(err)
	}
	if res != (result{encrypted: 1, skipped: 1}) {
		t.Fatalf("result = %+v", res)
	}
	assertUnchanged(t, dir, map[string][]byte{"legacy.pdf": old})
	assertServed(t, dir, newKey, map[string][]byte{"legacy.pdf": pdf, "plain.pdf": pdf})
}

func TestRun_DryRunWritesNothing(t *testing.T) {
	files := map[string][]byte{
		"legacy.pdf":                  legacy(t, oldKey, pdf),
		"plain.pdf":                   pdf,
		tempPrefix + "1" + tempSuffix: []byte("partial"),
	}
	dir := writeFiles(t, files)
	res, err := runTool(t, dir, newKey, oldKey, true)
	if err != nil {
		t.Fatal(err)
	}
	if res != (result{encrypted: 1, rekeyed: 1}) {
		t.Fatalf("result = %+v", res)
	}
	assertUnchanged(t, dir, files)
}

func TestRun_RemovesLeftoversAndKeepsOwnerAndMode(t *testing.T) {
	dir := writeFiles(t, map[string][]byte{
		"doc.pdf":                     legacy(t, oldKey, pdf),
		tempPrefix + "1" + tempSuffix: []byte("partial"),
	})
	path := filepath.Join(dir, "doc.pdf")
	if err := os.Chmod(path, 0640); err != nil {
		t.Fatal(err)
	}
	if os.Geteuid() == 0 {
		if err := os.Chown(path, 1234, 1234); err != nil {
			t.Fatal(err)
		}
	}
	before, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := runTool(t, dir, newKey, oldKey, false); err != nil {
		t.Fatal(err)
	}
	after, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	b, a := before.Sys().(*syscall.Stat_t), after.Sys().(*syscall.Stat_t)
	if a.Uid != b.Uid || a.Gid != b.Gid || after.Mode() != before.Mode() {
		t.Fatalf("owner/mode changed: %d:%d %v -> %d:%d %v", b.Uid, b.Gid, before.Mode(), a.Uid, a.Gid, after.Mode())
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 1 {
		t.Fatalf("%d entries left in the directory, want only the document", len(entries))
	}
}

func TestRun_MissingDirectory(t *testing.T) {
	missing := filepath.Join(t.TempDir(), "missing")
	if _, err := runTool(t, missing, newKey, "", false); err != nil {
		t.Fatalf("without an old key: %v", err)
	}
	// During a key change a mistyped path must not look like success.
	if _, err := runTool(t, missing, newKey, oldKey, false); err == nil {
		t.Fatal("key change on a missing directory = nil error, want an error")
	}
}

func TestNewOptions_RefusesBadKeysWithoutPrintingThem(t *testing.T) {
	cases := []struct{ name, key, old string }{
		{name: "no key"},
		{name: "key is not hex", key: "secret-value"},
		{name: "old key is short", key: newKey, old: "abcd1234"},
		{name: "same key", key: newKey, old: strings.ToUpper(newKey)},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, err := newOptions(t.TempDir(), tc.key, tc.old, false)
			if err == nil {
				t.Fatal("newOptions = nil error, want an error")
			}
			for _, secret := range []string{tc.key, tc.old} {
				if secret != "" && strings.Contains(err.Error(), secret) {
					t.Fatalf("error contains a key: %v", err)
				}
			}
		})
	}
}
