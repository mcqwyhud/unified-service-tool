package providerconfig

import (
    "errors"
    "os"
    "path/filepath"
    "strings"
    "sync"

    "gopkg.in/yaml.v3"
)

// Field labels are display metadata only, separate from credentials.yaml.
var labelMu sync.Mutex
type labelStore map[string]map[string]map[string]string

func CredentialLabels(dir, provider, profile string) (map[string]string, error) {
    if _, _, err := CredentialRequirements(dir, provider, profile); err != nil { return nil, err }
    labelMu.Lock()
    defer labelMu.Unlock()
    all, err := readLabels(dir)
    if err != nil { return nil, err }
    if labels := all[provider][profile]; labels != nil { return labels, nil }
    return map[string]string{}, nil
}

func SaveCredentialLabels(dir, provider, profile string, labels map[string]string) error {
    if _, _, err := CredentialRequirements(dir, provider, profile); err != nil { return err }
    if labels == nil || len(labels) > 100 { return errors.New("invalid field labels") }
    clean := map[string]string{}
    for key, label := range labels {
        key, label = strings.TrimSpace(key), strings.TrimSpace(label)
        if key == "" || len(key) > 128 || len(label) > 240 { return errors.New("invalid field label") }
        if label != "" { clean[key] = label }
    }
    labelMu.Lock()
    defer labelMu.Unlock()
    all, err := readLabels(dir)
    if err != nil { return err }
    if all[provider] == nil { all[provider] = map[string]map[string]string{} }
    all[provider][profile] = clean
    data, err := yaml.Marshal(all)
    if err != nil || len(data) > MaxConfigBytes { return errors.New("field labels could not be serialized") }
    if err := os.MkdirAll(dir, 0700); err != nil { return err }
    tmp, err := os.CreateTemp(dir, ".field-labels-*.yaml")
    if err != nil { return err }
    name := tmp.Name()
    defer os.Remove(name)
    if _, err = tmp.Write(data); err != nil { tmp.Close(); return err }
    if err = tmp.Close(); err != nil { return err }
    return replaceCredentialFile(name, filepath.Join(dir, "credential-labels.yaml"))
}

func readLabels(dir string) (labelStore, error) {
    path := filepath.Join(dir, "credential-labels.yaml")
    info, err := os.Lstat(path)
    if os.IsNotExist(err) { return labelStore{}, nil }
    if err != nil { return nil, err }
    if !info.Mode().IsRegular() || info.Size() > MaxConfigBytes { return nil, errors.New("invalid field labels file") }
    data, err := os.ReadFile(path)
    if err != nil { return nil, err }
    all := labelStore{}
    if err := yaml.Unmarshal(data, &all); err != nil { return nil, errors.New("invalid field labels file") }
    if all == nil { all = labelStore{} }
    return all, nil
}
