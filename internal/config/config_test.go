package config

import (
	mysqldriver "github.com/go-sql-driver/mysql"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func envMap(values map[string]string) func(string) (string, bool) {
	return func(key string) (string, bool) {
		v, ok := values[key]
		return v, ok
	}
}

func writeFile(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0600); err != nil {
		t.Fatal(err)
	}
}

func TestDefaultsWithoutFile(t *testing.T) {
	dir := t.TempDir()
	cfg, err := Load(Options{WorkDir: dir, LookupEnv: envMap(nil)})
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Server.Address != "0.0.0.0:8300" || cfg.Storage.DataDir != "data" || cfg.Storage.WebDir != "" {
		t.Fatalf("unexpected defaults: %+v", cfg)
	}
	if DefaultSessionHours != 168 || cfg.Auth.SessionHours != DefaultSessionHours || cfg.Log.Level != "info" {
		t.Fatalf("unexpected auth/log defaults: %+v", cfg)
	}
	limits := cfg.PackageLimits()
	if limits.Upload != 64<<20 || limits.File != 32<<20 || limits.Total != 128<<20 {
		t.Fatalf("unexpected package limits: %+v", limits)
	}
	if cfg.Database.Driver != "sqlite" || cfg.Database.SQLitePath != filepath.Join("data", "auth.sqlite") {
		t.Fatalf("unexpected database defaults: %+v", cfg.Database)
	}
	if cfg.Store.Catalog != OfficialCatalog || cfg.ConfigFile != "" {
		t.Fatalf("unexpected store/defaults: %+v", cfg)
	}
}

func TestYAMLPathsAndDefaults(t *testing.T) {
	dir := t.TempDir()
	writeFile(t, filepath.Join(dir, "config.yaml"), `server:
  address: "127.0.0.1:8300"
  allowedHosts: ["192.168.3.10", "fd00::1", "App.Example.COM"]
storage:
  dataDir: "data"
  webDir: "web/dist"
database:
  driver: sqlite
  sqlite:
    path: ""
  mysql:
    host: "127.0.0.1"
    port: 3306
    username: ""
    password: ""
    database: ""
openapi:
  external: false
  gatewayTLS: false
store:
  catalog: "https://sunappbox.github.io/store/catalog.json"
  accelerator: ""
`)
	cfg, err := Load(Options{WorkDir: dir, LookupEnv: envMap(nil)})
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Server.Address != "127.0.0.1:8300" || cfg.Storage.DataDir != filepath.Join(dir, "data") || cfg.Storage.WebDir != filepath.Join(dir, "web/dist") {
		t.Fatalf("unexpected YAML paths: %+v", cfg)
	}
	wantHosts := []string{"192.168.3.10", "fd00::1", "app.example.com"}
	if len(cfg.Server.AllowedHosts) != 3 {
		t.Fatalf("unexpected hosts: %v", cfg.Server.AllowedHosts)
	}
	for i, want := range wantHosts {
		if cfg.Server.AllowedHosts[i] != want {
			t.Fatalf("unexpected hosts: %v", cfg.Server.AllowedHosts)
		}
	}
	if cfg.Database.SQLitePath != filepath.Join(dir, "data", "auth.sqlite") {
		t.Fatalf("unexpected default SQLite path: %s", cfg.Database.SQLitePath)
	}
	if cfg.ConfigFile != filepath.Join(dir, "config.yaml") {
		t.Fatalf("unexpected config file: %s", cfg.ConfigFile)
	}
}

func TestSourcePriorityAndExplicitEmptyEnv(t *testing.T) {
	dir := t.TempDir()
	confDir := filepath.Join(dir, "conf")
	writeFile(t, filepath.Join(confDir, "custom.yaml"), `server:
  address: "127.0.0.1:9000"
  allowedHosts: ["192.168.3.10"]
storage:
  dataDir: "yaml-data"
  webDir: "yaml-web"
auth:
  sessionHours: 48
limits:
  maxUploadMiB: 32
  maxFileMiB: 16
  maxExtractMiB: 64
log:
  level: "debug"
openapi:
  external: true
  gatewayTLS: true
store:
  catalog: "https://catalog.example.org/index.json"
  accelerator: "https://proxy.example.org/download"
`)
	writeFile(t, filepath.Join(dir, "config.yaml"), `server:
  address: "127.0.0.1:8000"
`)
	env := envMap(map[string]string{
		"APPBOX_CONFIG":            filepath.Join(confDir, "custom.yaml"),
		"APPBOX_ADDR":              "127.0.0.1:9100",
		"APPBOX_DATA":              "env-data",
		"APPBOX_WEB_DIR":           "",
		"APPBOX_ALLOWED_HOSTS":     "",
		"APPBOX_OPENAPI_EXTERNAL":  "false",
		"APPBOX_OPENAPI_TLS":       "",
		"APPBOX_STORE_CATALOG":     "https://other.example.org/index.json",
		"APPBOX_STORE_ACCELERATOR": "",
	})
	cfg, err := Load(Options{WorkDir: dir, LookupEnv: env})
	if err != nil {
		t.Fatal(err)
	}
	if cfg.ConfigFile != filepath.Join(confDir, "custom.yaml") {
		t.Fatalf("APPBOX_CONFIG should beat default file: %s", cfg.ConfigFile)
	}
	if cfg.Server.Address != "127.0.0.1:9100" || cfg.Storage.DataDir != filepath.Join(dir, "env-data") || cfg.Storage.WebDir != "" {
		t.Fatalf("env override failed: %+v", cfg)
	}
	if cfg.Database.SQLitePath != filepath.Join(dir, "env-data", "auth.sqlite") {
		t.Fatalf("SQLite path should follow effective dataDir: %s", cfg.Database.SQLitePath)
	}
	if cfg.Auth.SessionHours != 48 || cfg.Log.Level != "debug" || cfg.PackageLimits().Upload != 32<<20 || cfg.PackageLimits().File != 16<<20 || cfg.PackageLimits().Total != 64<<20 {
		t.Fatalf("YAML auth/limits/log failed: %+v", cfg)
	}
	if len(cfg.Server.AllowedHosts) != 0 || cfg.OpenAPI.External || cfg.OpenAPI.GatewayTLS {
		t.Fatalf("explicit empty/false env should override YAML: %+v", cfg)
	}
	if cfg.Store.Catalog != "https://other.example.org/index.json" || cfg.Store.Accelerator != "" {
		t.Fatalf("store env override failed: %+v", cfg)
	}
	// -config beats APPBOX_CONFIG
	cfg, err = Load(Options{WorkDir: dir, ConfigPath: filepath.Join(dir, "config.yaml"), LookupEnv: env})
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Server.Address != "127.0.0.1:9100" || cfg.ConfigFile != filepath.Join(dir, "config.yaml") {
		t.Fatalf("-config should beat APPBOX_CONFIG: %+v", cfg)
	}
}

func TestSQLiteCustomPath(t *testing.T) {
	dir := t.TempDir()
	confDir := filepath.Join(dir, "conf")
	writeFile(t, filepath.Join(confDir, "config.yaml"), `storage:
  dataDir: "../data"
database:
  driver: sqlite
  sqlite:
    path: "../var/custom.sqlite"
`)
	cfg, err := Load(Options{WorkDir: dir, LookupEnv: envMap(nil)})
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Database.SQLitePath != filepath.Join(dir, "var", "custom.sqlite") {
		t.Fatalf("relative sqlite.path must resolve against config dir: %s", cfg.Database.SQLitePath)
	}
	if cfg.Storage.DataDir != filepath.Join(dir, "data") {
		t.Fatalf("unexpected dataDir: %s", cfg.Storage.DataDir)
	}
	writeFile(t, filepath.Join(confDir, "config.yaml"), "database:\n  sqlite:\n    path: \"/tmp/abs/appbox.sqlite\"\n")
	cfg, err = Load(Options{WorkDir: dir, LookupEnv: envMap(nil)})
	if err != nil || cfg.Database.SQLitePath != "/tmp/abs/appbox.sqlite" {
		t.Fatalf("absolute sqlite.path failed: %s %v", cfg.Database.SQLitePath, err)
	}
}

func TestMySQLStructuredConfig(t *testing.T) {
	dir := t.TempDir()
	writeFile(t, filepath.Join(dir, "config.yaml"), `database:
  driver: mysql
  mysql:
    host: 127.0.0.1
    port: 3306
    username: root
    password: ""
    database: sunappbox
`)
	cfg, err := Load(Options{WorkDir: dir, LookupEnv: envMap(nil)})
	if err != nil {
		t.Fatal(err)
	}
	want := MySQLConfig{Host: "127.0.0.1", Port: 3306, Username: "root", Database: "sunappbox"}
	if cfg.Database.Driver != "mysql" || cfg.Database.MySQL != want {
		t.Fatalf("unexpected structured mysql config: %+v", cfg.Database)
	}
	parsed, err := mysqldriver.ParseDSN(cfg.Database.MySQLDSN)
	if err != nil || parsed.User != "root" || parsed.Addr != "127.0.0.1:3306" || parsed.DBName != "sunappbox" {
		t.Fatalf("unexpected resolved DSN: %q %v", cfg.Database.MySQLDSN, err)
	}

	// Special characters and IPv6 hosts are handled by the driver.
	writeFile(t, filepath.Join(dir, "config.yaml"), `database:
  driver: mysql
  mysql:
    host: "::1"
    port: 70000
    username: appbox
    password: "p@ss:w/ord#TOPSECRET"
    database: sunappbox
`)
	_, err = Load(Options{WorkDir: dir, LookupEnv: envMap(nil)})
	if err == nil || !strings.Contains(err.Error(), "database.mysql.port") || strings.Contains(err.Error(), "TOPSECRET") {
		t.Fatalf("expected secret-free port validation error, got %v", err)
	}
	writeFile(t, filepath.Join(dir, "config.yaml"), `database:
  driver: mysql
  mysql:
    host: "::1"
    port: 3307
    username: appbox
    password: "p@ss:w/ord#TOPSECRET"
    database: sunappbox
`)
	cfg, err = Load(Options{WorkDir: dir, LookupEnv: envMap(nil)})
	if err != nil {
		t.Fatal(err)
	}
	parsed, err = mysqldriver.ParseDSN(cfg.Database.MySQLDSN)
	if err != nil || parsed.Passwd != "p@ss:w/ord#TOPSECRET" || parsed.Addr != "[::1]:3307" || parsed.DBName != "sunappbox" {
		t.Fatalf("password escaping or IPv6 host failed: %v %+v", err, parsed)
	}

	// Defaults apply for host/port; inactive MySQL settings may be kept under sqlite.
	writeFile(t, filepath.Join(dir, "config.yaml"), `database:
  driver: mysql
  mysql:
    username: root
    database: sunappbox
`)
	cfg, err = Load(Options{WorkDir: dir, LookupEnv: envMap(nil)})
	if err != nil || cfg.Database.MySQL.Host != DefaultMySQLHost || cfg.Database.MySQL.Port != DefaultMySQLPort {
		t.Fatalf("default host/port failed: %+v %v", cfg.Database, err)
	}
	writeFile(t, filepath.Join(dir, "config.yaml"), `database:
  driver: sqlite
  sqlite:
    path: "var/local.sqlite"
  mysql:
    host: "db.internal"
    port: 3307
    username: backup
    password: "TOPSECRET"
    database: sunappbox
`)
	cfg, err = Load(Options{WorkDir: dir, LookupEnv: envMap(nil)})
	if err != nil || cfg.Database.Driver != "sqlite" || cfg.Database.MySQLDSN != "" || cfg.Database.SQLitePath != filepath.Join(dir, "var", "local.sqlite") {
		t.Fatalf("inactive mysql block should be preserved without switching driver: %+v %v", cfg.Database, err)
	}
	// APPBOX_MYSQL_DSN is removed and must not switch the driver.
	cfg, err = Load(Options{WorkDir: dir, LookupEnv: envMap(map[string]string{
		"APPBOX_MYSQL_DSN": "legacy:TOPSECRET@tcp(10.0.0.5:3306)/legacybox",
	})})
	if err != nil || cfg.Database.Driver != "sqlite" || cfg.Database.MySQLDSN != "" {
		t.Fatalf("removed APPBOX_MYSQL_DSN must not affect config: %+v %v", cfg.Database, err)
	}
}

func TestAllowedHostsDomainsAndIPs(t *testing.T) {
	dir := t.TempDir()
	writeFile(t, filepath.Join(dir, "config.yaml"), `server:
  allowedHosts: ["App.Example.COM", "box.lan", "192.168.3.10", "8.8.8.8", "fd00::1"]
`)
	cfg, err := Load(Options{WorkDir: dir, LookupEnv: envMap(nil)})
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"app.example.com", "box.lan", "192.168.3.10", "8.8.8.8", "fd00::1"}
	if strings.Join(cfg.Server.AllowedHosts, ",") != strings.Join(want, ",") {
		t.Fatalf("unexpected allowedHosts: %v", cfg.Server.AllowedHosts)
	}
	for _, bad := range []string{"*", "*.example.com", "0.0.0.0", "192.168.3.0/24", "192.168.3.10:8300", "app.example.com:443", "localhost", "-bad.example.com", "a..example.com", "192.168.3.10%eth0"} {
		t.Run("bad/"+bad, func(t *testing.T) {
			writeFile(t, filepath.Join(dir, "bad.yaml"), "server:\n  allowedHosts: [\""+bad+"\"]\n")
			if _, err := Load(Options{WorkDir: dir, ConfigPath: filepath.Join(dir, "bad.yaml"), LookupEnv: envMap(nil)}); err == nil {
				t.Fatalf("expected error for %q", bad)
			}
		})
	}
}

func TestAuthLimitsAndLog(t *testing.T) {
	dir := t.TempDir()
	writeFile(t, filepath.Join(dir, "config.yaml"), `auth:
  sessionHours: 36
limits:
  maxUploadMiB: 20
  maxFileMiB: 10
  maxExtractMiB: 40
log:
  level: WARN
`)
	cfg, err := Load(Options{WorkDir: dir, LookupEnv: envMap(nil)})
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Auth.SessionHours != 36 || cfg.Log.Level != "warn" || cfg.PackageLimits().Upload != 20<<20 || cfg.PackageLimits().File != 10<<20 || cfg.PackageLimits().Total != 40<<20 {
		t.Fatalf("unexpected auth/limits/log: %+v", cfg)
	}
}

func TestInvalidConfigurations(t *testing.T) {
	dir := t.TempDir()
	cases := map[string]string{
		"unknown field":          "server:\n  unknown: 1\n",
		"removed mysqlDSN":       "database:\n  driver: mysql\n  mysqlDSN: \"root@tcp(127.0.0.1:3306)/appbox\"\n",
		"empty file":             "   \n",
		"extra document":         "server:\n  address: \"127.0.0.1:8300\"\n---\nserver:\n  address: \"127.0.0.1:8301\"\n",
		"bad address":            "server:\n  address: \"127.0.0.1\"\n",
		"bad port":               "server:\n  address: \"127.0.0.1:0\"\n",
		"bad allowed host":       "server:\n  allowedHosts: [\"*.example.com\"]\n",
		"bad driver":             "database:\n  driver: postgres\n",
		"mysql without block":    "database:\n  driver: mysql\n",
		"mysql missing user":     "database:\n  driver: mysql\n  mysql:\n    database: sunappbox\n",
		"mysql missing db":       "database:\n  driver: mysql\n  mysql:\n    username: root\n",
		"mysql bad port":         "database:\n  driver: mysql\n  mysql:\n    username: root\n    port: 0\n    database: sunappbox\n",
		"mysql bad host":         "database:\n  driver: mysql\n  mysql:\n    host: \"bad/host\"\n    username: root\n    database: sunappbox\n",
		"session hours zero":     "auth:\n  sessionHours: 0\n",
		"session hours too long": "auth:\n  sessionHours: 721\n",
		"limit zero":             "limits:\n  maxUploadMiB: 0\n",
		"limit too large":        "limits:\n  maxExtractMiB: 4097\n",
		"bad log level":          "log:\n  level: trace\n",
		"empty dataDir":          "storage:\n  dataDir: \"\"\n",
		"private catalog":        "store:\n  catalog: \"https://192.168.3.10/catalog.json\"\n",
		"http catalog":           "store:\n  catalog: \"http://example.org/catalog.json\"\n",
		"catalog with query":     "store:\n  catalog: \"https://example.org/catalog.json?x=1\"\n",
		"private accelerator":    "store:\n  accelerator: \"https://127.0.0.1/download\"\n",
	}
	for name, content := range cases {
		t.Run(name, func(t *testing.T) {
			file := filepath.Join(dir, strings.ReplaceAll(name, " ", "_")+".yaml")
			writeFile(t, file, content)
			_, err := Load(Options{WorkDir: dir, ConfigPath: file, LookupEnv: envMap(nil)})
			if err == nil {
				t.Fatal("expected validation error")
			}
		})
	}
	if _, err := Load(Options{WorkDir: dir, ConfigPath: filepath.Join(dir, "missing.yaml"), LookupEnv: envMap(nil)}); err == nil {
		t.Fatal("missing -config file must fail")
	}
	if _, err := Load(Options{WorkDir: dir, LookupEnv: envMap(map[string]string{"APPBOX_CONFIG": filepath.Join(dir, "missing.yaml")})}); err == nil {
		t.Fatal("missing APPBOX_CONFIG file must fail")
	}
	if _, err := Load(Options{WorkDir: dir, DisableDefaultFile: true, LookupEnv: envMap(map[string]string{"APPBOX_ADDR": "bad"})}); err == nil {
		t.Fatal("bad APPBOX_ADDR must fail")
	}
	if _, err := Load(Options{WorkDir: dir, DisableDefaultFile: true, LookupEnv: envMap(map[string]string{"APPBOX_ALLOWED_HOSTS": "*.example.com"})}); err == nil {
		t.Fatal("bad APPBOX_ALLOWED_HOSTS must fail")
	}
	if _, err := Load(Options{WorkDir: dir, DisableDefaultFile: true, LookupEnv: envMap(map[string]string{"APPBOX_OPENAPI_EXTERNAL": "maybe"})}); err == nil {
		t.Fatal("bad APPBOX_OPENAPI_EXTERNAL must fail")
	}
}

func TestTemplatesShareFields(t *testing.T) {
	binary, err := TemplateFor(t.TempDir(), t.TempDir(), "binary")
	if err != nil {
		t.Fatal(err)
	}
	docker, err := TemplateFor(t.TempDir(), t.TempDir(), "docker")
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"server:", "auth:", "storage:", "database:", "limits:", "log:", "openapi:", "store:"} {
		if !strings.Contains(string(binary), name) || !strings.Contains(string(docker), name) {
			t.Fatalf("template missing %s", name)
		}
	}
}

func TestTrustedProxyConfig(t *testing.T) {
	for _, tc := range []struct {
		entry string
		valid bool
	}{
		{"127.0.0.1", true}, {"10.0.0.0/28", true}, {"::1", true},
		{"fd00::/64", true}, {"10.0.0.8/24", false}, {"0.0.0.0/0", false},
		{"::/0", false}, {"::ffff:127.0.0.1", false}, {"127.0.0.1:8300", false},
		{"fe80::1%eth0", false}, {"proxy.example.com", false}, {"*", false},
	} {
		dir := t.TempDir()
		path := filepath.Join(dir, "config.yaml")
		writeFile(t, path, "server:\n  trustedProxies: [\""+tc.entry+"\"]\n")
		_, err := Load(Options{WorkDir: dir, LookupEnv: envMap(nil)})
		if (err == nil) != tc.valid {
			t.Errorf("%q: valid=%t, got %v", tc.entry, tc.valid, err)
		}
	}
}
