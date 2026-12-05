// Package store 负责本地配置持久化：连接、SQL 库、执行历史、收藏与设置。
// 全部数据落在一个 JSON 文件里，写入采用临时文件 + 重命名，避免半截文件。
package store

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"

	"OdpsPilot/internal/model"
	"OdpsPilot/internal/securebox"
)

// Record 是持久化的连接记录，AccessKey 为密文。
type Record struct {
	ID         string `json:"id"`
	Name       string `json:"name"`
	Project    string `json:"project"`
	Endpoint   string `json:"endpoint"`
	TunnelHost string `json:"tunnelHost,omitempty"`
	AccessID   string `json:"accessId"`
	AccessKey  string `json:"accessKey,omitempty"`
	Desc       string `json:"desc"`
	Mock       bool   `json:"mock"`
	Status     string `json:"status"`
	LastTested string `json:"lastTestedAt"`
	LastError  string `json:"lastError"`
}

type state struct {
	Version      int                  `json:"version"`
	Connections  []Record             `json:"connections"`
	ActiveConnID string               `json:"activeConnId"`
	Settings     model.Settings       `json:"settings"`
	SQLFiles     []model.SQLFile      `json:"sqlFiles"`
	Folders      []string             `json:"folders"`
	Favorites    []string             `json:"favorites"`
	History      []model.HistoryEntry `json:"history"`
}

// Store 线程安全的配置仓库。
type Store struct {
	mu   sync.RWMutex
	dir  string
	file string
	box  *securebox.Box
	data state
	// ptimer 延迟落盘计时器（persistLater 用），高频写入合并成一次 I/O
	ptimer *time.Timer
}

// Open 加载配置，不存在时写入一份空配置（不预置任何示例数据）。
func Open(dir string) (*Store, error) {
	box, err := securebox.Open(dir)
	if err != nil {
		return nil, err
	}
	s := &Store{dir: dir, file: filepath.Join(dir, "config.json"), box: box}
	raw, err := os.ReadFile(s.file)
	switch {
	case err == nil:
		if err := json.Unmarshal(raw, &s.data); err != nil {
			return nil, fmt.Errorf("配置文件损坏: %w", err)
		}
		s.normalize()
	case errors.Is(err, os.ErrNotExist):
		s.data = emptyState()
		if err := s.persist(); err != nil {
			return nil, err
		}
	default:
		return nil, fmt.Errorf("读取配置失败: %w", err)
	}
	s.pruneHistory()
	if n := s.resetLiveStatus(); n > 0 {
		// 内存改完还要落盘：否则 config.json 里留着 connected，
		// 导出配置、手工看文件都还是旧状态，下次启动又要再重置一遍。
		if err := s.persist(); err != nil {
			log.Printf("[store] 重置连接状态后写盘失败: %v", err)
		}
	}
	return s, nil
}

// resetLiveStatus 清掉「已连接」这个实时状态。
// status 里的 connected 表示本次进程里有活的客户端并且确实通过信；进程刚启动时
// 一个客户端都没有，上次退出前存的 connected 已经不成立，继续显示「已连接」就是谎报。
// 所以启动时统一退回 unknown（未测试）。disconnected 保留 —— 那是用户主动断开的，
// 重启后同样没有客户端，状态和事实一致；error 也保留，它带 lastTestedAt 可追溯。
// 返回被重置的条数，调用方据此决定要不要落盘。
func (s *Store) resetLiveStatus() int {
	reset := 0
	for i := range s.data.Connections {
		if s.data.Connections[i].Status == "connected" {
			s.data.Connections[i].Status = "unknown"
			reset++
		}
	}
	if reset > 0 {
		log.Printf("[store] 启动时把 %d 条连接的「已连接」重置为未测试", reset)
	}
	return reset
}

// Dir 返回数据目录。
func (s *Store) Dir() string { return s.dir }

func (s *Store) normalize() {
	if s.data.Version < 1 {
		s.data.Version = 1
	}
	// v2：引入表元数据缓存，给老配置补默认值（只在升级时补，之后尊重用户选择）
	if s.data.Version < 2 {
		s.data.Settings.MetaCacheEnabled = true
		if s.data.Settings.MetaAutoRefreshMin <= 0 {
			s.data.Settings.MetaAutoRefreshMin = 30
		}
		s.data.Version = 2
	}
	// v3：查询默认补 LIMIT 1000，避免 SELECT * 一跑就是几十万行（0 表示不补）
	if s.data.Version < 3 {
		if s.data.Settings.DefaultLimit <= 0 {
			s.data.Settings.DefaultLimit = 1000
		}
		s.data.Version = 3
	}
	if s.data.Settings.Theme == "" {
		s.data.Settings.Theme = "sky"
	}
	if s.data.Settings.HistoryKeepDays <= 0 {
		s.data.Settings.HistoryKeepDays = 30
	}
	if s.data.Settings.AutoRefreshSec <= 0 {
		s.data.Settings.AutoRefreshSec = 10
	}
	if s.data.Settings.MaxDisplayRows <= 0 {
		s.data.Settings.MaxDisplayRows = 5000
	}
	if s.data.Folders == nil {
		s.data.Folders = []string{"日常查询", "报表脚本", "运维排查"}
	}
	if s.data.Connections == nil {
		s.data.Connections = []Record{}
	}
	if s.data.SQLFiles == nil {
		s.data.SQLFiles = []model.SQLFile{}
	}
	if s.data.History == nil {
		s.data.History = []model.HistoryEntry{}
	}
	if s.data.Favorites == nil {
		s.data.Favorites = []string{}
	}
	if s.data.ActiveConnID == "" && len(s.data.Connections) > 0 {
		s.data.ActiveConnID = s.data.Connections[0].ID
	}
}

func (s *Store) persist() error {
	raw, err := json.MarshalIndent(s.data, "", "  ")
	if err != nil {
		return err
	}
	tmp := s.file + ".tmp"
	if err := os.WriteFile(tmp, raw, 0o600); err != nil {
		return fmt.Errorf("写入配置失败: %w", err)
	}
	if err := os.Rename(tmp, s.file); err != nil {
		return fmt.Errorf("保存配置失败: %w", err)
	}
	return nil
}

// Persist 在持锁外调用，供修改后落盘。
func (s *Store) Persist() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.persist()
}

// persistLater 延迟合并落盘：历史记录这类高频写入（每跑一条 SQL 一次）
// 没必要每次都全量重写文件，2 秒内的多次修改合并成一次 I/O。
// 必须在持有 s.mu 时调用。
func (s *Store) persistLater() {
	if s.ptimer != nil {
		s.ptimer.Stop()
	}
	s.ptimer = time.AfterFunc(2*time.Second, func() {
		s.mu.Lock()
		defer s.mu.Unlock()
		_ = s.persist()
	})
}

// Close 停掉延迟落盘计时器，把尚未写盘的修改立即落盘。退出前调用。
func (s *Store) Close() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.ptimer != nil {
		s.ptimer.Stop()
		s.ptimer = nil
	}
	return s.persist()
}

// NewID 生成短 ID。
func NewID(prefix string) string {
	b := make([]byte, 6)
	if _, err := rand.Read(b); err != nil {
		return fmt.Sprintf("%s%d", prefix, time.Now().UnixNano())
	}
	return prefix + hex.EncodeToString(b)
}

// ---------------- 连接 ----------------

// Connections 返回连接记录副本。
func (s *Store) Connections() []Record {
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := make([]Record, len(s.data.Connections))
	copy(out, s.data.Connections)
	return out
}

// Connection 按 ID 查询。
func (s *Store) Connection(id string) (Record, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	for _, c := range s.data.Connections {
		if c.ID == id {
			return c, true
		}
	}
	return Record{}, false
}

// ActiveConnection 返回当前激活连接。
func (s *Store) ActiveConnection() (Record, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	for _, c := range s.data.Connections {
		if c.ID == s.data.ActiveConnID {
			return c, true
		}
	}
	if len(s.data.Connections) > 0 {
		return s.data.Connections[0], true
	}
	return Record{}, false
}

// Secret 解密连接密钥。
func (s *Store) Secret(rec Record) (string, error) {
	return s.box.Decrypt(rec.AccessKey)
}

// UpsertConnection 新建或更新连接，返回保存后的记录。
func (s *Store) UpsertConnection(in model.ConnectionInput) (Record, error) {
	name := strings.TrimSpace(in.Name)
	if name == "" {
		return Record{}, errors.New("连接名称不能为空")
	}
	if !in.Mock {
		if strings.TrimSpace(in.Project) == "" {
			return Record{}, errors.New("Project 不能为空")
		}
		if strings.TrimSpace(in.Endpoint) == "" {
			return Record{}, errors.New("Endpoint 不能为空")
		}
		if strings.TrimSpace(in.AccessID) == "" {
			return Record{}, errors.New("AccessId 不能为空")
		}
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	idx := -1
	for i := range s.data.Connections {
		if s.data.Connections[i].ID == in.ID && in.ID != "" {
			idx = i
			break
		}
	}
	rec := Record{
		Name:       name,
		Project:    strings.TrimSpace(in.Project),
		Endpoint:   strings.TrimSpace(in.Endpoint),
		TunnelHost: strings.TrimSpace(in.TunnelHost),
		AccessID:   strings.TrimSpace(in.AccessID),
		Desc:       strings.TrimSpace(in.Desc),
		Mock:       in.Mock,
		Status:     "unknown",
	}
	if rec.Mock {
		rec.Project = fallback(rec.Project, "mock")
		rec.Endpoint = fallback(rec.Endpoint, "local")
		rec.AccessID = fallback(rec.AccessID, "local_test")
		rec.Status = "connected"
	}

	if idx >= 0 {
		old := s.data.Connections[idx]
		rec.ID = old.ID
		rec.Status = old.Status
		rec.LastTested = old.LastTested
		rec.LastError = old.LastError
		// stale 表示这次编辑动过连通性相关的字段，旧的测试结论一律作废
		stale := false
		// 未填新密钥时沿用旧密文
		if strings.TrimSpace(in.AccessKey) == "" {
			rec.AccessKey = old.AccessKey
		} else {
			enc, err := s.box.Encrypt(strings.TrimSpace(in.AccessKey))
			if err != nil {
				return Record{}, err
			}
			rec.AccessKey = enc
			stale = true
		}
		// 连接参数改过（项目 / Endpoint / 隧道 / AccessId），之前的连通性结论就不算数了，
		// 否则改完配置还挂着「已连接」，等下一次真实失败才发现。
		if rec.Project != old.Project || rec.Endpoint != old.Endpoint ||
			rec.TunnelHost != old.TunnelHost || rec.AccessID != old.AccessID ||
			rec.Mock != old.Mock {
			stale = true
		}
		// 换密钥和改参数一样，都要把状态、最后测试时间、错误一起清掉。
		// 只清状态不清时间会留下「未测试」配一个旧时间的自相矛盾卡片。
		if stale {
			rec.Status = "unknown"
			rec.LastTested = ""
			rec.LastError = ""
		}
		s.data.Connections[idx] = rec
	} else {
		rec.ID = NewID("c")
		if in.AccessKey != "" {
			enc, err := s.box.Encrypt(strings.TrimSpace(in.AccessKey))
			if err != nil {
				return Record{}, err
			}
			rec.AccessKey = enc
		}
		s.data.Connections = append(s.data.Connections, rec)
		if s.data.ActiveConnID == "" {
			s.data.ActiveConnID = rec.ID
		}
	}
	if err := s.persist(); err != nil {
		return Record{}, err
	}
	return rec, nil
}

// DeleteConnection 删除连接。
func (s *Store) DeleteConnection(id string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := s.data.Connections[:0]
	for _, c := range s.data.Connections {
		if c.ID != id {
			out = append(out, c)
		}
	}
	if len(out) == len(s.data.Connections) {
		return errors.New("连接不存在")
	}
	s.data.Connections = out
	if s.data.ActiveConnID == id {
		s.data.ActiveConnID = ""
		if len(out) > 0 {
			s.data.ActiveConnID = out[0].ID
		}
	}
	return s.persist()
}

// SetConnectionStatus 记录连通性测试结果。
func (s *Store) SetConnectionStatus(id, status, errMsg string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for i := range s.data.Connections {
		if s.data.Connections[i].ID == id {
			s.data.Connections[i].Status = status
			s.data.Connections[i].LastError = errMsg
			s.data.Connections[i].LastTested = time.Now().Format("2006-01-02 15:04")
			break
		}
	}
	_ = s.persist()
}

// MarkDisconnected 标记连接已断开：只改状态，不动「最后测试」时间。
// 断开只是本地释放资源，配置仍在，下次使用会自动重连。
func (s *Store) MarkDisconnected(id string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for i := range s.data.Connections {
		if s.data.Connections[i].ID == id {
			s.data.Connections[i].Status = "disconnected"
			s.data.Connections[i].LastError = ""
			break
		}
	}
	_ = s.persist()
}

// SetActive 切换当前连接。
func (s *Store) SetActive(id string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	found := false
	for _, c := range s.data.Connections {
		if c.ID == id {
			found = true
			break
		}
	}
	if !found {
		return errors.New("连接不存在")
	}
	s.data.ActiveConnID = id
	return s.persist()
}

// ---------------- SQL 库 ----------------

// SQLFiles 返回脚本副本。
func (s *Store) SQLFiles() []model.SQLFile {
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := make([]model.SQLFile, len(s.data.SQLFiles))
	copy(out, s.data.SQLFiles)
	return out
}

// Folders 返回目录列表。
func (s *Store) Folders() []string {
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := make([]string, len(s.data.Folders))
	copy(out, s.data.Folders)
	return out
}

// AddFolder 新建目录。
func (s *Store) AddFolder(name string) error {
	name = strings.TrimSpace(name)
	if name == "" {
		return errors.New("目录名不能为空")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, f := range s.data.Folders {
		if f == name {
			return errors.New("目录已存在")
		}
	}
	s.data.Folders = append(s.data.Folders, name)
	return s.persist()
}

// DeleteFolder 删除目录，目录下的脚本移到「未分类」。
func (s *Store) DeleteFolder(name string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	idx := -1
	for i, f := range s.data.Folders {
		if f == name {
			idx = i
			break
		}
	}
	if idx < 0 {
		return errors.New("目录不存在")
	}
	s.data.Folders = append(s.data.Folders[:idx], s.data.Folders[idx+1:]...)
	for i := range s.data.SQLFiles {
		if s.data.SQLFiles[i].Folder == name {
			s.data.SQLFiles[i].Folder = "未分类"
		}
	}
	return s.persist()
}

// SaveSQLFile 新建或更新脚本。
func (s *Store) SaveSQLFile(f model.SQLFile) (model.SQLFile, error) {
	name := strings.TrimSpace(f.Name)
	if name == "" {
		return model.SQLFile{}, errors.New("文件名不能为空")
	}
	if !strings.HasSuffix(strings.ToLower(name), ".sql") {
		name += ".sql"
	}
	now := time.Now().Format("2006-01-02 15:04:05")
	s.mu.Lock()
	defer s.mu.Unlock()

	if f.ID != "" {
		for i := range s.data.SQLFiles {
			if s.data.SQLFiles[i].ID == f.ID {
				s.data.SQLFiles[i].Name = name
				s.data.SQLFiles[i].Folder = fallback(f.Folder, "未分类")
				s.data.SQLFiles[i].Desc = f.Desc
				s.data.SQLFiles[i].Content = f.Content
				s.data.SQLFiles[i].UpdatedAt = now
				err := s.persist()
				return s.data.SQLFiles[i], err
			}
		}
	}
	f.ID = NewID("f")
	f.Name = name
	f.Folder = fallback(f.Folder, "未分类")
	f.CreatedAt = now
	f.UpdatedAt = now
	s.data.SQLFiles = append([]model.SQLFile{f}, s.data.SQLFiles...)
	return f, s.persist()
}

// DeleteSQLFile 删除脚本。
func (s *Store) DeleteSQLFile(id string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := s.data.SQLFiles[:0]
	found := false
	for _, f := range s.data.SQLFiles {
		if f.ID == id {
			found = true
			continue
		}
		out = append(out, f)
	}
	if !found {
		return errors.New("脚本不存在")
	}
	s.data.SQLFiles = out
	return s.persist()
}

// ---------------- 历史 ----------------

// History 返回历史副本（按时间倒序）。
func (s *Store) History() []model.HistoryEntry {
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := make([]model.HistoryEntry, len(s.data.History))
	copy(out, s.data.History)
	sort.SliceStable(out, func(i, j int) bool { return out[i].StartedAt > out[j].StartedAt })
	return out
}

// AddHistory 追加历史并裁剪。落盘走延迟合并，避免每次执行都全量重写配置文件。
func (s *Store) AddHistory(e model.HistoryEntry) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.data.History = append([]model.HistoryEntry{e}, s.data.History...)
	s.pruneHistoryLocked()
	s.persistLater()
}

// ClearHistory 清空历史。connID 非空时只清该连接的记录，
// 界面按当前数据仓展示时「清空」也应只作用于该仓，不能顺手把别的仓一起抹掉。
func (s *Store) ClearHistory(connID string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if connID == "" {
		s.data.History = []model.HistoryEntry{}
	} else {
		out := s.data.History[:0]
		for _, h := range s.data.History {
			if h.ConnID != connID {
				out = append(out, h)
			}
		}
		s.data.History = out
	}
	return s.persist()
}

// DeleteHistory 删除单条。
func (s *Store) DeleteHistory(id string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := s.data.History[:0]
	for _, h := range s.data.History {
		if h.ID != id {
			out = append(out, h)
		}
	}
	s.data.History = out
	return s.persist()
}

func (s *Store) pruneHistory() {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.pruneHistoryLocked() {
		_ = s.persist()
	}
}

func (s *Store) pruneHistoryLocked() bool {
	days := s.data.Settings.HistoryKeepDays
	if days <= 0 {
		days = 30
	}
	cut := time.Now().AddDate(0, 0, -days).Format("2006-01-02")
	out := s.data.History[:0]
	for _, h := range s.data.History {
		if len(h.StartedAt) >= 10 && h.StartedAt[:10] >= cut {
			out = append(out, h)
		}
	}
	changed := len(out) != len(s.data.History)
	if len(out) > 1000 {
		out = out[:1000]
		changed = true
	}
	s.data.History = out
	return changed
}

// ---------------- 设置 / 收藏 ----------------

// Settings 返回设置副本。
func (s *Store) Settings() model.Settings {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.data.Settings
}

// SaveSettings 覆盖设置。
func (s *Store) SaveSettings(in model.Settings) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.data.Settings = in
	if s.data.Settings.HistoryKeepDays <= 0 {
		s.data.Settings.HistoryKeepDays = 30
	}
	if s.data.Settings.AutoRefreshSec <= 0 {
		s.data.Settings.AutoRefreshSec = 10
	}
	if s.data.Settings.MaxDisplayRows <= 0 {
		s.data.Settings.MaxDisplayRows = 5000
	}
	return s.persist()
}

// ActiveConnID 返回激活连接 ID。
func (s *Store) ActiveConnID() string {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.data.ActiveConnID
}

// Favorites 返回收藏表。
func (s *Store) Favorites() []string {
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := make([]string, len(s.data.Favorites))
	copy(out, s.data.Favorites)
	return out
}

// ToggleFavorite 切换收藏并返回新状态。
func (s *Store) ToggleFavorite(name string) (bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for i, f := range s.data.Favorites {
		if f == name {
			s.data.Favorites = append(s.data.Favorites[:i], s.data.Favorites[i+1:]...)
			return false, s.persist()
		}
	}
	s.data.Favorites = append(s.data.Favorites, name)
	return true, s.persist()
}

func fallback(v, def string) string {
	if strings.TrimSpace(v) == "" {
		return def
	}
	return v
}

// emptyState 生成首次运行的空状态：不预置任何连接、脚本、收藏或历史，
// 界面各处的示例数据一律不带进发布包。
func emptyState() state {
	return state{
		Version:      3,
		Connections:  []Record{},
		ActiveConnID: "",
		Settings: model.Settings{
			Theme:              "sky",
			HistoryKeepDays:    30,
			AutoRefreshSec:     10,
			MaxDisplayRows:     5000,
			ConfirmDestructive: true,
			MetaCacheEnabled:   true,
			MetaAutoRefreshMin: 30,
			DefaultLimit:       1000,
		},
		SQLFiles:  []model.SQLFile{},
		Folders:   []string{},
		Favorites: []string{},
		History:   []model.HistoryEntry{},
	}
}
