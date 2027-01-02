package config

import (
	"errors"
	"fmt"
	"io"
	"net"
	"net/netip"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	mysqldriver "github.com/go-sql-driver/mysql"
	"gopkg.in/yaml.v3"
)

const (
	DefaultAddress       = "0.0.0.0:8300"
	DefaultDataDir       = "data"
	DefaultConfDir       = "conf"
	ConfigFileName       = "config.yaml"
	ExampleFileName      = "config.example.yaml"
	OfficialCatalog      = "https://sunappbox.github.io/store/catalog.json"
	DefaultMySQLHost     = "127.0.0.1"
	DefaultMySQLPort     = 3306
	DefaultSessionHours  = 168
	DefaultMaxUploadMiB  = 64
	DefaultMaxFileMiB    = 32
	DefaultMaxExtractMiB = 128
	DefaultLogLevel      = "info"
)

// MySQLConfig holds the structured MySQL connection settings.
type MySQLConfig struct {
	Host     string
	Port     int
	Username string
	Password string
	Database string
}

// Limits holds application package size limits in bytes.
type Limits struct {
	Upload int64
	File   int64
	Total  int64
}

// PackageLimits returns the effective package limits in bytes.
func (c Config) PackageLimits() Limits {
	const mib = 1 << 20
	return Limits{
		Upload: int64(c.Limits.MaxUploadMiB) * mib,
		File:   int64(c.Limits.MaxFileMiB) * mib,
		Total:  int64(c.Limits.MaxExtractMiB) * mib,
	}
}

type ServerConfig struct {
	Address        string
	AllowedHosts   []string
	TrustedProxies []string
	DockerBridge   bool // container mode admits private IP literals used by host port mappings
}
type AuthConfig struct {
	SessionHours int
}
type StorageConfig struct {
	DataDir string
	WebDir  string
}
type DatabaseConfig struct {
	Driver     string
	SQLitePath string
	MySQL      MySQLConfig
	MySQLDSN   string // resolved DSN built from MySQL
}
type LimitsConfig struct {
	MaxUploadMiB  int
	MaxFileMiB    int
	MaxExtractMiB int
}
type LogConfig struct {
	Level string
}
type OpenAPIConfig struct {
	External   bool
	GatewayTLS bool
}
type StoreConfig struct {
	Catalog     string
	Accelerator string
}

// Config is the resolved startup configuration shared by all server modules.
// Relative paths from YAML are resolved against the config file directory;
// relative paths from environment variables are resolved against the working directory.
type Config struct {
	Server     ServerConfig
	Auth       AuthConfig
	Storage    StorageConfig
	Database   DatabaseConfig
	Limits     LimitsConfig
	Log        LogConfig
	OpenAPI    OpenAPIConfig
	Store      StoreConfig
	ConfigFile string
	ConfigDir  string
}

type Options struct {
	// ConfigDir is the explicit -c / --config-dir directory (or APPBOX_CONFIG_DIR).
	ConfigDir string
	// ConfigPath is the legacy -config / APPBOX_CONFIG file path.
	ConfigPath string
	// WorkDir overrides the working directory used for environment-relative paths.
	WorkDir string
	// LookupEnv overrides os.LookupEnv for tests.
	LookupEnv func(string) (string, bool)
	// DisableDefaultFile skips the default ./conf/config.yaml probe (legacy compatibility helpers).
	DisableDefaultFile bool
	// Template selects the generated template ("binary" or "docker"); empty reads APPBOX_CONFIG_TEMPLATE.
	Template string
}

type selection struct {
	file        string // selected config.yaml path, empty when no config exists
	dir         string // directory used for templates (may be empty)
	explicit    bool   // config.yaml path was given explicitly by CLI or env
	dirExplicit bool   // config directory was given explicitly by CLI or env
	legacyRoot  bool   // root config.yaml picked up through legacy compatibility
}

type fileConfig struct {
	Server struct {
		Address        *string   `yaml:"address"`
		AllowedHosts   *[]string `yaml:"allowedHosts"`
		TrustedProxies []string  `yaml:"trustedProxies"`
	} `yaml:"server"`
	Auth struct {
		SessionHours *int `yaml:"sessionHours"`
	} `yaml:"auth"`
	Storage struct {
		DataDir *string `yaml:"dataDir"`
		WebDir  *string `yaml:"webDir"`
	} `yaml:"storage"`
	Database struct {
		Driver *string `yaml:"driver"`
		SQLite *struct {
			Path *string `yaml:"path"`
		} `yaml:"sqlite"`
		MySQL *struct {
			Host     *string `yaml:"host"`
			Port     *int    `yaml:"port"`
			Username *string `yaml:"username"`
			Password *string `yaml:"password"`
			Database *string `yaml:"database"`
		} `yaml:"mysql"`
	} `yaml:"database"`
	Limits struct {
		MaxUploadMiB  *int `yaml:"maxUploadMiB"`
		MaxFileMiB    *int `yaml:"maxFileMiB"`
		MaxExtractMiB *int `yaml:"maxExtractMiB"`
	} `yaml:"limits"`
	Log struct {
		Level *string `yaml:"level"`
	} `yaml:"log"`
	OpenAPI struct {
		External   *bool `yaml:"external"`
		GatewayTLS *bool `yaml:"gatewayTLS"`
	} `yaml:"openapi"`
	Store struct {
		Catalog     *string `yaml:"catalog"`
		Accelerator *string `yaml:"accelerator"`
	} `yaml:"store"`
}

// resolve selects the configuration file without writing anything to disk.
// Priority: explicit CLI directory/file > APPBOX_CONFIG_DIR / APPBOX_CONFIG >
// default ./conf/config.yaml, with legacy root config.yaml compatibility.
func resolve(opts Options, lookup func(string) (string, bool), workDir string) (selection, error) {
	if opts.ConfigDir != "" && opts.ConfigPath != "" {
		return selection{}, errors.New("cannot specify both --config-dir and -config")
	}
	dir, file := strings.TrimSpace(opts.ConfigDir), strings.TrimSpace(opts.ConfigPath)
	if dir == "" && file == "" {
		envDir := strings.TrimSpace(lookupString(lookup, "APPBOX_CONFIG_DIR"))
		envFile := strings.TrimSpace(lookupString(lookup, "APPBOX_CONFIG"))
		if envDir != "" && envFile != "" {
			return selection{}, errors.New("APPBOX_CONFIG_DIR and APPBOX_CONFIG cannot both be set")
		}
		dir, file = envDir, envFile
	}
	var sel selection
	if file != "" {
		path, err := resolvePath(workDir, file)
		if err != nil || path == "" {
			return selection{}, errors.New("config path is invalid")
		}
		sel.file, sel.dir, sel.explicit = path, filepath.Dir(path), true
		return sel, nil
	}
	if dir != "" {
		base, err := resolvePath(workDir, dir)
		if err != nil || base == "" {
			return selection{}, errors.New("config directory is invalid")
		}
		sel.dir, sel.dirExplicit = base, true
		sel.file = filepath.Join(base, ConfigFileName)
		return sel, nil
	}
	if opts.DisableDefaultFile {
		return selection{}, nil
	}
	confDir := filepath.Join(workDir, DefaultConfDir)
	defaultFile := filepath.Join(confDir, ConfigFileName)
	if _, err := os.Stat(defaultFile); err == nil {
		sel.dir, sel.file = confDir, defaultFile
		return sel, nil
	} else if !errors.Is(err, os.ErrNotExist) {
		return selection{}, fmt.Errorf("config file %s: %w", defaultFile, err)
	}
	legacyFile := filepath.Join(workDir, ConfigFileName)
	if _, err := os.Stat(legacyFile); err == nil {
		sel.dir, sel.file, sel.legacyRoot = workDir, legacyFile, true
		return sel, nil
	} else if !errors.Is(err, os.ErrNotExist) {
		return selection{}, fmt.Errorf("config file %s: %w", legacyFile, err)
	}
	sel.dir, sel.file = confDir, defaultFile
	return sel, nil
}

func lookupString(lookup func(string) (string, bool), key string) string {
	if v, ok := lookup(key); ok {
		return v
	}
	return ""
}

func contextOf(opts Options) (func(string) (string, bool), string, error) {
	lookup := opts.LookupEnv
	if lookup == nil {
		lookup = os.LookupEnv
	}
	workDir := opts.WorkDir
	if workDir == "" {
		var err error
		workDir, err = os.Getwd()
		if err != nil {
			return nil, "", fmt.Errorf("working directory: %w", err)
		}
	}
	workDir, err := filepath.Abs(workDir)
	if err != nil {
		return nil, "", fmt.Errorf("working directory: %w", err)
	}
	return lookup, workDir, nil
}

// Load resolves the configuration file and environment overrides into Config.
// It never writes files: an explicitly requested path that is missing or invalid
// always fails, while a missing default config.yaml keeps the legacy env-only startup.
func Load(opts Options) (Config, error) {
	lookup, workDir, err := contextOf(opts)
	if err != nil {
		return Config{}, err
	}
	sel, err := resolve(opts, lookup, workDir)
	if err != nil {
		return Config{}, err
	}
	return loadSelection(sel, opts, lookup, workDir)
}

func loadSelection(sel selection, opts Options, lookup func(string) (string, bool), workDir string) (Config, error) {
	cfg, err := defaults()
	if err != nil {
		return Config{}, err
	}
	kind := opts.Template
	if kind == "" {
		kind = lookupString(lookup, "APPBOX_CONFIG_TEMPLATE")
	}
	cfg.Server.DockerBridge = strings.EqualFold(strings.TrimSpace(kind), "docker")
	var file *fileConfig
	if sel.file != "" {
		data, err := os.ReadFile(sel.file)
		if err != nil {
			if errors.Is(err, os.ErrNotExist) && !sel.explicit && !sel.dirExplicit {
				// Missing default config.yaml: keep legacy startup.
			} else {
				return Config{}, fmt.Errorf("config file %s: %w", sel.file, err)
			}
		} else {
			file, err = parseFile(data)
			if err != nil {
				return Config{}, fmt.Errorf("config file %s: %w", sel.file, err)
			}
			cfg.ConfigFile = sel.file
			cfg.ConfigDir = filepath.Dir(sel.file)
		}
	}
	if file != nil {
		if err := applyFile(&cfg, file, filepath.Dir(cfg.ConfigFile)); err != nil {
			return Config{}, fmt.Errorf("config file %s: %w", cfg.ConfigFile, err)
		}
	}
	if err := applyEnv(&cfg, lookup, workDir); err != nil {
		return Config{}, err
	}
	if err := validate(&cfg); err != nil {
		return Config{}, err
	}
	return cfg, nil
}

func defaults() (Config, error) {
	var cfg Config
	if err := cfg.setAddress(DefaultAddress); err != nil {
		return Config{}, err
	}
	cfg.Storage.DataDir = DefaultDataDir
	cfg.Auth.SessionHours = DefaultSessionHours
	cfg.Database.Driver = "sqlite"
	cfg.Database.MySQL = MySQLConfig{Host: DefaultMySQLHost, Port: DefaultMySQLPort}
	cfg.Limits.MaxUploadMiB = DefaultMaxUploadMiB
	cfg.Limits.MaxFileMiB = DefaultMaxFileMiB
	cfg.Limits.MaxExtractMiB = DefaultMaxExtractMiB
	cfg.Log.Level = DefaultLogLevel
	cfg.Store.Catalog = OfficialCatalog
	return cfg, nil
}

func parseFile(data []byte) (*fileConfig, error) {
	if len(strings.TrimSpace(string(data))) == 0 {
		return nil, errors.New("empty YAML document")
	}
	dec := yaml.NewDecoder(strings.NewReader(string(data)))
	dec.KnownFields(true)
	var file fileConfig
	if err := dec.Decode(&file); err != nil {
		return nil, err
	}
	var extra any
	if err := dec.Decode(&extra); err != io.EOF {
		return nil, errors.New("unexpected extra YAML document")
	}
	return &file, nil
}

func applyFile(cfg *Config, f *fileConfig, base string) error {
	if f.Server.Address != nil {
		if err := cfg.setAddress(*f.Server.Address); err != nil {
			return err
		}
	}
	if f.Server.AllowedHosts != nil {
		hosts := make([]string, 0, len(*f.Server.AllowedHosts))
		for _, h := range *f.Server.AllowedHosts {
			parsed, err := parseAllowedHost(h)
			if err != nil {
				return fmt.Errorf("server.allowedHosts: %w", err)
			}
			hosts = append(hosts, parsed)
		}
		cfg.Server.AllowedHosts = hosts
	}
	cfg.Server.TrustedProxies = f.Server.TrustedProxies
	if f.Auth.SessionHours != nil {
		cfg.Auth.SessionHours = *f.Auth.SessionHours
	}
	if f.Storage.DataDir != nil {
		p, err := resolvePath(base, *f.Storage.DataDir)
		if err != nil || p == "" {
			return errors.New("storage.dataDir must be a non-empty path")
		}
		cfg.Storage.DataDir = p
	}
	if f.Storage.WebDir != nil {
		p, err := resolvePath(base, *f.Storage.WebDir)
		if err != nil {
			return errors.New("storage.webDir must be a valid path")
		}
		cfg.Storage.WebDir = p
	}
	if f.Database.Driver != nil {
		driver := strings.ToLower(strings.TrimSpace(*f.Database.Driver))
		if driver != "sqlite" && driver != "mysql" {
			return errors.New("database.driver must be sqlite or mysql")
		}
		cfg.Database.Driver = driver
	}
	if f.Database.SQLite != nil && f.Database.SQLite.Path != nil {
		p, err := resolvePath(base, *f.Database.SQLite.Path)
		if err != nil {
			return errors.New("database.sqlite.path must be a valid path")
		}
		cfg.Database.SQLitePath = p
	}
	if f.Database.MySQL != nil {
		m := f.Database.MySQL
		if m.Host != nil {
			cfg.Database.MySQL.Host = strings.TrimSpace(*m.Host)
		}
		if m.Port != nil {
			cfg.Database.MySQL.Port = *m.Port
		}
		if m.Username != nil {
			cfg.Database.MySQL.Username = strings.TrimSpace(*m.Username)
		}
		if m.Password != nil {
			cfg.Database.MySQL.Password = *m.Password
		}
		if m.Database != nil {
			cfg.Database.MySQL.Database = strings.TrimSpace(*m.Database)
		}
	}
	if f.Limits.MaxUploadMiB != nil {
		cfg.Limits.MaxUploadMiB = *f.Limits.MaxUploadMiB
	}
	if f.Limits.MaxFileMiB != nil {
		cfg.Limits.MaxFileMiB = *f.Limits.MaxFileMiB
	}
	if f.Limits.MaxExtractMiB != nil {
		cfg.Limits.MaxExtractMiB = *f.Limits.MaxExtractMiB
	}
	if f.Log.Level != nil {
		cfg.Log.Level = strings.ToLower(strings.TrimSpace(*f.Log.Level))
	}
	if f.OpenAPI.External != nil {
		cfg.OpenAPI.External = *f.OpenAPI.External
	}
	if f.OpenAPI.GatewayTLS != nil {
		cfg.OpenAPI.GatewayTLS = *f.OpenAPI.GatewayTLS
	}
	if f.Store.Catalog != nil {
		cfg.Store.Catalog = strings.TrimSpace(*f.Store.Catalog)
	}
	if f.Store.Accelerator != nil {
		cfg.Store.Accelerator = strings.TrimSpace(*f.Store.Accelerator)
	}
	return nil
}

func applyEnv(cfg *Config, lookup func(string) (string, bool), workDir string) error {
	if v, ok := lookup("APPBOX_ADDR"); ok {
		if err := cfg.setAddress(v); err != nil {
			return err
		}
	}
	if v, ok := lookup("APPBOX_ALLOWED_HOSTS"); ok {
		var hosts []string
		for _, raw := range strings.Split(v, ",") {
			entry := strings.TrimSpace(raw)
			if entry == "" {
				if strings.TrimSpace(v) == "" {
					continue
				}
				return errors.New("APPBOX_ALLOWED_HOSTS contains an empty entry")
			}
			parsed, err := parseAllowedHost(entry)
			if err != nil {
				return fmt.Errorf("APPBOX_ALLOWED_HOSTS: %w", err)
			}
			hosts = append(hosts, parsed)
		}
		cfg.Server.AllowedHosts = hosts
	}
	if v, ok := lookup("APPBOX_DATA"); ok {
		p, err := resolvePath(workDir, v)
		if err != nil {
			return errors.New("APPBOX_DATA must be a valid path")
		}
		cfg.Storage.DataDir = p
		if p == "" {
			cfg.Storage.DataDir = DefaultDataDir
		}
	}
	if v, ok := lookup("APPBOX_WEB_DIR"); ok {
		p, err := resolvePath(workDir, v)
		if err != nil {
			return errors.New("APPBOX_WEB_DIR must be a valid path")
		}
		cfg.Storage.WebDir = p
	}
	if v, ok := lookup("APPBOX_OPENAPI_EXTERNAL"); ok {
		b, err := parseBool(v, "APPBOX_OPENAPI_EXTERNAL")
		if err != nil {
			return err
		}
		cfg.OpenAPI.External = b
	}
	if v, ok := lookup("APPBOX_OPENAPI_TLS"); ok {
		b, err := parseBool(v, "APPBOX_OPENAPI_TLS")
		if err != nil {
			return err
		}
		cfg.OpenAPI.GatewayTLS = b
	}
	if v, ok := lookup("APPBOX_STORE_CATALOG"); ok {
		cfg.Store.Catalog = strings.TrimSpace(v)
	}
	if v, ok := lookup("APPBOX_STORE_ACCELERATOR"); ok {
		cfg.Store.Accelerator = strings.TrimSpace(v)
	}
	return nil
}

func (c *Config) setAddress(raw string) error {
	raw = strings.TrimSpace(raw)
	host, port, err := net.SplitHostPort(raw)
	if err != nil {
		return errors.New("server.address requires host:port")
	}
	n, err := strconv.Atoi(port)
	if err != nil || n < 1 || n > 65535 {
		return errors.New("server.address port must be between 1 and 65535")
	}
	if host != "" {
		if strings.ContainsAny(host, " \t\r\n/") {
			return errors.New("server.address host is invalid")
		}
		if !strings.HasPrefix(host, "[") {
			if ip, err := netip.ParseAddr(host); err == nil && ip.Zone() != "" {
				return errors.New("server.address host must not contain a zone")
			}
		}
	}
	c.Server.Address = net.JoinHostPort(host, port)
	return nil
}

func parseAllowedHost(raw string) (string, error) {
	s := strings.ToLower(strings.TrimSpace(raw))
	if s == "" {
		return "", errors.New("requires a hostname or IP address")
	}
	if ip, err := netip.ParseAddr(s); err == nil {
		if ip.Zone() != "" || ip.Is4In6() || ip.IsUnspecified() || ip.IsMulticast() || ip.IsLinkLocalUnicast() || ip.IsLinkLocalMulticast() {
			return "", errors.New("requires a valid unicast IP address")
		}
		return ip.String(), nil
	}
	if validDomain(s) {
		return s, nil
	}
	return "", errors.New("requires a valid domain name or IP address without port, wildcard or CIDR")
}

func validDomain(host string) bool {
	if len(host) < 4 || len(host) > 253 || strings.ContainsAny(host, " \t\r\n:/\\@#?*") {
		return false
	}
	labels := strings.Split(host, ".")
	if len(labels) < 2 {
		return false
	}
	for _, label := range labels {
		if len(label) == 0 || len(label) > 63 || !isAlnum(label[0]) || !isAlnum(label[len(label)-1]) {
			return false
		}
		for i := 1; i < len(label)-1; i++ {
			if !isAlnum(label[i]) && label[i] != '-' {
				return false
			}
		}
	}
	tld := labels[len(labels)-1]
	return len(tld) >= 2 && isAlpha(tld[0])
}

func isAlnum(b byte) bool { return isAlpha(b) || (b >= '0' && b <= '9') }
func isAlpha(b byte) bool { return (b >= 'a' && b <= 'z') || (b >= 'A' && b <= 'Z') }

func parseBool(raw, name string) (bool, error) {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "", "0", "false", "no":
		return false, nil
	case "1", "true", "yes":
		return true, nil
	default:
		return false, fmt.Errorf("%s must be a boolean (0/1, true/false)", name)
	}
}

func resolvePath(base, raw string) (string, error) {
	raw = strings.TrimSpace(raw)
	if strings.ContainsRune(raw, 0) {
		return "", errors.New("invalid path")
	}
	if raw == "" {
		return "", nil
	}
	if filepath.IsAbs(raw) {
		return filepath.Clean(raw), nil
	}
	return filepath.Clean(filepath.Join(base, raw)), nil
}

// buildMySQLDSN validates the structured mysql block and formats a DSN with
// proper escaping. Error messages never include credentials.
func buildMySQLDSN(m MySQLConfig) (string, error) {
	if m.Host == "" || strings.ContainsAny(m.Host, " \t\r\n/@\\") {
		return "", errors.New("invalid database.mysql.host")
	}
	if m.Port < 1 || m.Port > 65535 {
		return "", errors.New("database.mysql.port must be between 1 and 65535")
	}
	if m.Username == "" || strings.ContainsAny(m.Username, " \t\r\n") {
		return "", errors.New("invalid database.mysql.username")
	}
	if m.Database == "" || strings.ContainsAny(m.Database, " \t\r\n/\\") {
		return "", errors.New("invalid database.mysql.database")
	}
	if strings.ContainsRune(m.Password, 0) {
		return "", errors.New("invalid database.mysql.password")
	}
	conf := mysqldriver.NewConfig()
	conf.User = m.Username
	conf.Passwd = m.Password
	conf.Net = "tcp"
	conf.Addr = net.JoinHostPort(m.Host, strconv.Itoa(m.Port))
	conf.DBName = m.Database
	dsn := conf.FormatDSN()
	parsed, err := mysqldriver.ParseDSN(dsn)
	if err != nil || parsed.DBName == "" || parsed.AllowAllFiles || parsed.MultiStatements {
		return "", errors.New("invalid database.mysql configuration")
	}
	return dsn, nil
}

// Resolve validates and finalizes a Config constructed outside Load, so the
// service and offline tools share the same path and DSN resolution logic.
func Resolve(cfg *Config) error { return validate(cfg) }

// TrustedProxyPrefixes parses only literal IP addresses and canonical CIDRs.
func (c ServerConfig) TrustedProxyPrefixes() ([]netip.Prefix, error) {
	prefixes := make([]netip.Prefix, 0, len(c.TrustedProxies))
	for _, value := range c.TrustedProxies {
		ip, err := netip.ParseAddr(value)
		var prefix netip.Prefix
		if err == nil && ip.Zone() == "" {
			prefix = netip.PrefixFrom(ip, ip.BitLen())
		} else {
			prefix, err = netip.ParsePrefix(value)
		}
		ip = prefix.Addr()
		if err != nil || !prefix.IsValid() || prefix.Bits() == 0 || prefix != prefix.Masked() ||
			ip.Is4In6() || ip.IsUnspecified() || ip.IsMulticast() {
			return nil, errors.New("server.trustedProxies requires literal IPs or canonical non-default CIDRs")
		}
		prefixes = append(prefixes, prefix)
	}
	return prefixes, nil
}

func validate(cfg *Config) error {
	if _, err := cfg.Server.TrustedProxyPrefixes(); err != nil {
		return err
	}
	if cfg.Storage.DataDir == "" {
		return errors.New("storage.dataDir must be a non-empty path")
	}
	if cfg.Auth.SessionHours < 1 || cfg.Auth.SessionHours > 720 {
		return errors.New("auth.sessionHours must be between 1 and 720")
	}
	if cfg.Limits.MaxUploadMiB < 1 || cfg.Limits.MaxUploadMiB > 4096 ||
		cfg.Limits.MaxFileMiB < 1 || cfg.Limits.MaxFileMiB > 4096 ||
		cfg.Limits.MaxExtractMiB < 1 || cfg.Limits.MaxExtractMiB > 4096 {
		return errors.New("limits.* must be between 1 and 4096 MiB")
	}
	switch cfg.Log.Level {
	case "debug", "info", "warn", "error":
	default:
		return errors.New("log.level must be debug, info, warn or error")
	}
	if cfg.Database.Driver == "mysql" {
		dsn, err := buildMySQLDSN(cfg.Database.MySQL)
		if err != nil {
			return err
		}
		cfg.Database.MySQLDSN = dsn
	} else if cfg.Database.Driver != "sqlite" {
		return errors.New("database.driver must be sqlite or mysql")
	}
	if cfg.Database.SQLitePath == "" {
		cfg.Database.SQLitePath = filepath.Join(cfg.Storage.DataDir, "auth.sqlite")
	}
	if cfg.Store.Catalog == "" {
		cfg.Store.Catalog = OfficialCatalog
	}
	if !validStoreEndpoint(cfg.Store.Catalog) {
		return errors.New("store.catalog must be a public HTTPS URL without query or fragment")
	}
	if cfg.Store.Accelerator != "" && !validStoreEndpoint(cfg.Store.Accelerator) {
		return errors.New("store.accelerator must be a public HTTPS URL without query or fragment")
	}
	return nil
}

// Startup validation mirrors the server's storeEndpoint check; connections are
// still resolved and pinned by the server on every request.
func validStoreEndpoint(raw string) bool {
	if len(raw) > 4096 || strings.ContainsAny(raw, "\\\r\n\t ") {
		return false
	}
	u, err := url.Parse(raw)
	if err != nil || u.Opaque != "" || u.User != nil || u.Scheme != "https" || u.RawQuery != "" || u.ForceQuery || u.Fragment != "" || u.RawFragment != "" {
		return false
	}
	port := u.Port()
	if port != "" && port != "443" {
		return false
	}
	host := strings.ToLower(strings.TrimSuffix(u.Hostname(), "."))
	if host == "" || !strings.Contains(host, ".") || strings.HasSuffix(host, ".localhost") {
		return false
	}
	if ip, err := netip.ParseAddr(host); err == nil {
		return ip.IsGlobalUnicast() && !ip.IsPrivate() && !ip.IsLoopback() && !ip.IsLinkLocalUnicast() && !ip.IsLinkLocalMulticast()
	}
	return true
}
