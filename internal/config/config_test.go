package config

import (
	"testing"
)

func TestAdminRoleRequired(t *testing.T) {
	t.Chdir(t.TempDir())
	t.Setenv("DISCORD_TOKEN", "test")
	t.Setenv("DISCORD_ID_GUILD", "test")
	t.Setenv("ADMIN_ROLE_ID", "")
	if _, err := New(); err == nil || err.Error() != "нету ADMIN_ROLE_ID" {
		t.Fatalf("ошибка: %v", err)
	}
}
