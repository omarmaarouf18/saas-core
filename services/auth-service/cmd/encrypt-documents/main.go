// Command encrypt-documents encrypts the stored documents that are still
// plaintext, and re-encrypts them when DOCUMENT_ENCRYPTION_KEY changes.
//
//	DOCUMENT_ENCRYPTION_KEY      the key the files must end up with
//	DOCUMENT_ENCRYPTION_KEY_OLD  the previous key; set it only for a key change
//
// It never guesses. A file that opens with neither key and is not a
// recognizable plaintext document may be encrypted with a third key, so the
// tool lists it and stops before it changes anything.
package main

import (
	"errors"
	"flag"
	"fmt"
	"io/fs"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"syscall"

	"github.com/project/shared/infra/storage"
)

const (
	keyEnv    = "DOCUMENT_ENCRYPTION_KEY"
	oldKeyEnv = "DOCUMENT_ENCRYPTION_KEY_OLD"

	// tempPrefix and tempSuffix name the partly written replacements. One that is found at
	// startup is left from an interrupted run, and its original is intact.
	tempPrefix = ".encrypt-documents-"
	tempSuffix = ".tmp"
)

type action int

const (
	actionSkip    action = iota // already encrypted with the current key
	actionEncrypt               // plaintext
	actionRekey                 // encrypted with the old key
)

type options struct {
	dir     string
	current *storage.DocCipher
	old     *storage.DocCipher // nil unless the key is being changed
	dryRun  bool
}

type result struct {
	encrypted, rekeyed, skipped int
}

func main() {
	dirFlag := flag.String("dir", "", "Path to storage directory containing documents")
	keyFlag := flag.String("key", "", "DOCUMENT_ENCRYPTION_KEY (32-byte hex string); prefer the environment variable, which stays out of the process list")
	dryRun := flag.Bool("dry-run", false, "Report what would change without writing anything")
	flag.Parse()

	dir := *dirFlag
	if dir == "" {
		dir = os.Getenv("STORAGE_BASE_DIR")
	}
	if dir == "" {
		dir = "./data/documents"
	}
	key := *keyFlag
	if key == "" {
		key = os.Getenv(keyEnv)
	}

	opts, err := newOptions(dir, key, os.Getenv(oldKeyEnv), *dryRun)
	if err != nil {
		log.Fatalf("[MIGRATION ERROR] %v", err)
	}
	res, err := run(opts)
	if err != nil {
		log.Fatalf("[MIGRATION ERROR] %v (done before the error: %d encrypted, %d re-encrypted)", err, res.encrypted, res.rekeyed)
	}
	verb := "MIGRATION COMPLETE"
	if opts.dryRun {
		verb = "DRY RUN, NOTHING WRITTEN"
	}
	log.Printf("[%s] Processed %d files (%d encrypted, %d re-encrypted from the old key, %d already encrypted)",
		verb, res.encrypted+res.rekeyed+res.skipped, res.encrypted, res.rekeyed, res.skipped)
}

func newOptions(dir, key, oldKey string, dryRun bool) (options, error) {
	absDir, err := filepath.Abs(dir)
	if err != nil {
		return options{}, fmt.Errorf("invalid storage directory: %w", err)
	}
	opts := options{dir: absDir, dryRun: dryRun}
	if key == "" {
		return options{}, fmt.Errorf("%s environment variable or -key flag is required", keyEnv)
	}
	if opts.current, err = storage.NewDocCipher(key); err != nil {
		return options{}, fmt.Errorf("%s: %w", keyEnv, err)
	}
	if oldKey != "" {
		if strings.EqualFold(oldKey, key) {
			return options{}, fmt.Errorf("%s and %s are the same key", oldKeyEnv, keyEnv)
		}
		if opts.old, err = storage.NewDocCipher(oldKey); err != nil {
			return options{}, fmt.Errorf("%s: %w", oldKeyEnv, err)
		}
	}
	return opts, nil
}

// run checks every file first and writes only if all of them are understood.
// It can be repeated: files that already use the current key are skipped.
func run(opts options) (result, error) {
	var res result
	if _, err := os.Stat(opts.dir); errors.Is(err, os.ErrNotExist) && opts.old == nil {
		// #nosec G706 //nolint:gosec -- admin CLI tool logging the operator's own path
		log.Printf("[MIGRATION] Storage directory %s does not exist. Nothing to migrate.", opts.dir)
		return res, nil
	}

	var todo, leftovers, refused []string
	err := filepath.WalkDir(opts.dir, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			return nil
		}
		if strings.HasPrefix(d.Name(), tempPrefix) && strings.HasSuffix(d.Name(), tempSuffix) {
			leftovers = append(leftovers, path)
			return nil
		}
		if !d.Type().IsRegular() {
			refused = append(refused, path+": not a regular file")
			return nil
		}
		// #nosec G304 G122 //nolint:gosec -- admin CLI tool reading files of the directory it was given
		data, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		act, _, err := classify(data, opts.current, opts.old)
		switch {
		case err != nil:
			refused = append(refused, fmt.Sprintf("%s: %v", path, err))
		case act == actionSkip:
			res.skipped++
		default:
			todo = append(todo, path)
		}
		return nil
	})
	if err != nil {
		return res, fmt.Errorf("scanning %s: %w", opts.dir, err)
	}
	if len(refused) > 0 {
		return res, fmt.Errorf("nothing was changed: %d file(s) cannot be processed safely:\n  %s", len(refused), strings.Join(refused, "\n  "))
	}

	if !opts.dryRun {
		for _, path := range leftovers {
			// #nosec G304 G703 //nolint:gosec -- this tool's own temp file inside the scanned directory
			if err := os.Remove(path); err != nil {
				return res, fmt.Errorf("removing leftover temp file: %w", err)
			}
		}
	}
	for _, path := range todo {
		act, err := convert(path, opts)
		if err != nil {
			return res, fmt.Errorf("%s: %w", path, err)
		}
		switch act {
		case actionEncrypt:
			res.encrypted++
		case actionRekey:
			res.rekeyed++
		case actionSkip:
			res.skipped++
		}
	}
	return res, nil
}

// classify decides what a file is and returns its plaintext.
func classify(data []byte, current, old *storage.DocCipher) (action, []byte, error) {
	plaintext, err := current.Open(data)
	if err == nil {
		return actionSkip, plaintext, nil
	}
	if old != nil {
		if plaintext, oldErr := old.Open(data); oldErr == nil {
			return actionRekey, plaintext, nil
		}
	}
	if storage.HasDocMarker(data) {
		// Encrypted for certain, but not with a key we were given, or damaged.
		return 0, nil, err
	}
	// No marker: plaintext, or a file from before the marker under another
	// key. Only the types the services accept for upload count as plaintext.
	switch http.DetectContentType(data) {
	case "image/jpeg", "image/png", "application/pdf":
		return actionEncrypt, data, nil
	}
	return 0, nil, fmt.Errorf("neither a JPEG, PNG or PDF nor readable with the given key; it may be encrypted with another key (set %s) or damaged", oldKeyEnv)
}

// convert re-reads the file and replaces it with a version encrypted with the
// current key.
func convert(path string, opts options) (action, error) {
	// #nosec G304 //nolint:gosec -- path comes from walking the storage directory
	data, err := os.ReadFile(path)
	if err != nil {
		return 0, err
	}
	act, plaintext, err := classify(data, opts.current, opts.old)
	if err != nil || act == actionSkip || opts.dryRun {
		return act, err
	}
	sealed, err := opts.current.Seal(plaintext)
	if err != nil {
		return 0, err
	}
	return act, replaceFile(path, sealed)
}

// replaceFile swaps the content atomically, so an interruption leaves either
// the old or the new file and never half of one. The new file keeps the owner
// and mode: the tool often runs as root on files the service user must read.
func replaceFile(path string, data []byte) (err error) {
	info, err := os.Stat(path)
	if err != nil {
		return err
	}
	tmp, err := os.CreateTemp(filepath.Dir(path), tempPrefix+"*"+tempSuffix)
	if err != nil {
		return err
	}
	defer func() {
		if err != nil {
			_ = tmp.Close()
			_ = os.Remove(tmp.Name())
		}
	}()
	if _, err = tmp.Write(data); err != nil {
		return err
	}
	if st, ok := info.Sys().(*syscall.Stat_t); ok {
		if err = tmp.Chown(int(st.Uid), int(st.Gid)); err != nil {
			return fmt.Errorf("keeping the file owner: %w", err)
		}
	}
	if err = tmp.Chmod(info.Mode().Perm()); err != nil {
		return err
	}
	if err = tmp.Sync(); err != nil {
		return err
	}
	if err = tmp.Close(); err != nil {
		return err
	}
	// #nosec G703 //nolint:gosec -- path comes from walking the storage directory
	return os.Rename(tmp.Name(), path)
}
