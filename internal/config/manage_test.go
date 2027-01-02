package config

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestPrepareFreshInstallAndTemplateUpgrade(t *testing.T) {
	dir := t.TempDir()
	cfg, err := Prepare(Options{WorkDir: dir, LookupEnv: envMap(nil)})
	if err != nil {
		t.Fatal(err)
	}
	conf := filepath.Join(dir, "conf")
	actual := filepath.Join(conf, ConfigFileName)
	example := filepath.Join(conf, ExampleFileName)
	for _, p := range []string{actual, example} {
		if _, err := os.Stat(p); err != nil {
			t.Fatalf("missing %s: %v", p, err)
		}
	}
	if cfg.ConfigFile != actual || cfg.Server.Address != "0.0.0.0:8300" ||
		cfg.Storage.DataDir != filepath.Join(dir, "data") || cfg.Storage.WebDir != filepath.Join(dir, "web/dist") {
		t.Fatalf("unexpected resolved config: %+v", cfg)
	}
	// User edits config.yaml, then a newer version changes the example template.
	custom := "server:\n  address: \"127.0.0.1:9123\"\nstorage:\n  dataDir: \"../mydata\"\n  webDir: \"../web/dist\"\n"
	if err := os.WriteFile(actual, []byte(custom), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(example, []byte("server:\n  address: \"127.0.0.1:8300\" # old\n"), 0600); err != nil {
		t.Fatal(err)
	}
	cfg, err = Prepare(Options{WorkDir: dir, LookupEnv: envMap(nil)})
	if err != nil {
		t.Fatal(err)
	}
	if got, _ := os.ReadFile(actual); string(got) != custom {
		t.Fatalf("user config was overwritten: %s", got)
	}
	if got, _ := os.ReadFile(example); !bytes.Equal(got, []byte(defaultTemplate)) {
		t.Fatalf("example template was not upgraded: %s", got)
	}
	if cfg.Server.Address != "127.0.0.1:9123" || cfg.Storage.DataDir != filepath.Join(dir, "mydata") {
		t.Fatalf("unexpected config after upgrade: %+v", cfg)
	}
}

func TestLegacyRootConfigNotShadowed(t *testing.T) {
	dir := t.TempDir()
	root := filepath.Join(dir, ConfigFileName)
	writeFile(t, root, "server:\n  address: \"127.0.0.1:8500\"\nstorage:\n  dataDir: \"data\"\n  webDir: \"web/dist\"\n")
	cfg, err := Prepare(Options{WorkDir: dir, LookupEnv: envMap(nil)})
	if err != nil {
		t.Fatal(err)
	}
	if cfg.ConfigFile != root || cfg.Server.Address != "127.0.0.1:8500" {
		t.Fatalf("legacy root config not used: %+v", cfg)
	}
	if _, err := os.Stat(filepath.Join(dir, "conf", ConfigFileName)); !os.IsNotExist(err) {
		t.Fatal("conf/config.yaml must not shadow the legacy root config")
	}
	if _, err := os.Stat(filepath.Join(dir, "conf", ExampleFileName)); err != nil {
		t.Fatalf("example template should exist: %v", err)
	}
	// Resetting the legacy root uses root-relative template paths.
	var out bytes.Buffer
	if _, err := ResetConfig(Options{WorkDir: dir, LookupEnv: envMap(nil)}, strings.NewReader("y\n"), &out); err != nil {
		t.Fatal(err)
	}
	got, _ := os.ReadFile(root)
	if !strings.Contains(string(got), `dataDir: "data"`) || !strings.Contains(string(got), `webDir: "web/dist"`) {
		t.Fatalf("unexpected legacy reset template: %s", got)
	}
	matches, _ := filepath.Glob(root + ".bak-*")
	if len(matches) != 1 {
		t.Fatalf("expected one backup, got %v", matches)
	}
}

func TestConfigDirPriorityAndEnvConflict(t *testing.T) {
	dir := t.TempDir()
	first := filepath.Join(dir, "a")
	second := filepath.Join(dir, "b")
	writeFile(t, filepath.Join(first, ConfigFileName), "server:\n  address: \"127.0.0.1:9101\"\n")
	writeFile(t, filepath.Join(second, ConfigFileName), "server:\n  address: \"127.0.0.1:9102\"\nstorage:\n  dataDir: \"data\"\n")
	cfg, err := Load(Options{WorkDir: dir, ConfigDir: first, LookupEnv: envMap(map[string]string{"APPBOX_CONFIG_DIR": second})})
	if err != nil || cfg.Server.Address != "127.0.0.1:9101" {
		t.Fatalf("CLI config dir should beat env: %+v %v", cfg, err)
	}
	cfg, err = Load(Options{WorkDir: dir, LookupEnv: envMap(map[string]string{"APPBOX_CONFIG_DIR": second})})
	if err != nil || cfg.Server.Address != "127.0.0.1:9102" || cfg.Storage.DataDir != filepath.Join(second, "data") {
		t.Fatalf("APPBOX_CONFIG_DIR failed: %+v %v", cfg, err)
	}
	if _, err := Load(Options{WorkDir: dir, LookupEnv: envMap(map[string]string{
		"APPBOX_CONFIG_DIR": first, "APPBOX_CONFIG": filepath.Join(second, ConfigFileName),
	})}); err == nil {
		t.Fatal("conflicting env directory and file must fail")
	}
	if _, err := Load(Options{WorkDir: dir, ConfigDir: first, ConfigPath: filepath.Join(second, ConfigFileName), LookupEnv: envMap(nil)}); err == nil {
		t.Fatal("conflicting CLI directory and file must fail")
	}
}

func TestCheckIsReadOnlyAndSummaryHidesSecrets(t *testing.T) {
	dir := t.TempDir()
	conf := filepath.Join(dir, "conf")
	target := filepath.Join(conf, ConfigFileName)
	writeFile(t, target, "server:\n  address: \"127.0.0.1:8301\"\ndatabase:\n  driver: mysql\n  mysql:\n    host: 127.0.0.1\n    port: 3306\n    username: root\n    password: TOPSECRET\n    database: appbox\n")
	cfg, err := Load(Options{WorkDir: dir, LookupEnv: envMap(nil)})
	if err != nil {
		t.Fatal(err)
	}
	summary := Summary(cfg)
	if strings.Contains(summary, "TOPSECRET") || !strings.Contains(summary, "MySQL: (configured)") {
		t.Fatalf("summary leaks password or misses marker: %s", summary)
	}
	entries, err := os.ReadDir(conf)
	if err != nil || len(entries) != 1 || entries[0].Name() != ConfigFileName {
		t.Fatalf("check must not create files: %v %v", entries, err)
	}
}

func TestResetRequiresConfirmationAndBacksUp(t *testing.T) {
	dir := t.TempDir()
	target := filepath.Join(dir, "conf", ConfigFileName)
	writeFile(t, target, "server:\n  address: \"127.0.0.1:9400\"\n")
	var out bytes.Buffer
	if _, err := ResetConfig(Options{WorkDir: dir, LookupEnv: envMap(nil)}, strings.NewReader("n\n"), &out); err == nil {
		t.Fatal("declined confirmation must return error")
	}
	if got, _ := os.ReadFile(target); !strings.Contains(string(got), "9400") {
		t.Fatal("declined reset must not change config")
	}
	out.Reset()
	backup, err := ResetConfig(Options{WorkDir: dir, LookupEnv: envMap(nil)}, strings.NewReader("y\n"), &out)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(backup, target+".bak-") {
		t.Fatalf("unexpected backup path: %s", backup)
	}
	if got, _ := os.ReadFile(backup); !strings.Contains(string(got), "9400") {
		t.Fatal("backup lost original config")
	}
	cfg, err := Load(Options{WorkDir: dir, LookupEnv: envMap(nil)})
	if err != nil || cfg.Server.Address != "0.0.0.0:8300" {
		t.Fatalf("reset did not apply template: %+v %v", cfg, err)
	}
	// Reset can also generate a missing config.
	dir = t.TempDir()
	if _, err := ResetConfig(Options{WorkDir: dir, LookupEnv: envMap(nil)}, strings.NewReader("yes\n"), &out); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(dir, "conf", ConfigFileName)); err != nil {
		t.Fatalf("reset did not create missing config: %v", err)
	}
}

func TestDockerTemplate(t *testing.T) {
	dir := t.TempDir()
	cfg, err := Prepare(Options{WorkDir: dir, ConfigDir: dir, Template: "docker", LookupEnv: envMap(nil)})
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Server.Address != "0.0.0.0:8300" || cfg.Storage.DataDir != "/data" || cfg.Storage.WebDir != "/app/web/dist" {
		t.Fatalf("unexpected docker template values: %+v", cfg)
	}
	template, err := TemplateFor(dir, dir, "docker")
	if err != nil || !cfg.Server.DockerBridge {
		t.Fatalf("Docker mode did not activate: %v", err)
	}
	if got, _ := os.ReadFile(filepath.Join(dir, ExampleFileName)); !bytes.Equal(got, template) {
		t.Fatal("docker example template mismatch")
	}
}
