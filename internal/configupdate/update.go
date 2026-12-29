package configupdate

import (
 "archive/zip"
 "bytes"
 "context"
 "crypto/sha256"
 "encoding/hex"
 "encoding/json"
 "errors"
 "fmt"
 "io"
 "net/http"
 "os"
 "path"
 "path/filepath"
 "regexp"
 "strings"
 "time"

 "github.com/mcqwyhud/unified-service-tool/internal/providerconfig"
)

const repo = "mcqwyhud/unified-service-tool"
const maxArchive = int64(128 << 20)
const maxExpanded = int64(256 << 20)

var configVersionPattern = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]{0,63}$`)

// Update synchronizes official provider directories from the independently published config release.
func Update(ctx context.Context, configDir string) (string, []string, error) {
 configDir = strings.TrimSpace(configDir)
 if configDir == "" { return "", nil, errors.New("provider configuration directory is required") }
 target := filepath.Join(configDir, "providers")
 if err := os.MkdirAll(target, 0700); err != nil { return "", nil, err }

 work, err := os.MkdirTemp(filepath.Dir(target), ".ust-config-update-*")
 if err != nil { return "", nil, err }
 defer os.RemoveAll(work)

 client := &http.Client{Timeout: 2 * time.Minute}
 version, err := fetchConfigVersion(ctx, client)
 if err != nil { return "", nil, err }
 tag := "config-v" + version

 releaseURL := "https://api.github.com/repos/" + repo + "/releases/tags/" + tag
 releaseBody, err := getURL(ctx, client, releaseURL, "application/vnd.github+json", 1<<20)
 if err != nil { return "", nil, fmt.Errorf("query official config release %s: %w", tag, err) }
 var release struct {
  Tag string `json:"tag_name"`
  Draft bool `json:"draft"`
  Prerelease bool `json:"prerelease"`
  Assets []struct {
   Name string `json:"name"`
   URL string `json:"browser_download_url"`
  } `json:"assets"`
 }
 if err = json.Unmarshal(releaseBody, &release); err != nil { return "", nil, err }
 if release.Tag != tag || release.Draft || !release.Prerelease {
  return "", nil, fmt.Errorf("config release %s is missing, draft, or not marked as a prerelease", tag)
 }

 archiveName := "ust-config-" + version + ".zip"
 checksumName := archiveName + ".sha256"
 var archiveURL, checksumURL string
 for _, asset := range release.Assets {
  switch asset.Name {
  case archiveName: archiveURL = asset.URL
  case checksumName: checksumURL = asset.URL
  }
 }
 if archiveURL == "" || checksumURL == "" { return "", nil, fmt.Errorf("config release %s is missing %s or %s", tag, archiveName, checksumName) }

 archive, err := getURL(ctx, client, archiveURL, "application/octet-stream", maxArchive)
 if err != nil { return "", nil, fmt.Errorf("download official provider configuration: %w", err) }
 checksum, err := getURL(ctx, client, checksumURL, "application/octet-stream", 4096)
 if err != nil { return "", nil, fmt.Errorf("download provider configuration checksum: %w", err) }
 expected := strings.Fields(string(checksum))
 actual := sha256.Sum256(archive)
 if len(expected) == 0 || len(expected[0]) != 64 {
  return "", nil, errors.New("official provider configuration checksum is invalid")
 }
 decoded, err := hex.DecodeString(expected[0])
 if err != nil || !bytes.Equal(decoded, actual[:]) {
  return "", nil, errors.New("official provider configuration SHA-256 mismatch")
 }

 zr, err := zip.NewReader(bytes.NewReader(archive), int64(len(archive)))
 if err != nil { return "", nil, err }
 if len(zr.File) > 20000 { return "", nil, errors.New("release archive contains too many entries") }
 sourceConfig := filepath.Join(work, "config")
 sourceProviders := filepath.Join(sourceConfig, "providers")
 if err = os.MkdirAll(sourceProviders, 0700); err != nil { return "", nil, err }
 var expanded int64
 for _, f := range zr.File {
  rel, include, e := providerArchivePath(f.Name, f.FileInfo().IsDir())
  if e != nil { return "", nil, e }
  if !include { continue }
  if f.Mode()&os.ModeSymlink != 0 { return "", nil, fmt.Errorf("archive symlink not allowed: %s", f.Name) }
  dst := filepath.Join(sourceProviders, filepath.FromSlash(rel))
  if f.FileInfo().IsDir() {
   if err = os.MkdirAll(dst, 0700); err != nil { return "", nil, err }
   continue
  }
  ext := strings.ToLower(filepath.Ext(rel))
  if ext != ".yaml" && ext != ".json" && ext != ".md" { continue }
  if err = os.MkdirAll(filepath.Dir(dst), 0700); err != nil { return "", nil, err }
  in, e := f.Open()
  if e != nil { return "", nil, e }
  out, e := os.OpenFile(dst, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
  if e != nil { in.Close(); return "", nil, e }
  n, ce := io.Copy(out, io.LimitReader(in, maxExpanded-expanded+1))
  ie := in.Close()
  oe := out.Close()
  if ce != nil { return "", nil, ce }
  if ie != nil { return "", nil, ie }
  if oe != nil { return "", nil, oe }
  expanded += n
  if expanded > maxExpanded { return "", nil, errors.New("expanded configuration exceeds 256 MiB") }
 }
 configs, err := providerconfig.LoadDirectory(sourceConfig)
 if err != nil { return "", nil, fmt.Errorf("official configuration validation failed: %w", err) }
 if len(configs) == 0 { return "", nil, errors.New("release contains no provider configurations") }
 names := make([]string, 0, len(configs))
 for _, c := range configs { names = append(names, c.Provider.ID) }
 if err = syncDirectories(sourceProviders, target); err != nil { return "", nil, err }
 return tag, names, nil
}

func fetchConfigVersion(ctx context.Context, client *http.Client) (string, error) {
 body, err := getURL(ctx, client, "https://raw.githubusercontent.com/"+repo+"/main/CONFIG_VERSION", "text/plain", 256)
 if err != nil { return "", fmt.Errorf("read official config version: %w", err) }
 version := strings.TrimSpace(string(body))
 if !configVersionPattern.MatchString(version) { return "", fmt.Errorf("invalid official config version %q", version) }
 return version, nil
}

func getURL(ctx context.Context, client *http.Client, address, accept string, limit int64) ([]byte, error) {
 req, err := http.NewRequestWithContext(ctx, http.MethodGet, address, nil)
 if err != nil { return nil, err }
 req.Header.Set("Accept", accept)
 req.Header.Set("X-GitHub-Api-Version", "2022-11-28")
 resp, err := client.Do(req)
 if err != nil { return nil, err }
 defer resp.Body.Close()
 if resp.StatusCode != http.StatusOK { return nil, fmt.Errorf("HTTP %d", resp.StatusCode) }
 data, err := io.ReadAll(io.LimitReader(resp.Body, limit+1))
 if err != nil { return nil, err }
 if int64(len(data)) > limit { return nil, fmt.Errorf("response exceeds %d bytes", limit) }
 if len(data) == 0 { return nil, errors.New("empty response") }
 return data, nil
}

// providerArchivePath returns a path relative to config/providers in a ZIP archive.
func providerArchivePath(archiveName string, isDir bool) (string, bool, error) {
 parts := strings.Split(strings.TrimPrefix(archiveName, "./"), "/")
 at := -1
 // Config releases contain providers/ directly; source ZIPs from older program releases
 // contain <repository-root>/config/providers/. Accept both layouts.
 for i := 0; i < len(parts); i++ {
  if parts[i] == "providers" && (i == 0 || parts[i-1] == "config") { at = i+1; break }
 }
 if at < 0 || at >= len(parts) { return "", false, nil }
 name := parts[at]
 if name == "" && isDir && at == len(parts)-1 { return "", false, nil }
 if name == "" || name == "." || name == ".." || strings.ContainsAny(name, "\\:") {
  return "", false, fmt.Errorf("unsafe provider directory %q", name)
 }
 rel := path.Join(parts[at:]...)
 if rel == "." || path.IsAbs(rel) || strings.HasPrefix(rel, "../") {
  return "", false, fmt.Errorf("unsafe archive path %q", archiveName)
 }
 return rel, true, nil
}

type swap struct { name, target, stage, backup string; had, installed bool }

func syncDirectories(source, target string) error {
 entries, err := os.ReadDir(source)
 if err != nil { return err }
 swaps := make([]swap, 0, len(entries))
 defer func() { for _, s := range swaps { _ = os.RemoveAll(s.stage) } }()
 for _, e := range entries {
  if !e.IsDir() { continue }
  name := e.Name()
  if name == "." || name == ".." || strings.ContainsAny(name, "/\\:") { return fmt.Errorf("invalid provider directory %q", name) }
  stage, err := os.MkdirTemp(target, ".ust-stage-*")
  if err != nil { return err }
  if err = os.Remove(stage); err != nil { return err }
  if err = copyTree(filepath.Join(source, name), stage); err != nil { _ = os.RemoveAll(stage); return fmt.Errorf("stage provider %s: %w", name, err) }
  swaps = append(swaps, swap{name: name, target: filepath.Join(target, name), stage: stage, backup: stage + ".backup"})
 }
 if len(swaps) == 0 { return errors.New("no official provider directories found") }
 rollback := func() {
  for i := len(swaps)-1; i >= 0; i-- {
   s := &swaps[i]
   if s.installed { _ = os.RemoveAll(s.target) }
   if s.had { _ = os.Rename(s.backup, s.target) }
  }
 }
 for i := range swaps {
  s := &swaps[i]
  if _, e := os.Stat(s.target); e == nil {
   if e = os.Rename(s.target, s.backup); e != nil { rollback(); return e }
   s.had = true
  } else if !os.IsNotExist(e) { rollback(); return e }
  if e := os.Rename(s.stage, s.target); e != nil {
   if s.had { _ = os.Rename(s.backup, s.target); s.had = false }
   rollback()
   return fmt.Errorf("replace provider %s: %w", s.name, e)
  }
  s.installed = true
 }
 for _, s := range swaps {
  if s.had {
   if err = os.RemoveAll(s.backup); err != nil { return fmt.Errorf("updated configuration but failed to remove backup for %s: %w", s.name, err) }
  }
 }
 return nil
}

func copyTree(src, dst string) error {
 return filepath.WalkDir(src, func(p string, d os.DirEntry, e error) error {
  if e != nil { return e }
  rel, e := filepath.Rel(src, p)
  if e != nil { return e }
  to := dst
  if rel != "." { to = filepath.Join(dst, rel) }
  info, e := d.Info()
  if e != nil { return e }
  if info.Mode()&os.ModeSymlink != 0 { return fmt.Errorf("symlink not allowed: %s", p) }
  if d.IsDir() { return os.MkdirAll(to, 0700) }
  if !info.Mode().IsRegular() { return fmt.Errorf("non-regular file: %s", p) }
  if e = os.MkdirAll(filepath.Dir(to), 0700); e != nil { return e }
  in, e := os.Open(p)
  if e != nil { return e }
  out, e := os.OpenFile(to, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
  if e != nil { in.Close(); return e }
  _, ce := io.Copy(out, in)
  ie := in.Close()
  oe := out.Close()
  if ce != nil { return ce }
  if ie != nil { return ie }
  return oe
 })
}
