package store

import (
	"archive/zip"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/ct-jyjntc/clashnode/internal/model"
)

const maxBackupBytes = 64 << 20

func ExportBackup(paths Paths, destination string) error {
	if strings.TrimSpace(destination) == "" {
		return errors.New("备份路径为空")
	}
	if err := os.MkdirAll(filepath.Dir(destination), 0o755); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(filepath.Dir(destination), ".clashnode-backup-*")
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	defer os.Remove(tmpName)
	writer := zip.NewWriter(tmp)
	add := func(name, path string) error {
		data, err := os.ReadFile(path)
		if err != nil {
			if errors.Is(err, os.ErrNotExist) {
				return nil
			}
			return err
		}
		header := &zip.FileHeader{Name: name, Method: zip.Deflate}
		header.SetModTime(time.Now())
		dst, err := writer.CreateHeader(header)
		if err != nil {
			return err
		}
		_, err = dst.Write(data)
		return err
	}
	if err := add("settings.json", paths.Settings); err != nil {
		_ = writer.Close()
		_ = tmp.Close()
		return err
	}
	if err := add("profiles.json", paths.ProfilesJSON); err != nil {
		_ = writer.Close()
		_ = tmp.Close()
		return err
	}
	entries, err := os.ReadDir(paths.Profiles)
	if err != nil {
		_ = writer.Close()
		_ = tmp.Close()
		return err
	}
	for _, entry := range entries {
		if entry.IsDir() {
			continue
		}
		ext := strings.ToLower(filepath.Ext(entry.Name()))
		if ext != ".yaml" && ext != ".yml" {
			continue
		}
		if err := add("profiles/"+entry.Name(), filepath.Join(paths.Profiles, entry.Name())); err != nil {
			_ = writer.Close()
			_ = tmp.Close()
			return err
		}
	}
	if err := writer.Close(); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	_ = os.Remove(destination)
	return os.Rename(tmpName, destination)
}

func ImportBackup(paths Paths, source string) error {
	archive, err := zip.OpenReader(source)
	if err != nil {
		return fmt.Errorf("打开备份失败: %w", err)
	}
	defer archive.Close()
	tempDir, err := os.MkdirTemp(paths.Home, ".clashnode-import-*")
	if err != nil {
		return err
	}
	defer os.RemoveAll(tempDir)
	var total int64
	for _, file := range archive.File {
		name := strings.TrimPrefix(file.Name, "./")
		if name == "" || strings.HasPrefix(name, "/") || strings.Contains(name, "..") || strings.Contains(name, "\\") {
			return fmt.Errorf("备份包含非法路径: %s", file.Name)
		}
		if name != "settings.json" && name != "profiles.json" &&
			!(strings.HasPrefix(name, "profiles/") && (strings.HasSuffix(name, ".yaml") || strings.HasSuffix(name, ".yml"))) {
			continue
		}
		reader, err := file.Open()
		if err != nil {
			return err
		}
		data, err := io.ReadAll(io.LimitReader(reader, maxBackupBytes-total+1))
		_ = reader.Close()
		if err != nil {
			return err
		}
		total += int64(len(data))
		if total > maxBackupBytes {
			return errors.New("备份解压后超过 64 MB")
		}
		destination := filepath.Join(tempDir, filepath.FromSlash(name))
		if err := WriteFileAtomic(destination, data, 0o600); err != nil {
			return err
		}
	}
	settingsData, err := os.ReadFile(filepath.Join(tempDir, "settings.json"))
	if err != nil {
		return errors.New("备份缺少 settings.json")
	}
	var settings model.Settings
	if err := json.Unmarshal(settingsData, &settings); err != nil {
		return errors.New("备份中的 settings.json 无效")
	}
	profilesData, err := os.ReadFile(filepath.Join(tempDir, "profiles.json"))
	if err != nil {
		return errors.New("备份缺少 profiles.json")
	}
	var profiles model.ProfilesState
	if err := json.Unmarshal(profilesData, &profiles); err != nil {
		return errors.New("备份中的 profiles.json 无效")
	}
	foundCurrent := profiles.CurrentID == ""
	for _, profile := range profiles.Items {
		if !validProfileID(profile.ID) {
			return errors.New("备份包含无效的订阅 ID")
		}
		if profile.ID == profiles.CurrentID {
			foundCurrent = true
		}
		path := filepath.Join(tempDir, "profiles", profile.ID+".yaml")
		data, err := os.ReadFile(path)
		if err != nil {
			path = filepath.Join(tempDir, "profiles", profile.ID+".yml")
			data, err = os.ReadFile(path)
		}
		if err != nil {
			return fmt.Errorf("备份缺少订阅 %s 的配置", profile.Name)
		}
		if err := validateConfig(string(data)); err != nil {
			return fmt.Errorf("备份中的订阅 %s 无效: %w", profile.Name, err)
		}
	}
	if !foundCurrent {
		return errors.New("备份中的当前订阅不存在")
	}
	backupDir := filepath.Join(paths.Home, "backups", "import-"+time.Now().Format("20060102-150405"))
	if err := os.MkdirAll(backupDir, 0o700); err != nil {
		return err
	}
	for _, path := range []string{paths.Settings, paths.ProfilesJSON} {
		if err := copyBackupFile(path, filepath.Join(backupDir, filepath.Base(path))); err != nil && !errors.Is(err, os.ErrNotExist) {
			return err
		}
	}
	if entries, err := os.ReadDir(paths.Profiles); err == nil {
		mirror := filepath.Join(backupDir, "profiles")
		if err := os.MkdirAll(mirror, 0o700); err == nil {
			for _, entry := range entries {
				if !entry.IsDir() {
					_ = copyBackupFile(filepath.Join(paths.Profiles, entry.Name()), filepath.Join(mirror, entry.Name()))
				}
			}
		}
	}
	if err := WriteFileAtomic(paths.Settings, settingsData, 0o600); err != nil {
		return err
	}
	if err := WriteFileAtomic(paths.ProfilesJSON, profilesData, 0o600); err != nil {
		return err
	}
	for _, profile := range profiles.Items {
		sourcePath := filepath.Join(tempDir, "profiles", profile.ID+".yaml")
		data, err := os.ReadFile(sourcePath)
		if err != nil {
			sourcePath = filepath.Join(tempDir, "profiles", profile.ID+".yml")
			data, err = os.ReadFile(sourcePath)
		}
		if err != nil {
			return err
		}
		if err := WriteFileAtomic(paths.ProfileYAML(profile.ID), data, 0o600); err != nil {
			return err
		}
	}
	return nil
}

func copyBackupFile(source, destination string) error {
	data, err := os.ReadFile(source)
	if err != nil {
		return err
	}
	return WriteFileAtomic(destination, data, 0o600)
}
