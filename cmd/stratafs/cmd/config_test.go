package cmd

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestConfigInitRefusesToOverwriteWithoutForce(t *testing.T) {
	dir := t.TempDir()
	oldDir, oldForce := configDir, configInitForce
	t.Cleanup(func() {
		configDir, configInitForce = oldDir, oldForce
		os.Unsetenv("STRATAFS_GLOBAL_DIR")
	})
	configDir, configInitForce = dir, false

	if err := configInitCmd.RunE(configInitCmd, nil); err != nil {
		t.Fatalf("first init: %v", err)
	}
	configPath := filepath.Join(dir, "config.json")
	custom := []byte(`{"custom":true}`)
	if err := os.WriteFile(configPath, custom, 0o600); err != nil {
		t.Fatal(err)
	}

	err := configInitCmd.RunE(configInitCmd, nil)
	if err == nil || !strings.Contains(err.Error(), "--force") {
		t.Fatalf("second init error = %v, want a --force hint", err)
	}
	got, err := os.ReadFile(configPath)
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != string(custom) {
		t.Fatalf("config was overwritten without --force: %s", got)
	}

	configInitForce = true
	if err := configInitCmd.RunE(configInitCmd, nil); err != nil {
		t.Fatalf("forced init: %v", err)
	}
	got, err = os.ReadFile(configPath)
	if err != nil {
		t.Fatal(err)
	}
	if string(got) == string(custom) {
		t.Fatal("config was not overwritten with --force")
	}
}
