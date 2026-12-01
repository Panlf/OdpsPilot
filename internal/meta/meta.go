// Package meta 缓存表元数据。
//
// 动机：生产仓动辄几千张表，每次进「表浏览」都去 REST 全量拉一遍既慢又浪费，
// 而表结构本身变化频率很低。这里做两层缓存：
//   - 表列表：内存 + 落盘（cache/tables-<connId>.json），重启后仍然可用
//   - 表详情：仅内存，10 分钟过期，避免点一次表就发一轮请求
//
// 缓存只读本地文件，不参与业务判断；删除 cache 目录即可全量重建。
package meta

import (
	"encoding/base64"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"OdpsPilot/internal/model"
)

// DetailTTL 表详情的内存有效期。
const DetailTTL = 10 * time.Minute

// TableEntry 某连接的整表列表缓存。
type TableEntry struct {
	ConnID    string            `json:"connId"`
	Tables    []model.TableInfo `json:"tables"`
	FetchedAt time.Time         `json:"fetchedAt"`
}

type detailEntry struct {
	detail    model.TableDetail
	fetchedAt time.Time
}

// Info 缓存概况，供设置页展示。
type Info struct {
	ConnID      string `json:"connId"`
	Tables      int    `json:"tables"`
	FetchedAt   string `json:"fetchedAt"`
	AgeSeconds  int    `json:"ageSeconds"`
	FileBytes   int64  `json:"fileBytes"`
	DetailCount int    `json:"detailCount"`
}

// Cache 元数据缓存。
type Cache struct {
	mu      sync.RWMutex
	dir     string
	tables  map[string]*TableEntry
	details map[string]map[string]*detailEntry
}

// Open 创建缓存。列表缓存按需从磁盘加载，启动时不读大文件。
func Open(dataDir string) *Cache {
	return &Cache{
		dir:     filepath.Join(dataDir, "cache"),
		tables:  map[string]*TableEntry{},
		details: map[string]map[string]*detailEntry{},
	}
}

func (c *Cache) listPath(connID string) string {
	return filepath.Join(c.dir, "tables-"+safeName(connID)+".json")
}

// TableList 取表列表缓存。
func (c *Cache) TableList(connID string) (*TableEntry, bool) {
	c.mu.RLock()
	e, ok := c.tables[connID]
	c.mu.RUnlock()
	if ok {
		return e, true
	}
	// 冷启动：尝试磁盘
	raw, err := os.ReadFile(c.listPath(connID))
	if err != nil {
		return nil, false
	}
	var disk TableEntry
	if err := json.Unmarshal(raw, &disk); err != nil {
		return nil, false
	}
	if disk.Tables == nil {
		disk.Tables = []model.TableInfo{}
	}
	c.mu.Lock()
	c.tables[connID] = &disk
	c.mu.Unlock()
	return &disk, true
}

// PutTables 写入表列表，并异步落盘。
func (c *Cache) PutTables(connID string, tables []model.TableInfo) *TableEntry {
	if tables == nil {
		tables = []model.TableInfo{}
	}
	e := &TableEntry{ConnID: connID, Tables: tables, FetchedAt: time.Now()}
	c.mu.Lock()
	c.tables[connID] = e
	// 表列表变化后，详情缓存一并作废，避免行数/分区对不上
	delete(c.details, connID)
	c.mu.Unlock()

	if err := os.MkdirAll(c.dir, 0o755); err == nil {
		if raw, err := json.Marshal(e); err == nil {
			tmp := c.listPath(connID) + ".tmp"
			if os.WriteFile(tmp, raw, 0o644) == nil {
				_ = os.Rename(tmp, c.listPath(connID))
			}
		}
	}
	return e
}

// Detail 取表详情缓存。
func (c *Cache) Detail(connID, name string) (*model.TableDetail, bool) {
	c.mu.RLock()
	defer c.mu.RUnlock()
	m, ok := c.details[connID]
	if !ok {
		return nil, false
	}
	e, ok := m[name]
	if !ok || time.Since(e.fetchedAt) > DetailTTL {
		return nil, false
	}
	d := e.detail
	// 保证切片非 nil，前端可以直接读 length
	if d.Columns == nil {
		d.Columns = []model.ColumnInfo{}
	}
	if d.Partitions == nil {
		d.Partitions = []model.PartitionInfo{}
	}
	return &d, true
}

// PutDetail 写入表详情。
func (c *Cache) PutDetail(connID string, d *model.TableDetail) {
	if d == nil {
		return
	}
	if d.Columns == nil {
		d.Columns = []model.ColumnInfo{}
	}
	if d.Partitions == nil {
		d.Partitions = []model.PartitionInfo{}
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.details[connID] == nil {
		c.details[connID] = map[string]*detailEntry{}
	}
	c.details[connID][d.Name] = &detailEntry{detail: *d, fetchedAt: time.Now()}
}

// InvalidateTable 单表失效（导入数据、DDL 之后调用）。
func (c *Cache) InvalidateTable(connID, name string) {
	c.mu.Lock()
	if m, ok := c.details[connID]; ok {
		delete(m, name)
	}
	c.mu.Unlock()
}

// InvalidateConn 清空某连接的全部缓存（含磁盘文件）。
func (c *Cache) InvalidateConn(connID string) {
	c.mu.Lock()
	delete(c.tables, connID)
	delete(c.details, connID)
	c.mu.Unlock()
	_ = os.Remove(c.listPath(connID))
}

// Clear 清空所有缓存。
func (c *Cache) Clear() error {
	c.mu.Lock()
	c.tables = map[string]*TableEntry{}
	c.details = map[string]map[string]*detailEntry{}
	c.mu.Unlock()
	if err := os.RemoveAll(c.dir); err != nil && !os.IsNotExist(err) {
		return fmt.Errorf("清空缓存失败: %w", err)
	}
	return nil
}

// Age 缓存年龄；无缓存返回 -1。
func (c *Cache) Age(connID string) time.Duration {
	e, ok := c.TableList(connID)
	if !ok {
		return -1
	}
	return time.Since(e.FetchedAt)
}

// Info 缓存概况。
func (c *Cache) Info(connID string) Info {
	info := Info{ConnID: connID}
	e, ok := c.TableList(connID)
	if ok {
		info.Tables = len(e.Tables)
		info.FetchedAt = e.FetchedAt.Format("2006-01-02 15:04:05")
		info.AgeSeconds = int(time.Since(e.FetchedAt).Seconds())
	}
	if st, err := os.Stat(c.listPath(connID)); err == nil {
		info.FileBytes = st.Size()
	}
	c.mu.RLock()
	info.DetailCount = len(c.details[connID])
	c.mu.RUnlock()
	return info
}

// safeName 把任意字符串变成安全的文件名（表名/连接 ID 可能含特殊字符）。
func safeName(s string) string {
	if s == "" {
		return "empty"
	}
	enc := base64.RawURLEncoding.EncodeToString([]byte(s))
	if len(enc) > 64 {
		enc = enc[:64]
	}
	return strings.TrimRight(enc, "=")
}
