package store

import (
	"errors"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
)

type Paths struct {
	Home         string
	Profiles     string
	Bin          string
	Config       string
	Settings     string
	ProfilesJSON string
	Secret       string
}

func ResolvePaths() (Paths, error) {
	home := os.Getenv("CLASHNODE_HOME")
	if home == "" {
		base, err := os.UserConfigDir()
		if err != nil {
			return Paths{}, err
		}
		home = filepath.Join(base, "clashnode")
	}
	paths := Paths{
		Home:         home,
		Profiles:     filepath.Join(home, "profiles"),
		Bin:          filepath.Join(home, "bin"),
		Config:       filepath.Join(home, "config.yaml"),
		Settings:     filepath.Join(home, "settings.json"),
		ProfilesJSON: filepath.Join(home, "profiles.json"),
		Secret:       filepath.Join(home, "secret.txt"),
	}
	for _, dir := range []string{paths.Home, paths.Profiles, paths.Bin, filepath.Join(home, "backups")} {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return Paths{}, err
		}
	}
	return paths, nil
}

func (p Paths) ProfileYAML(id string) string {
	if !validProfileID(id) {
		return ""
	}
	return filepath.Join(p.Profiles, id+".yaml")
}

var profileIDPattern = regexp.MustCompile(`^[a-f0-9]{8,32}$`)

func validProfileID(id string) bool {
	return profileIDPattern.MatchString(id)
}

func (p Paths) BinaryName() string {
	if runtime.GOOS == "windows" {
		return "mihomo.exe"
	}
	return "mihomo"
}

func (p Paths) Binary() string {
	return filepath.Join(p.Bin, p.BinaryName())
}

func WriteFileAtomic(path string, data []byte, perm os.FileMode) error {
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(dir, ".clashnode-*")
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	defer func() {
		_ = os.Remove(tmpName)
	}()
	if err := tmp.Chmod(perm); err != nil {
		_ = tmp.Close()
		return err
	}
	if _, err := tmp.Write(data); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Sync(); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	return os.Rename(tmpName, path)
}

func WriteJSONAtomic(path string, v any) error {
	data, err := marshalJSON(v)
	if err != nil {
		return err
	}
	return WriteFileAtomic(path, append(data, '\n'), 0o600)
}

func ReadJSON(path string, v any) error {
	data, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	if len(data) == 0 {
		return errors.New("empty json file")
	}
	return unmarshalJSON(data, v)
}
