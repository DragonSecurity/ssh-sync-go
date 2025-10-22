package selfupdate

import (
	"archive/tar"
	"compress/gzip"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"time"
)

// Config for where to fetch releases
type Config struct {
	Owner      string // e.g. "DragonSecurity"
	Repo       string // e.g. "ssh-sync-go"
	HTTPClient *http.Client
}

type Release struct {
	TagName string  `json:"tag_name"`
	Assets  []Asset `json:"assets"`
}

type Asset struct {
	Name               string `json:"name"`
	BrowserDownloadURL string `json:"browser_download_url"`
	Size               int64  `json:"size"`
}

// Find asset names we publish:
//   - linux:  ssh-sync_linux_<arch>.tar.gz  (+ .SHA256.txt)
//   - darwin: ssh-sync_darwin_<arch>.tar.gz (+ .SHA256.txt)
//   - win:    ssh-sync_windows_amd64.zip    (+ .SHA256.txt)
func assetNames(os, arch string) (archiveName, sumName string, isZip bool) {
	switch os {
	case "linux":
		return fmt.Sprintf("ssh-sync_linux_%s.tar.gz", arch),
			fmt.Sprintf("ssh-sync_linux_%s.SHA256.txt", arch), false
	case "darwin":
		return fmt.Sprintf("ssh-sync_darwin_%s.tar.gz", arch),
			fmt.Sprintf("ssh-sync_darwin_%s.SHA256.txt", arch), false
	case "windows":
		return "ssh-sync_windows_amd64.zip",
			"ssh-sync_windows_amd64.SHA256.txt", true
	default:
		return "", "", false
	}
}

func (c Config) http() *http.Client {
	if c.HTTPClient != nil {
		return c.HTTPClient
	}
	return &http.Client{Timeout: 30 * time.Second}
}

func (c Config) latestRelease() (*Release, error) {
	url := fmt.Sprintf("https://api.github.com/repos/%s/%s/releases/latest", c.Owner, c.Repo)
	req, _ := http.NewRequest("GET", url, nil)
	req.Header.Set("Accept", "application/vnd.github+json")
	resp, err := c.http().Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 300 {
		return nil, fmt.Errorf("github api: %s", resp.Status)
	}
	var r Release
	if err := json.NewDecoder(resp.Body).Decode(&r); err != nil {
		return nil, err
	}
	return &r, nil
}

func (c Config) releaseByTag(tag string) (*Release, error) {
	url := fmt.Sprintf("https://api.github.com/repos/%s/%s/releases/tags/%s", c.Owner, c.Repo, tag)
	req, _ := http.NewRequest("GET", url, nil)
	req.Header.Set("Accept", "application/vnd.github+json")
	resp, err := c.http().Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 300 {
		return nil, fmt.Errorf("github api: %s", resp.Status)
	}
	var r Release
	if err := json.NewDecoder(resp.Body).Decode(&r); err != nil {
		return nil, err
	}
	return &r, nil
}

func pickAssets(r *Release, os, arch string) (archiveURL, checksumURL string, isZip bool, err error) {
	archiveName, sumName, zip := assetNames(os, arch)
	if archiveName == "" {
		return "", "", false, fmt.Errorf("unsupported platform %s/%s", os, arch)
	}
	for _, a := range r.Assets {
		switch a.Name {
		case archiveName:
			archiveURL = a.BrowserDownloadURL
		case sumName:
			checksumURL = a.BrowserDownloadURL
		}
	}
	if archiveURL == "" || checksumURL == "" {
		return "", "", false, fmt.Errorf("release missing assets (%s, %s)", archiveName, sumName)
	}
	return archiveURL, checksumURL, zip, nil
}

func downloadTo(url, path string, hc *http.Client) error {
	req, _ := http.NewRequest("GET", url, nil)
	resp, err := hc.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 300 {
		return fmt.Errorf("download %s: %s", url, resp.Status)
	}
	f, err := os.Create(path)
	if err != nil {
		return err
	}
	defer f.Close()
	_, err = io.Copy(f, resp.Body)
	return err
}

func readSHA256FromFile(sumPath, fileBase string) (map[string]string, error) {
	// Handles both "hash  filename" formats and single-line outputs
	b, err := os.ReadFile(sumPath)
	if err != nil {
		return nil, err
	}
	lines := strings.Split(string(b), "\n")
	m := map[string]string{}
	for _, ln := range lines {
		ln = strings.TrimSpace(ln)
		if ln == "" {
			continue
		}
		fields := strings.Fields(ln)
		if len(fields) >= 2 {
			hash := fields[0]
			name := fields[len(fields)-1]
			m[name] = hash
		} else if len(fields) == 1 {
			// Single hash file; associate to fileBase if provided
			m[fileBase] = fields[0]
		}
	}
	return m, nil
}

func computeSHA256(path string) (string, error) {
	f, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer f.Close()
	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return "", err
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}

// InstallPath guesses a sensible destination. On Unix: prefer /usr/local/bin if writable, else ~/bin.
func InstallPath(binaryName string) (string, error) {
	if runtime.GOOS == "windows" {
		return "", errors.New("use the .zip content; updater doesn’t install on Windows")
	}
	dest := "/usr/local/bin/" + binaryName
	if err := canWriteDir(filepath.Dir(dest)); err == nil {
		return dest, nil
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	if err := os.MkdirAll(filepath.Join(home, "bin"), 0o755); err != nil {
		return "", err
	}
	return filepath.Join(home, "bin", binaryName), nil
}

func canWriteDir(dir string) error {
	test := filepath.Join(dir, ".ssh-sync-write-test")
	if err := os.WriteFile(test, []byte("ok"), 0o644); err != nil {
		return err
	}
	_ = os.Remove(test)
	return nil
}

func extractTarGzTo(destDir, tgzPath, wantBinaryName string) (string, error) {
	if err := os.MkdirAll(destDir, 0o755); err != nil {
		return "", err
	}
	f, err := os.Open(tgzPath)
	if err != nil {
		return "", err
	}
	defer f.Close()
	gzr, err := gzip.NewReader(f)
	if err != nil {
		return "", err
	}
	defer gzr.Close()
	tr := tar.NewReader(gzr)
	var binPath string
	for {
		hdr, err := tr.Next()
		if err == io.EOF {
			break
		}
		if err != nil {
			return "", err
		}
		name := filepath.Base(hdr.Name)
		if name != wantBinaryName {
			continue
		}
		binPath = filepath.Join(destDir, wantBinaryName)
		out, err := os.OpenFile(binPath, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o755)
		if err != nil {
			return "", err
		}
		if _, err := io.Copy(out, tr); err != nil {
			out.Close()
			return "", err
		}
		out.Close()
		break
	}
	if binPath == "" {
		return "", errors.New("binary not found in archive")
	}
	return binPath, nil
}

// Update downloads & installs the latest (or specific) version for this OS/arch.
// Returns (installedPath, newVersion, updated, error).
func (c Config) Update(currentVersion, toVersion string) (string, string, bool, error) {
	var rel *Release
	var err error
	if toVersion == "" || toVersion == "latest" {
		rel, err = c.latestRelease()
	} else {
		rel, err = c.releaseByTag("v" + strings.TrimPrefix(toVersion, "v"))
	}
	if err != nil {
		return "", "", false, err
	}
	// If already at this version, no-op
	targetVersion := strings.TrimPrefix(rel.TagName, "v")
	if currentVersion == targetVersion {
		return "", targetVersion, false, nil
	}

	arch := runtime.GOARCH
	// Normalise Go arch naming if needed (e.g., arm64 is fine)
	archiveURL, checksumURL, isZip, err := pickAssets(rel, runtime.GOOS, arch)
	if err != nil {
		return "", "", false, err
	}

	// Download files to temp
	tmpDir, err := os.MkdirTemp("", "ssh-sync-update-*")
	if err != nil {
		return "", "", false, err
	}
	defer os.RemoveAll(tmpDir)

	archivePath := filepath.Join(tmpDir, filepath.Base(archiveURL))
	sumPath := filepath.Join(tmpDir, filepath.Base(checksumURL))
	if err := downloadTo(archiveURL, archivePath, c.http()); err != nil {
		return "", "", false, err
	}
	if err := downloadTo(checksumURL, sumPath, c.http()); err != nil {
		return "", "", false, err
	}

	// Verify checksum
	sums, err := readSHA256FromFile(sumPath, filepath.Base(archivePath))
	if err != nil {
		return "", "", false, err
	}
	got, err := computeSHA256(archivePath)
	if err != nil {
		return "", "", false, err
	}
	want := sums[filepath.Base(archivePath)]
	if want == "" {
		// Some of your checksum files also include the raw binary hash; we only need the archive’s.
		return "", "", false, errors.New("checksum file missing entry for archive")
	}
	if !strings.EqualFold(got, want) {
		return "", "", false, fmt.Errorf("checksum mismatch: got %s want %s", got, want)
	}

	// Install (Windows: we don’t install; we just provide the zip)
	if runtime.GOOS == "windows" {
		// return path to zip for user to place, no update done
		return archivePath, targetVersion, false, nil
	}

	// Unix: extract binary from tar.gz and place into install path
	destPath, err := InstallPath("ssh-sync")
	if err != nil {
		return "", "", false, err
	}
	if isZip {
		return "", "", false, errors.New("unexpected zip for non-windows")
	}
	// Extract to a temp file then atomic rename
	tmpBin, err := extractTarGzTo(tmpDir, archivePath, "ssh-sync")
	if err != nil {
		return "", "", false, err
	}
	// Make backup & swap
	var backup string
	if fi, err := os.Stat(destPath); err == nil && fi.Mode().IsRegular() {
		backup = destPath + ".bak"
		_ = os.Rename(destPath, backup)
	}
	if err := os.Rename(tmpBin, destPath); err != nil {
		// try restore backup
		if backup != "" {
			_ = os.Rename(backup, destPath)
		}
		return "", "", false, err
	}
	// Ensure executable bit (just in case)
	_ = os.Chmod(destPath, 0o755)

	return destPath, targetVersion, true, nil
}
