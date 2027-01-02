package config

import (
	"bufio"
	"bytes"
	_ "embed"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"
)

//go:embed templates/default.yaml
var defaultTemplate string

// TemplateFor returns the default configuration template for the target directory.
// Binary releases place config.yaml inside conf/, so relative paths go one level up;
// a legacy root config.yaml keeps the original relative paths. Docker uses absolute paths.
func TemplateFor(dir, workDir, kind string) ([]byte, error) {
	if kind == "" {
		kind = os.Getenv("APPBOX_CONFIG_TEMPLATE")
	}
	out := defaultTemplate
	switch strings.ToLower(strings.TrimSpace(kind)) {
	case "docker":
		out = strings.NewReplacer(`dataDir: "../data"`, `dataDir: "/data"`, `webDir: "../web/dist"`, `webDir: "/app/web/dist"`).Replace(out)
	case "", "binary":
		cleanDir, err := filepath.Abs(dir)
		if err != nil {
			return nil, err
		}
		cleanWork, err := filepath.Abs(workDir)
		if err != nil {
			return nil, err
		}
		if filepath.Clean(cleanDir) == filepath.Clean(cleanWork) {
			out = strings.ReplaceAll(out, `dataDir: "../data"`, `dataDir: "data"`)
			out = strings.ReplaceAll(out, `webDir: "../web/dist"`, `webDir: "web/dist"`)
		}
	default:
		return nil, fmt.Errorf("unknown config template: %s", kind)
	}
	return []byte(out), nil
}

// Prepare ensures the configuration directory, the version template and (when
// needed) a first-time config.yaml exist before starting the service.
// An existing config.yaml is never overwritten; an invalid config aborts startup.
func Prepare(opts Options) (Config, error) {
	lookup, workDir, err := contextOf(opts)
	if err != nil {
		return Config{}, err
	}
	sel, err := resolve(opts, lookup, workDir)
	if err != nil {
		return Config{}, err
	}
	dir := sel.dir
	if dir == "" || sel.legacyRoot {
		dir = filepath.Join(workDir, DefaultConfDir)
	}
	if err := os.MkdirAll(dir, 0700); err != nil {
		return Config{}, fmt.Errorf("config directory %s: %w", dir, err)
	}
	kind := opts.Template
	if kind == "" {
		kind = lookupString(lookup, "APPBOX_CONFIG_TEMPLATE")
	}
	template, err := TemplateFor(dir, workDir, kind)
	if err != nil {
		return Config{}, err
	}
	if err := updateExample(dir, template); err != nil {
		return Config{}, err
	}
	if !sel.explicit && !sel.legacyRoot && sel.file != "" {
		if _, err := os.Stat(sel.file); errors.Is(err, os.ErrNotExist) {
			if err := createExclusive(sel.file, template); err != nil && !errors.Is(err, os.ErrExist) {
				return Config{}, fmt.Errorf("create config file %s: %w", sel.file, err)
			}
		} else if err != nil {
			return Config{}, fmt.Errorf("config file %s: %w", sel.file, err)
		}
	}
	return loadSelection(sel, opts, lookup, workDir)
}

func updateExample(dir string, template []byte) error {
	path := filepath.Join(dir, ExampleFileName)
	if existing, err := os.ReadFile(path); err == nil {
		if bytes.Equal(existing, template) {
			return nil
		}
	} else if !errors.Is(err, os.ErrNotExist) {
		return fmt.Errorf("template %s: %w", path, err)
	}
	if err := writeAtomic(path, template); err != nil {
		return fmt.Errorf("template %s: %w", path, err)
	}
	return nil
}

func createExclusive(path string, data []byte) error {
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
	if err != nil {
		return err
	}
	_, writeErr := f.Write(data)
	syncErr := f.Sync()
	closeErr := f.Close()
	if writeErr != nil {
		return writeErr
	}
	if syncErr != nil {
		return syncErr
	}
	return closeErr
}

func writeAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	f, err := os.CreateTemp(dir, ".config-tmp-*")
	if err != nil {
		return err
	}
	name := f.Name()
	defer os.Remove(name)
	if err := f.Chmod(0600); err != nil {
		f.Close()
		return err
	}
	if _, err := f.Write(data); err != nil {
		f.Close()
		return err
	}
	if err := f.Sync(); err != nil {
		f.Close()
		return err
	}
	if err := f.Close(); err != nil {
		return err
	}
	return os.Rename(name, path)
}

// ResetConfig backs up the selected config file (timestamped, same directory),
// asks for interactive confirmation, then atomically replaces it with the
// current version's default template. It never touches database or app data.
func ResetConfig(opts Options, in io.Reader, out io.Writer) (string, error) {
	lookup, workDir, err := contextOf(opts)
	if err != nil {
		return "", err
	}
	sel, err := resolve(opts, lookup, workDir)
	if err != nil {
		return "", err
	}
	target := sel.file
	if target == "" {
		dir := sel.dir
		if dir == "" {
			dir = filepath.Join(workDir, DefaultConfDir)
		}
		target = filepath.Join(dir, ConfigFileName)
	}
	dir := filepath.Dir(target)
	kind := opts.Template
	if kind == "" {
		kind = lookupString(lookup, "APPBOX_CONFIG_TEMPLATE")
	}
	template, err := TemplateFor(dir, workDir, kind)
	if err != nil {
		return "", err
	}
	_, statErr := os.Stat(target)
	exists := statErr == nil
	if statErr != nil && !errors.Is(statErr, os.ErrNotExist) {
		return "", fmt.Errorf("config file %s: %w", target, statErr)
	}
	backup := ""
	if exists {
		backup, err = backupPath(target)
		if err != nil {
			return "", err
		}
	}
	fmt.Fprintf(out, "配置文件: %s\n", target)
	fmt.Fprintf(out, "将重置为当前版本默认模板；%s\n", map[bool]string{true: "现有文件将先备份到 " + backup, false: "当前没有配置文件，将直接生成"}[exists])
	fmt.Fprint(out, "确认继续？[y/N] ")
	answer, err := bufio.NewReader(in).ReadString('\n')
	if err != nil && !errors.Is(err, io.EOF) {
		return "", err
	}
	answer = strings.ToLower(strings.TrimSpace(answer))
	if answer != "y" && answer != "yes" {
		return "", errors.New("已取消，配置文件未修改")
	}
	if err := os.MkdirAll(dir, 0700); err != nil {
		return "", fmt.Errorf("config directory %s: %w", dir, err)
	}
	if exists {
		if err := copyExclusive(target, backup); err != nil {
			return "", fmt.Errorf("backup failed: %w", err)
		}
	}
	if err := writeAtomic(target, template); err != nil {
		return "", fmt.Errorf("write config file %s: %w", target, err)
	}
	if err := updateExample(dir, template); err != nil {
		return "", err
	}
	return backup, nil
}

func backupPath(target string) (string, error) {
	stamp := time.Now().Format("20060102-150405")
	for i := 0; i < 100; i++ {
		name := target + ".bak-" + stamp
		if i > 0 {
			name += fmt.Sprintf("-%d", i)
		}
		if _, err := os.Stat(name); errors.Is(err, os.ErrNotExist) {
			return name, nil
		}
	}
	return "", errors.New("cannot find an unused backup file name")
}

func copyExclusive(src, dst string) error {
	data, err := os.ReadFile(src)
	if err != nil {
		return err
	}
	return createExclusive(dst, data)
}

// Check performs a read-only validation of the selected configuration file and
// all environment overrides. It never writes files or starts the service.
func Check(opts Options) (Config, error) {
	cfg, err := Load(opts)
	if err != nil {
		return Config{}, err
	}
	if cfg.ConfigFile == "" {
		return Config{}, fmt.Errorf("config file not found (default %s)", filepath.Join(DefaultConfDir, ConfigFileName))
	}
	return cfg, nil
}

// Summary renders effective configuration for `config check`, never including
// MySQL DSN or other credentials.
func Summary(cfg Config) string {
	hosts := "(none)"
	if len(cfg.Server.AllowedHosts) > 0 {
		hosts = strings.Join(cfg.Server.AllowedHosts, ", ")
	}
	accelerator := "(none)"
	if cfg.Store.Accelerator != "" {
		accelerator = "(configured)"
	}
	dsn := "(none)"
	if cfg.Database.Driver == "mysql" {
		dsn = "(configured)"
	}
	source := cfg.ConfigFile
	if source == "" {
		source = "(none, environment defaults)"
	}
	return fmt.Sprintf("Config file: %s\n"+
		"Server address: %s\n"+
		"Allowed hosts: %s\n"+
		"Session hours: %d\n"+
		"Data dir: %s\n"+
		"Web dir: %s\n"+
		"Database driver: %s\n"+
		"SQLite path: %s\n"+
		"MySQL: %s\n"+
		"Package limits (upload/file/extract MiB): %d/%d/%d\n"+
		"Log level: %s\n"+
		"OpenAPI external: %t\n"+
		"OpenAPI gateway TLS: %t\n"+
		"Store catalog: %s\n"+
		"Store accelerator: %s\n"+
		"Configuration OK\n",
		source, cfg.Server.Address, hosts, cfg.Auth.SessionHours,
		cfg.Storage.DataDir, cfg.Storage.WebDir, cfg.Database.Driver,
		cfg.Database.SQLitePath, dsn,
		cfg.Limits.MaxUploadMiB, cfg.Limits.MaxFileMiB, cfg.Limits.MaxExtractMiB,
		cfg.Log.Level, cfg.OpenAPI.External, cfg.OpenAPI.GatewayTLS,
		cfg.Store.Catalog, accelerator)
}
