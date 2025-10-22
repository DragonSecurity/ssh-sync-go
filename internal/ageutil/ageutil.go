package ageutil

import (
	"fmt"
	"io"
	"os"
	"strings"

	"filippo.io/age"
)

func EncryptFile(inPath, outPath string, recipients []string) error {
	in, err := os.Open(inPath)
	if err != nil {
		return err
	}
	defer in.Close()

	out, err := os.OpenFile(outPath, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o600)
	if err != nil {
		return err
	}
	defer out.Close()

	var recips []age.Recipient
	for _, r := range recipients {
		rr, err := age.ParseX25519Recipient(r)
		if err != nil {
			return fmt.Errorf("bad recipient %q: %w", r, err)
		}
		recips = append(recips, rr)
	}
	w, err := age.Encrypt(out, recips...)
	if err != nil {
		return err
	}
	if _, err := io.Copy(w, in); err != nil {
		return err
	}
	return w.Close()
}

func DecryptFile(inPath, outPath, identityPath string) error {
	in, err := os.Open(inPath)
	if err != nil {
		return err
	}
	defer in.Close()

	idb, err := os.ReadFile(identityPath)
	if err != nil {
		return err
	}
	secret, err := extractSecret(string(idb))
	if err != nil {
		return fmt.Errorf("parse identity: %w", err)
	}

	ident, err := age.ParseX25519Identity(secret)
	if err != nil {
		return fmt.Errorf("parse identity: %w", err)
	}

	r, err := age.Decrypt(in, ident)
	if err != nil {
		return err
	}

	out, err := os.OpenFile(outPath, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o600)
	if err != nil {
		return err
	}
	defer out.Close()
	_, err = io.Copy(out, r)
	return err
}

func extractSecret(s string) (string, error) {
	for _, line := range strings.Split(s, "\n") {
		line = strings.TrimSpace(line)
		if strings.HasPrefix(line, "AGE-SECRET-KEY-") {
			return line, nil
		}
	}
	return "", fmt.Errorf("no AGE-SECRET-KEY line found in identity")
}
