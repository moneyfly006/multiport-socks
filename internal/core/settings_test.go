package core

import (
	"testing"

	"github.com/moneyfly006/multiport-socks/internal/types"
)

func TestManualRefreshSettingPersists(t *testing.T) {
	c, _, dir := newTestCore(t)
	s := types.DefaultSettings()
	s.BasePort = 41000
	s.EnableProbe = false
	s.RefreshHours = 0
	if err := c.UpdateSettings(s); err != nil {
		t.Fatalf("UpdateSettings(manual): %v", err)
	}
	if got := c.State().Settings.RefreshHours; got != 0 {
		t.Fatalf("保存后 refreshHours=%d，期望 0（手动）", got)
	}
	c.Close()

	c2, err := New(dir)
	if err != nil {
		t.Fatalf("restart New: %v", err)
	}
	defer c2.Close()
	if got := c2.State().Settings.RefreshHours; got != 0 {
		t.Fatalf("重启后 refreshHours=%d，期望 0（手动）", got)
	}
}
