package cli

import (
	"bytes"
	"strings"
	"testing"
)

func TestParseCommands(t *testing.T) {
	cases := []struct {
		args []string
		want Command
		dir  string
		file string
		topic string
	}{
		{nil, Start, "", "", ""},
		{[]string{"start"}, Start, "", "", ""},
		{[]string{"-c", "./conf"}, Start, "./conf", "", ""},
		{[]string{"--config-dir", "/opt/appbox/conf"}, Start, "/opt/appbox/conf", "", ""},
		{[]string{"--config-dir=/opt/appbox/conf", "config", "check"}, ConfigCheck, "/opt/appbox/conf", "", ""},
		{[]string{"config", "check", "--config-dir", "./conf"}, ConfigCheck, "./conf", "", ""},
		{[]string{"config", "reset"}, ConfigReset, "", "", ""},
		{[]string{"admin", "reset-password"}, AdminResetPassword, "", "", ""},
		{[]string{"-V"}, Version, "", "", ""},
		{[]string{"--version"}, Version, "", "", ""},
		{[]string{"-version"}, Version, "", "", ""},
		{[]string{"-h"}, Help, "", "", ""},
		{[]string{"--help"}, Help, "", "", ""},
		{[]string{"config", "check", "--help"}, Help, "", "", "config check"},
		{[]string{"admin", "reset-password", "-h"}, Help, "", "", "admin reset-password"},
		{[]string{"-config", "/tmp/x/config.yaml"}, Start, "", "/tmp/x/config.yaml", ""},
		{[]string{"-config=/tmp/x/config.yaml"}, Start, "", "/tmp/x/config.yaml", ""},
	}
	for _, tc := range cases {
		got, err := Parse(tc.args)
		if err != nil {
			t.Fatalf("Parse(%v): %v", tc.args, err)
		}
		if got.Command != tc.want || got.ConfigDir != tc.dir || got.ConfigFile != tc.file || got.Topic != tc.topic {
			t.Fatalf("Parse(%v) = %+v, want cmd=%v dir=%q file=%q topic=%q", tc.args, got, tc.want, tc.dir, tc.file, tc.topic)
		}
	}
}

func TestParseErrors(t *testing.T) {
	cases := [][]string{
		{"--bogus"},
		{"-x"},
		{"config"},
		{"admin"},
		{"config", "bogus"},
		{"start", "extra"},
		{"-c"},
		{"--config-dir"},
		{"-config"},
		{"-c", "./conf", "-config", "./conf/config.yaml"},
		{"config", "check", "extra"},
	}
	for _, args := range cases {
		if _, err := Parse(args); err == nil {
			t.Fatalf("Parse(%v): expected error", args)
		}
	}
}

func TestUsageTopics(t *testing.T) {
	for _, topic := range []string{"", "start", "config", "config check", "config reset", "admin", "admin reset-password"} {
		var buf bytes.Buffer
		Usage(&buf, topic)
		text := buf.String()
		if !strings.Contains(text, "Usage:") || !strings.Contains(text, "--config-dir") || !strings.Contains(text, "Examples:") {
			t.Fatalf("Usage(%q) missing options or examples:\n%s", topic, text)
		}
	}
}
