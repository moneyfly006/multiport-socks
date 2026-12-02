package store

import (
	"path/filepath"
	"testing"

	"github.com/moneyfly006/multiport-socks/internal/types"
)

func TestSaveListNodesPersistsCredential(t *testing.T) {
	dir := t.TempDir()
	st, err := Open(filepath.Join(dir, "data.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = st.Close() })

	n := types.Node{
		ID:         "n1",
		Name:       "ExampleVPN-香港线路1",
		Protocol:   "vless",
		Server:     "1.2.3.4",
		Port:       443,
		Credential: "a1b2c3d4-aaaa-bbbb-cccc-ddddeeeeffff",
		Raw:        map[string]any{"network": "tcp", "security": "none"},
		Enabled:    true,
		SeenAt:     1,
	}
	if err := st.SaveNodes([]types.Node{n}); err != nil {
		t.Fatal(err)
	}
	got, err := st.ListNodes()
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 1 {
		t.Fatalf("nodes=%d", len(got))
	}
	if got[0].Credential != n.Credential {
		t.Fatalf("credential=%q", got[0].Credential)
	}
	if got[0].Raw["network"] != "tcp" {
		t.Fatalf("raw=%v", got[0].Raw)
	}
}

func TestListNodesCredentialFromRawFallback(t *testing.T) {
	dir := t.TempDir()
	st, err := Open(filepath.Join(dir, "data.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = st.Close() })
	sql := st.(*sqlStore)
	_, err = sql.db.Exec(`INSERT INTO nodes(id,data,seen_at) VALUES(?,?,?)`,
		"old", `{"id":"old","name":"x","protocol":"ss","server":"1.1.1.1","port":443,"raw":{"password":"secret","method":"aes-256-gcm"}}`, 1)
	if err != nil {
		t.Fatal(err)
	}
	got, err := st.ListNodes()
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 1 || got[0].Credential != "secret" {
		t.Fatalf("fallback credential=%v", got)
	}
}
