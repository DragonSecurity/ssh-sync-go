package ageutil

import (
	"bufio"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"filippo.io/age"
)

// DefaultIdentityPath returns ~/.config/age/key.txt (without checking existence).
func DefaultIdentityPath() string {
	home, _ := os.UserHomeDir()
	return filepath.Join(home, ".config", "age", "key.txt")
}

// GenerateIdentity creates a new X25519 identity at outPath.
// If outPath is empty, it defaults to ~/.config/age/key.txt.
// If the file exists and force==false, it returns an error.
// Returns (publicRecipient, actualOutPath).
func GenerateIdentity(outPath string, force bool) (string, string, error) {
	if outPath == "" {
		outPath = DefaultIdentityPath()
	}
	// Ensure parent dir exists
	if err := os.MkdirAll(filepath.Dir(outPath), 0o700); err != nil {
		return "", "", err
	}
	if _, err := os.Stat(outPath); err == nil && !force {
		return "", "", fmt.Errorf("identity already exists: %s (use --force to overwrite)", outPath)
	}

	// Generate identity
	id, err := age.GenerateX25519Identity()
	if err != nil {
		return "", "", fmt.Errorf("generate identity: %w", err)
	}
	pub := id.Recipient().String()

	// Write file in the standard format with headers
	f, err := os.OpenFile(outPath, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o600)
	if err != nil {
		return "", "", fmt.Errorf("write identity: %w", err)
	}
	defer f.Close()

	created := time.Now().Format(time.RFC3339)
	header := fmt.Sprintf("# created: %s\n# public key: %s\n", created, pub)
	if _, err := f.WriteString(header); err != nil {
		return "", "", err
	}
	if _, err := f.WriteString(id.String() + "\n"); err != nil {
		return "", "", err
	}

	return pub, outPath, nil
}

// EncryptFile encrypts `inputPath` into `outputPath` using all recipients listed in recipientsPath.
func EncryptFile(inputPath, outputPath, recipientsPath string) error {
	recipients, err := readRecipients(recipientsPath)
	if err != nil {
		return fmt.Errorf("read recipients: %w", err)
	}

	outFile, err := os.Create(outputPath)
	if err != nil {
		return fmt.Errorf("create output: %w", err)
	}
	defer outFile.Close()

	w, err := age.Encrypt(outFile, recipients...)
	if err != nil {
		return fmt.Errorf("age encrypt init: %w", err)
	}
	defer w.Close()

	inFile, err := os.Open(inputPath)
	if err != nil {
		return fmt.Errorf("open input: %w", err)
	}
	defer inFile.Close()

	if _, err := io.Copy(w, inFile); err != nil {
		return fmt.Errorf("encrypt copy: %w", err)
	}

	// Ensure writer closes cleanly
	if err := w.Close(); err != nil {
		return fmt.Errorf("finalize encryption: %w", err)
	}
	return nil
}

// DecryptFile decrypts `inputPath` into `outputPath` using AGE_IDENTITIES_FILE or explicit idPath.
func DecryptFile(inputPath, outputPath, idPath string) error {
	identities, err := readIdentities(idPath)
	if err != nil {
		return fmt.Errorf("read identities: %w", err)
	}

	inFile, err := os.Open(inputPath)
	if err != nil {
		return fmt.Errorf("open input: %w", err)
	}
	defer inFile.Close()

	outFile, err := os.Create(outputPath)
	if err != nil {
		return fmt.Errorf("create output: %w", err)
	}
	defer outFile.Close()

	r, err := age.Decrypt(inFile, identities...)
	if err != nil {
		return fmt.Errorf("age decrypt init: %w", err)
	}
	if _, err := io.Copy(outFile, r); err != nil {
		return fmt.Errorf("decrypt copy: %w", err)
	}
	return nil
}

// ExportRecipients reads an identity file and returns recipients (one per line).
// It supports:
//   - "# public key: age1..." header lines (as produced by age-keygen and our keygen)
//   - Raw "AGE-SECRET-KEY-1..." lines parsed via age.ParseX25519Identity
func ExportRecipients(inPath, outPath string) (string, error) {
	if inPath == "" {
		inPath = DefaultIdentityPath()
	}
	b, err := os.ReadFile(inPath)
	if err != nil {
		return "", fmt.Errorf("open identity: %w", err)
	}

	var recips []string
	seen := map[string]struct{}{}

	// 1) Parse header lines
	sc := bufio.NewScanner(strings.NewReader(string(b)))
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if strings.HasPrefix(line, "# public key: ") {
			key := strings.TrimSpace(strings.TrimPrefix(line, "# public key: "))
			if key != "" {
				if _, ok := seen[key]; !ok {
					seen[key] = struct{}{}
					recips = append(recips, key)
				}
			}
		}
	}
	if err := sc.Err(); err != nil {
		return "", err
	}

	// 2) Fallback: parse any secret key lines
	if len(recips) == 0 {
		re := regexp.MustCompile(`\bAGE-SECRET-KEY-1[0-9A-Z]+[A-Z0-9\-]*`)
		matches := re.FindAllString(string(b), -1)
		for _, sk := range matches {
			if id, err := age.ParseX25519Identity(strings.TrimSpace(sk)); err == nil {
				r := id.Recipient().String()
				if _, ok := seen[r]; !ok {
					seen[r] = struct{}{}
					recips = append(recips, r)
				}
			}
		}
	}

	if len(recips) == 0 {
		return "", fmt.Errorf("no recipients found in identity: %s", inPath)
	}

	out := strings.Join(recips, "\n") + "\n"
	if outPath == "" {
		return out, nil
	}
	if err := os.MkdirAll(filepath.Dir(outPath), 0o700); err != nil {
		return "", err
	}
	if err := os.WriteFile(outPath, []byte(out), 0o600); err != nil {
		return "", err
	}
	return outPath, nil
}

// ---- helpers ----

func readRecipients(path string) ([]age.Recipient, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()

	var recips []age.Recipient
	scanner := bufio.NewScanner(f)
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		r, err := age.ParseX25519Recipient(line)
		if err != nil {
			return nil, fmt.Errorf("invalid recipient %q: %w", line, err)
		}
		recips = append(recips, r)
	}
	if err := scanner.Err(); err != nil {
		return nil, err
	}
	if len(recips) == 0 {
		return nil, fmt.Errorf("no valid recipients found in %s", path)
	}
	return recips, nil
}

func readIdentities(idPath string) ([]age.Identity, error) {
	if idPath == "" {
		if env := os.Getenv("AGE_IDENTITIES_FILE"); env != "" {
			idPath = env
		}
	}
	if idPath == "" {
		idPath = DefaultIdentityPath()
	}

	f, err := os.Open(idPath)
	if err != nil {
		return nil, err
	}
	defer f.Close()

	ids, err := age.ParseIdentities(f)
	if err != nil {
		return nil, fmt.Errorf("parse identities: %w", err)
	}
	if len(ids) == 0 {
		return nil, fmt.Errorf("no identities found in %s", idPath)
	}
	return ids, nil
}
