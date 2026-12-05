package engine

import (
	"fmt"
	"sync"

	"OdpsPilot/internal/store"
)

// Pool 按连接懒加载数据源并缓存，配置变更时失效。
type Pool struct {
	st      *store.Store
	mu      sync.Mutex
	sources map[string]DataSource
}

// NewPool 创建数据源池。
func NewPool(st *store.Store) *Pool {
	return &Pool{st: st, sources: map[string]DataSource{}}
}

// Get 获取（必要时创建）指定连接的数据源。
func (p *Pool) Get(connID string) (DataSource, error) {
	p.mu.Lock()
	if src, ok := p.sources[connID]; ok {
		p.mu.Unlock()
		return src, nil
	}
	p.mu.Unlock()

	rec, ok := p.st.Connection(connID)
	if !ok {
		return nil, fmt.Errorf("连接不存在或已删除")
	}

	var (
		src DataSource
		err error
	)
	if rec.Mock {
		src = NewMockSource(rec.ID, rec.Name)
	} else {
		secret, derr := p.st.Secret(rec)
		if derr != nil {
			return nil, derr
		}
		src, err = NewODPSSource(rec.ID, rec.Name, rec.Project, rec.Endpoint, rec.TunnelHost, rec.AccessID, secret)
		if err != nil {
			return nil, err
		}
	}

	// 并发创建时以先写入者为准，其余关闭
	p.mu.Lock()
	if existing, ok := p.sources[connID]; ok {
		p.mu.Unlock()
		src.Close()
		return existing, nil
	}
	p.sources[connID] = src
	p.mu.Unlock()

	// 这里不改连接状态：建客户端只是本地动作，不代表网络通；
	// 而且元数据定时刷新、运行中作业轮询这类后台调用也会走到这里，
	// 之前在这里把 disconnected 改回 connected，用户明明断开了，过一会儿自己又变「已连接」。
	// 状态只在用户显式动作成功后才更新（测试连接、提交查询）。
	return src, nil
}

// Invalidate 关闭并移除某连接的缓存数据源。
func (p *Pool) Invalidate(connID string) {
	p.mu.Lock()
	src, ok := p.sources[connID]
	delete(p.sources, connID)
	p.mu.Unlock()
	if ok && src != nil {
		src.Close()
	}
}

// CloseAll 退出时清理。
func (p *Pool) CloseAll() {
	p.mu.Lock()
	list := make([]DataSource, 0, len(p.sources))
	for _, s := range p.sources {
		list = append(list, s)
	}
	p.sources = map[string]DataSource{}
	p.mu.Unlock()
	for _, s := range list {
		s.Close()
	}
}
