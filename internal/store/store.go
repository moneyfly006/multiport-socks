// Package store 负责 SQLite 持久化。
package store

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"os"
	"sync"
	"time"

	_ "modernc.org/sqlite"

	"github.com/moneyfly006/multiport-socks/internal/types"
)

// 表名常量（只用于内部拼接 SQL，不接受外部输入）。
const (
	nodesTable       = "nodes"
	manualNodesTable = "manual_nodes"
)

// Store 持久化接口。
type Store interface {
	Close() error
	SaveNodes([]types.Node) error
	ListNodes() ([]types.Node, error)

	// 手动导入的节点单独存表：订阅刷新（SaveNodes）不会删除它们。
	SaveManualNodes([]types.Node) error
	ListManualNodes() ([]types.Node, error)

	GetPortMap() (map[string]int, error)
	SavePortMap(map[string]int) error
	DeletePort(nodeID string) error

	Settings() (types.Settings, error)
	SaveSettings(types.Settings) error
	Subscriptions() ([]types.Subscription, error)
	SaveSubscription(types.Subscription) error
	DeleteSubscription(id string) error

	// 被用户从出口页删除的节点：持久化后订阅刷新也不会再出现。
	ListHiddenNodeIDs() ([]string, error)
	AddHiddenNodeIDs(ids []string) error
	RemoveHiddenNodeIDs(ids []string) error
	ClearHiddenNodeIDs() error
}

type sqlStore struct {
	mu sync.Mutex
	db *sql.DB
}

// Open 打开数据库并建表。
func Open(path string) (Store, error) {
	if f, err := os.OpenFile(path, os.O_CREATE|os.O_RDWR, 0o600); err != nil {
		return nil, err
	} else {
		_ = f.Close()
	}
	if err := os.Chmod(path, 0o600); err != nil {
		return nil, err
	}
	dsn := "file:" + path + "?_pragma=busy_timeout(5000)&_pragma=journal_mode(WAL)&_pragma=foreign_keys(1)"
	db, err := sql.Open("sqlite", dsn)
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(1)
	if _, err := db.Exec(`
CREATE TABLE IF NOT EXISTS nodes (id TEXT PRIMARY KEY, data TEXT NOT NULL, seen_at INTEGER NOT NULL);
CREATE TABLE IF NOT EXISTS manual_nodes (id TEXT PRIMARY KEY, data TEXT NOT NULL, seen_at INTEGER NOT NULL);
CREATE TABLE IF NOT EXISTS node_ports (node_id TEXT PRIMARY KEY, port INTEGER NOT NULL, country_code TEXT, name TEXT, assigned_at INTEGER, last_seen INTEGER);
CREATE TABLE IF NOT EXISTS settings (key TEXT PRIMARY KEY, value TEXT NOT NULL);
CREATE TABLE IF NOT EXISTS subscriptions (id TEXT PRIMARY KEY, data TEXT NOT NULL);
CREATE TABLE IF NOT EXISTS hidden_nodes (node_id TEXT PRIMARY KEY, added_at INTEGER NOT NULL);
`); err != nil {
		_ = db.Close()
		return nil, err
	}
	return &sqlStore{db: db}, nil
}

func (s *sqlStore) Close() error { return s.db.Close() }

type nodeRow struct {
	types.Node
	Raw        map[string]any `json:"raw"`
	Credential string         `json:"credential"`
}

// marshalNode 把节点序列化为可落库的 JSON（types.Node 的 Credential/Raw 打了 json:"-"，需单独带上）。
func marshalNode(n types.Node) (string, error) {
	data, err := json.Marshal(nodeRow{Node: n, Raw: n.Raw, Credential: n.Credential})
	if err != nil {
		return "", err
	}
	return string(data), nil
}

// unmarshalNode 反序列化节点；旧库没有 credential 字段时尝试从 Raw 兜底。
func unmarshalNode(data string) (types.Node, bool) {
	var row nodeRow
	if err := json.Unmarshal([]byte(data), &row); err != nil {
		return types.Node{}, false
	}
	n := row.Node
	n.Raw = row.Raw
	n.Credential = row.Credential
	if n.Credential == "" {
		n.Credential = credentialFromRaw(n.Raw)
	}
	return n, true
}

// replaceNodes 用 nodes 完整替换 table 的内容（删掉不在 keep 里的旧行）。
// 订阅节点与手动节点各用一张表，互不影响。
func (s *sqlStore) replaceNodes(table string, nodes []types.Node) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	keep := make(map[string]bool, len(nodes))
	for _, n := range nodes {
		keep[n.ID] = true
		data, err := marshalNode(n)
		if err != nil {
			return err
		}
		if _, err := tx.Exec(`INSERT INTO `+table+`(id,data,seen_at) VALUES(?,?,?)
ON CONFLICT(id) DO UPDATE SET data=excluded.data, seen_at=excluded.seen_at`, n.ID, data, n.SeenAt); err != nil {
			return err
		}
	}
	rows, err := tx.Query(`SELECT id FROM ` + table)
	if err != nil {
		return err
	}
	var stale []string
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			_ = rows.Close()
			return err
		}
		if !keep[id] {
			stale = append(stale, id)
		}
	}
	_ = rows.Close()
	for _, id := range stale {
		if _, err := tx.Exec(`DELETE FROM `+table+` WHERE id=?`, id); err != nil {
			return err
		}
	}
	return tx.Commit()
}

// listNodesFrom 读取指定表的全部节点。
func (s *sqlStore) listNodesFrom(table string) ([]types.Node, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	rows, err := s.db.Query(`SELECT data FROM ` + table + ` ORDER BY seen_at DESC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []types.Node
	for rows.Next() {
		var data string
		if err := rows.Scan(&data); err != nil {
			return nil, err
		}
		if n, ok := unmarshalNode(data); ok {
			out = append(out, n)
		}
	}
	return out, rows.Err()
}

func (s *sqlStore) SaveNodes(nodes []types.Node) error {
	return s.replaceNodes(nodesTable, nodes)
}

func (s *sqlStore) ListNodes() ([]types.Node, error) {
	return s.listNodesFrom(nodesTable)
}

func (s *sqlStore) SaveManualNodes(nodes []types.Node) error {
	return s.replaceNodes(manualNodesTable, nodes)
}

func (s *sqlStore) ListManualNodes() ([]types.Node, error) {
	return s.listNodesFrom(manualNodesTable)
}

func (s *sqlStore) GetPortMap() (map[string]int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	rows, err := s.db.Query(`SELECT node_id, port FROM node_ports`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]int{}
	for rows.Next() {
		var id string
		var port int
		if err := rows.Scan(&id, &port); err != nil {
			return nil, err
		}
		out[id] = port
	}
	return out, rows.Err()
}

func (s *sqlStore) SavePortMap(m map[string]int) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	for id, port := range m {
		if _, err := tx.Exec(`INSERT INTO node_ports(node_id,port) VALUES(?,?)
ON CONFLICT(node_id) DO UPDATE SET port=excluded.port`, id, port); err != nil {
			return err
		}
	}
	// 删除已经不在映射里的旧行，避免端口被永久预留、node_ports 表无限增长。
	rows, err := tx.Query(`SELECT node_id FROM node_ports`)
	if err != nil {
		return err
	}
	var stale []string
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			_ = rows.Close()
			return err
		}
		if _, ok := m[id]; !ok {
			stale = append(stale, id)
		}
	}
	_ = rows.Close()
	for _, id := range stale {
		if _, err := tx.Exec(`DELETE FROM node_ports WHERE node_id=?`, id); err != nil {
			return err
		}
	}
	return tx.Commit()
}

// DeletePort 删除一个节点的端口映射（手动节点删除后立即释放端口，不做预留）。
func (s *sqlStore) DeletePort(nodeID string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	_, err := s.db.Exec(`DELETE FROM node_ports WHERE node_id=?`, nodeID)
	if err != nil {
		return fmt.Errorf("delete port: %w", err)
	}
	return nil
}

func (s *sqlStore) Settings() (types.Settings, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	var raw string
	err := s.db.QueryRow(`SELECT value FROM settings WHERE key='app'`).Scan(&raw)
	if err == sql.ErrNoRows {
		return types.DefaultSettings(), nil
	}
	if err != nil {
		return types.DefaultSettings(), err
	}
	var st types.Settings
	if err := json.Unmarshal([]byte(raw), &st); err != nil {
		return types.DefaultSettings(), nil
	}
	return st, nil
}

func (s *sqlStore) SaveSettings(st types.Settings) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	data, err := json.Marshal(st)
	if err != nil {
		return err
	}
	_, err = s.db.Exec(`INSERT INTO settings(key,value) VALUES('app',?)
ON CONFLICT(key) DO UPDATE SET value=excluded.value`, string(data))
	return err
}

func (s *sqlStore) Subscriptions() ([]types.Subscription, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	rows, err := s.db.Query(`SELECT data FROM subscriptions`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []types.Subscription
	for rows.Next() {
		var data string
		if err := rows.Scan(&data); err != nil {
			return nil, err
		}
		var sub types.Subscription
		if err := json.Unmarshal([]byte(data), &sub); err != nil {
			continue
		}
		out = append(out, sub)
	}
	return out, rows.Err()
}

func (s *sqlStore) SaveSubscription(sub types.Subscription) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	data, err := json.Marshal(sub)
	if err != nil {
		return err
	}
	_, err = s.db.Exec(`INSERT INTO subscriptions(id,data) VALUES(?,?)
ON CONFLICT(id) DO UPDATE SET data=excluded.data`, sub.ID, string(data))
	return err
}

func (s *sqlStore) DeleteSubscription(id string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	_, err := s.db.Exec(`DELETE FROM subscriptions WHERE id=?`, id)
	if err != nil {
		return fmt.Errorf("delete subscription: %w", err)
	}
	return nil
}

func credentialFromRaw(raw map[string]any) string {
	if raw == nil {
		return ""
	}
	for _, k := range []string{"uuid", "password", "username", "privatekey", "private-key", "private_key"} {
		if v, ok := raw[k]; ok {
			if s, ok := v.(string); ok && s != "" {
				return s
			}
		}
	}
	return ""
}

func (s *sqlStore) ListHiddenNodeIDs() ([]string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	rows, err := s.db.Query(`SELECT node_id FROM hidden_nodes`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		out = append(out, id)
	}
	return out, rows.Err()
}

func (s *sqlStore) AddHiddenNodeIDs(ids []string) error {
	if len(ids) == 0 {
		return nil
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	now := time.Now().Unix()
	for _, id := range ids {
		if _, err := tx.Exec(`INSERT OR REPLACE INTO hidden_nodes(node_id, added_at) VALUES(?,?)`, id, now); err != nil {
			return err
		}
	}
	return tx.Commit()
}

func (s *sqlStore) RemoveHiddenNodeIDs(ids []string) error {
	if len(ids) == 0 {
		return nil
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	for _, id := range ids {
		if _, err := tx.Exec(`DELETE FROM hidden_nodes WHERE node_id=?`, id); err != nil {
			return err
		}
	}
	return tx.Commit()
}

func (s *sqlStore) ClearHiddenNodeIDs() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	_, err := s.db.Exec(`DELETE FROM hidden_nodes`)
	return err
}
