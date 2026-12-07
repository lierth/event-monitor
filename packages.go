package main

import (
	"archive/zip"
	"bytes"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"time"
)

const (
	maxZipFiles      = 256
	maxZipTotalBytes = 32 * 1024 * 1024
	maxReadmeBytes   = 16 * 1024
)

type manifestSchedule struct {
	Kind         string `json:"kind"`
	EverySeconds int64  `json:"every_seconds"`
	StartAt      string `json:"start_at,omitempty"`
}

type eventManifest struct {
	SchemaVersion   int               `json:"schema_version"`
	Name            string            `json:"name"`
	Description     string            `json:"description,omitempty"`
	Version         string            `json:"version,omitempty"`
	Entry           string            `json:"entry"`
	Runtime         string            `json:"runtime"`
	TimeoutSeconds  int64             `json:"timeout_seconds"`
	DefaultSchedule *manifestSchedule `json:"default_schedule,omitempty"`
}

// importSingleScriptFile writes a single script into its own event directory with a generated manifest.json.
func importSingleScriptFile(dataDir, fileName string, content []byte, defaultTimeout int64) (Event, error) {
	if len(content) == 0 {
		return Event{}, errors.New("脚本不能为空")
	}
	baseName := sanitizeFileName(filepath.Base(fileName))
	if baseName == "" || baseName == "." {
		baseName = "monitor"
	}
	name := strings.TrimSuffix(baseName, filepath.Ext(baseName))
	if name == "" {
		name = "未命名事件"
	}
	runtimeName := inferRuntime(baseName, content)
	if defaultTimeout <= 0 {
		defaultTimeout = 30
	}

	id := randomID()
	pkgDir := filepath.Join(dataDir, "events", id)
	if err := os.MkdirAll(pkgDir, 0o700); err != nil {
		return Event{}, err
	}
	scriptPath := filepath.Join(pkgDir, baseName)
	if err := os.WriteFile(scriptPath, content, 0o700); err != nil {
		_ = os.RemoveAll(pkgDir)
		return Event{}, err
	}
	manifest := eventManifest{
		SchemaVersion:  1,
		Name:           name,
		Entry:          baseName,
		Runtime:        runtimeName,
		TimeoutSeconds: defaultTimeout,
		DefaultSchedule: &manifestSchedule{
			Kind:         "interval",
			EverySeconds: 300,
		},
	}
	manifestBytes, _ := json.MarshalIndent(manifest, "", "  ")
	if err := os.WriteFile(filepath.Join(pkgDir, "manifest.json"), manifestBytes, 0o600); err != nil {
		_ = os.RemoveAll(pkgDir)
		return Event{}, err
	}

	return buildEventFromManifest(id, pkgDir, scriptPath, manifest, ""), nil
}

// importZipPackage safely unpacks an entire zip event package and validates manifest.json.
func importZipPackage(dataDir string, zipBytes []byte, defaultTimeout int64) (Event, error) {
	if len(zipBytes) == 0 {
		return Event{}, errors.New("事件包不能为空")
	}
	reader, err := zip.NewReader(bytes.NewReader(zipBytes), int64(len(zipBytes)))
	if err != nil {
		return Event{}, errors.New("无法打开 zip 事件包")
	}
	if len(reader.File) > maxZipFiles {
		return Event{}, errors.New("事件包包含文件过多")
	}

	// Find manifest.json and detect optional root directory prefix.
	manifestIdx := -1
	prefix := ""
	for i, f := range reader.File {
		clean := cleanZipPath(f.Name)
		if clean == "" || strings.HasPrefix(clean, "__MACOSX/") {
			continue
		}
		if filepath.Base(clean) == "manifest.json" {
			// Prefer the shallowest manifest.json.
			if manifestIdx == -1 || strings.Count(clean, "/") < strings.Count(cleanZipPath(reader.File[manifestIdx].Name), "/") {
				manifestIdx = i
				dir := filepath.Dir(clean)
				if dir != "." {
					prefix = dir + "/"
				} else {
					prefix = ""
				}
			}
		}
	}
	if manifestIdx == -1 {
		return Event{}, errors.New("事件包缺少 manifest.json")
	}

	id := randomID()
	pkgDir := filepath.Join(dataDir, "events", id)
	if err := os.MkdirAll(pkgDir, 0o700); err != nil {
		return Event{}, err
	}
	cleanup := true
	defer func() {
		if cleanup {
			_ = os.RemoveAll(pkgDir)
		}
	}()

	var totalWritten int64
	for _, f := range reader.File {
		clean := cleanZipPath(f.Name)
		if clean == "" || strings.HasPrefix(clean, "__MACOSX/") || filepath.Base(clean) == ".DS_Store" {
			continue
		}
		if prefix != "" {
			if !strings.HasPrefix(clean, prefix) {
				continue
			}
			clean = strings.TrimPrefix(clean, prefix)
		}
		if clean == "" || clean == "." {
			continue
		}
		dest, err := safeJoin(pkgDir, clean)
		if err != nil {
			return Event{}, errors.New("事件包包含非法路径")
		}
		if f.FileInfo().IsDir() {
			if err := os.MkdirAll(dest, 0o700); err != nil {
				return Event{}, err
			}
			continue
		}
		if f.Mode()&os.ModeSymlink != 0 {
			continue // ignore symlinks inside zip for safety
		}
		if err := os.MkdirAll(filepath.Dir(dest), 0o700); err != nil {
			return Event{}, err
		}
		rc, err := f.Open()
		if err != nil {
			return Event{}, err
		}
		remaining := maxZipTotalBytes - totalWritten + 1
		data, readErr := io.ReadAll(io.LimitReader(rc, remaining))
		_ = rc.Close()
		if readErr != nil {
			return Event{}, readErr
		}
		totalWritten += int64(len(data))
		if totalWritten > maxZipTotalBytes {
			return Event{}, errors.New("事件包解压后超过大小限制（32MB）")
		}
		perm := os.FileMode(0o600)
		if f.Mode()&0o111 != 0 {
			perm = 0o700
		}
		if err := os.WriteFile(dest, data, perm); err != nil {
			return Event{}, err
		}
	}

	event, err := loadAndValidatePackageDir(id, pkgDir, defaultTimeout)
	if err != nil {
		return Event{}, err
	}
	cleanup = false
	return event, nil
}

// importLocalDirectory copies a local directory into the app's managed event storage.
func importLocalDirectory(dataDir, srcDir string, defaultTimeout int64) (Event, error) {
	info, err := os.Stat(srcDir)
	if err != nil || !info.IsDir() {
		return Event{}, errors.New("请选择有效的事件包目录")
	}
	id := randomID()
	pkgDir := filepath.Join(dataDir, "events", id)
	if err := os.MkdirAll(pkgDir, 0o700); err != nil {
		return Event{}, err
	}
	cleanup := true
	defer func() {
		if cleanup {
			_ = os.RemoveAll(pkgDir)
		}
	}()

	var totalBytes int64
	var fileCount int
	err = filepath.WalkDir(srcDir, func(path string, d fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		rel, err := filepath.Rel(srcDir, path)
		if err != nil || rel == "." {
			return nil
		}
		base := filepath.Base(rel)
		if base == ".git" || base == "node_modules" || base == ".DS_Store" {
			if d.IsDir() {
				return filepath.SkipDir
			}
			return nil
		}
		if d.Type()&os.ModeSymlink != 0 {
			return nil
		}
		dest, err := safeJoin(pkgDir, rel)
		if err != nil {
			return err
		}
		if d.IsDir() {
			return os.MkdirAll(dest, 0o700)
		}
		fileCount++
		if fileCount > maxZipFiles {
			return errors.New("目录文件数量超过上限")
		}
		data, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		totalBytes += int64(len(data))
		if totalBytes > maxZipTotalBytes {
			return errors.New("目录体积超过上限（32MB）")
		}
		if err := os.MkdirAll(filepath.Dir(dest), 0o700); err != nil {
			return err
		}
		perm := os.FileMode(0o600)
		if fi, e := d.Info(); e == nil && fi.Mode()&0o111 != 0 {
			perm = 0o700
		}
		return os.WriteFile(dest, data, perm)
	})
	if err != nil {
		return Event{}, err
	}

	// If no manifest.json exists in directory, synthesize one if a monitor script is present.
	if _, err := os.Stat(filepath.Join(pkgDir, "manifest.json")); os.IsNotExist(err) {
		entry := findFallbackEntry(pkgDir)
		if entry == "" {
			return Event{}, errors.New("目录中缺少 manifest.json，也未找到入口脚本")
		}
		raw, _ := os.ReadFile(filepath.Join(pkgDir, entry))
		m := eventManifest{
			SchemaVersion:  1,
			Name:           filepath.Base(srcDir),
			Entry:          entry,
			Runtime:        inferRuntime(entry, raw),
			TimeoutSeconds: maxInt64(defaultTimeout, 30),
			DefaultSchedule: &manifestSchedule{
				Kind:         "interval",
				EverySeconds: 300,
			},
		}
		mb, _ := json.MarshalIndent(m, "", "  ")
		if err := os.WriteFile(filepath.Join(pkgDir, "manifest.json"), mb, 0o600); err != nil {
			return Event{}, err
		}
	}

	event, err := loadAndValidatePackageDir(id, pkgDir, defaultTimeout)
	if err != nil {
		return Event{}, err
	}
	cleanup = false
	return event, nil
}

// exportEventZip packages an event's directory into a clean zip without any secrets or app config.
func exportEventZip(event Event) (ExportResult, error) {
	pkgDir := event.PackageDir
	if pkgDir == "" && event.ScriptPath != "" {
		pkgDir = filepath.Dir(event.ScriptPath)
	}
	if pkgDir == "" {
		return ExportResult{}, errors.New("事件目录不存在")
	}
	if _, err := os.Stat(pkgDir); err != nil {
		return ExportResult{}, errors.New("无法访问事件目录")
	}
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	rootName := sanitizeFileName(event.Name)
	if rootName == "" {
		rootName = event.ID
	}

	err := filepath.WalkDir(pkgDir, func(path string, d fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		rel, err := filepath.Rel(pkgDir, path)
		if err != nil || rel == "." {
			return nil
		}
		base := filepath.Base(rel)
		if base == ".DS_Store" || d.IsDir() || d.Type()&os.ModeSymlink != 0 {
			return nil
		}
		info, err := d.Info()
		if err != nil {
			return err
		}
		hdr, err := zip.FileInfoHeader(info)
		if err != nil {
			return err
		}
		hdr.Name = filepath.ToSlash(filepath.Join(rootName, rel))
		hdr.Method = zip.Deflate
		w, err := zw.CreateHeader(hdr)
		if err != nil {
			return err
		}
		data, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		_, err = w.Write(data)
		return err
	})
	if err != nil {
		_ = zw.Close()
		return ExportResult{}, err
	}
	if err := zw.Close(); err != nil {
		return ExportResult{}, err
	}
	return ExportResult{
		FileName:      rootName + ".zip",
		ContentBase64: base64.StdEncoding.EncodeToString(buf.Bytes()),
	}, nil
}

func loadAndValidatePackageDir(id, pkgDir string, defaultTimeout int64) (Event, error) {
	manifestPath := filepath.Join(pkgDir, "manifest.json")
	raw, err := os.ReadFile(manifestPath)
	if err != nil {
		return Event{}, errors.New("事件包缺少 manifest.json")
	}
	var m eventManifest
	if err := json.Unmarshal(raw, &m); err != nil {
		return Event{}, errors.New("manifest.json 格式无效")
	}
	if strings.TrimSpace(m.Entry) == "" {
		return Event{}, errors.New("manifest.json 缺少 entry 字段")
	}
	if m.Runtime != "" && m.Runtime != "shell" && m.Runtime != "executable" {
		return Event{}, errors.New("manifest.json 的 runtime 必须是 shell 或 executable")
	}
	entryPath, err := safeJoin(pkgDir, m.Entry)
	if err != nil {
		return Event{}, errors.New("entry 路径超出事件包目录")
	}
	fi, err := os.Stat(entryPath)
	if err != nil || fi.IsDir() {
		return Event{}, fmt.Errorf("事件包找不到入口文件 %s", m.Entry)
	}
	if err := os.Chmod(entryPath, 0o700); err != nil {
		return Event{}, err
	}
	if m.Name == "" {
		m.Name = strings.TrimSuffix(filepath.Base(m.Entry), filepath.Ext(m.Entry))
	}
	if m.Runtime == "" {
		entryBytes, _ := os.ReadFile(entryPath)
		m.Runtime = inferRuntime(filepath.Base(m.Entry), entryBytes)
	}
	if m.TimeoutSeconds <= 0 {
		m.TimeoutSeconds = maxInt64(defaultTimeout, 30)
	}
	readme := readOptionalReadme(pkgDir)
	return buildEventFromManifest(id, pkgDir, entryPath, m, readme), nil
}

func buildEventFromManifest(id, pkgDir, scriptPath string, m eventManifest, readme string) Event {
	sched := Schedule{Kind: "interval", EverySeconds: 300}
	if m.DefaultSchedule != nil {
		if m.DefaultSchedule.Kind == "once" || m.DefaultSchedule.Kind == "interval" {
			sched.Kind = m.DefaultSchedule.Kind
		}
		if m.DefaultSchedule.EverySeconds >= 1 {
			sched.EverySeconds = m.DefaultSchedule.EverySeconds
		}
		sched.StartAt = m.DefaultSchedule.StartAt
	}
	return Event{
		ID:                    id,
		Name:                  m.Name,
		Description:           m.Description,
		Version:               m.Version,
		FileName:              filepath.Base(m.Entry),
		PackageDir:            pkgDir,
		ScriptPath:            scriptPath,
		Runtime:               m.Runtime,
		Status:                StatusPaused,
		Schedule:              sched,
		OnMatch:               "stop",
		OnError:               "continue",
		ErrorThreshold:        3,
		TimeoutSecond:         m.TimeoutSeconds,
		NotifyChannels:        []string{},
		NotifyPolicy:          "first_match",
		NotifyCooldownSeconds: 0,
		ConfigJSON:            "{}",
		Readme:                readme,
		CreatedAt:             time.Now(),
		LastStateJSON:         "{}",
		LastDataJSON:          "{}",
	}
}

func inferRuntime(fileName string, content []byte) string {
	ext := strings.ToLower(filepath.Ext(fileName))
	if ext == ".sh" || ext == ".command" {
		return "shell"
	}
	if bytes.HasPrefix(content, []byte("#!")) {
		firstLine, _, _ := bytes.Cut(content, []byte("\n"))
		if bytes.Contains(firstLine, []byte("/sh")) && !bytes.Contains(firstLine, []byte("bash")) {
			return "shell"
		}
		return "executable"
	}
	if ext == "" {
		return "shell"
	}
	return "executable"
}

func findFallbackEntry(pkgDir string) string {
	if _, err := os.Stat(filepath.Join(pkgDir, "monitor")); err == nil {
		return "monitor"
	}
	entries, err := os.ReadDir(pkgDir)
	if err != nil {
		return ""
	}
	for _, e := range entries {
		if e.IsDir() {
			continue
		}
		name := e.Name()
		lower := strings.ToLower(name)
		if lower == "readme.md" || lower == "manifest.json" || strings.HasPrefix(name, ".") {
			continue
		}
		return name
	}
	return ""
}

func readOptionalReadme(pkgDir string) string {
	for _, name := range []string{"README.md", "readme.md", "README.txt"} {
		b, err := os.ReadFile(filepath.Join(pkgDir, name))
		if err == nil {
			if len(b) > maxReadmeBytes {
				b = b[:maxReadmeBytes]
			}
			return string(b)
		}
	}
	return ""
}

func cleanZipPath(name string) string {
	name = strings.ReplaceAll(name, "\\", "/")
	name = strings.TrimLeft(name, "/")
	clean := filepath.ToSlash(filepath.Clean(name))
	if clean == "." || clean == ".." || strings.HasPrefix(clean, "../") {
		return ""
	}
	return clean
}

func safeJoin(root, rel string) (string, error) {
	full := filepath.Clean(filepath.Join(root, filepath.FromSlash(rel)))
	absRoot := filepath.Clean(root)
	if full != absRoot && !strings.HasPrefix(full, absRoot+string(os.PathSeparator)) {
		return "", errors.New("path escapes root")
	}
	return full, nil
}

func sanitizeFileName(name string) string {
	name = strings.TrimSpace(name)
	replacer := strings.NewReplacer("/", "_", "\\", "_", ":", "_", "\x00", "")
	return replacer.Replace(name)
}

func maxInt64(a, b int64) int64 {
	if a > b {
		return a
	}
	return b
}
