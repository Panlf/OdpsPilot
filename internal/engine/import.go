package engine

import (
	"context"
	"errors"
	"fmt"
	"io"
	"strings"
	"time"

	"OdpsPilot/internal/importer"
	"OdpsPilot/internal/model"

	"github.com/aliyun/aliyun-odps-go-sdk/odps/tunnel"
)

// ImportTable 把本地 CSV/TSV 文件通过 Tunnel 写入目标表。
// 分区表必须指定分区；默认追加，Overwrite 为真时覆盖目标分区（非分区表即整表）。
func (s *odpsSource) ImportTable(ctx context.Context, req model.ImportRequest, p Progress, log LogSink) (*model.ImportResult, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if p == nil {
		p = func(string, int, string) {}
	}

	started := time.Now()
	tableName := strings.TrimSpace(req.Table)
	if tableName == "" {
		return nil, errors.New("未指定目标表")
	}

	p("读取表结构", 2, "正在获取 "+tableName+" 的列定义")
	tbl := s.ins.Table(tableName)
	if err := tbl.Load(); err != nil {
		return nil, fmt.Errorf("读取表 %s 失败: %w", tableName, err)
	}
	sch := tbl.Schema()

	columns := make([]importer.Column, 0, len(sch.Columns))
	for _, c := range sch.Columns {
		columns = append(columns, importer.Column{Name: c.Name, Type: typeName(c.Type)})
	}
	if len(columns) == 0 {
		return nil, fmt.Errorf("表 %s 没有普通列，无法导入", tableName)
	}

	partitioned := len(sch.PartitionColumns) > 0
	part := strings.TrimSpace(req.Partition)
	if partitioned && part == "" {
		return nil, errors.New("目标表是分区表，请填写分区值（例如 dt=20261129）")
	}
	if !partitioned && part != "" {
		return nil, errors.New("目标表不是分区表，不需要填写分区")
	}

	p("解析文件", 5, "打开本地文件")
	rd, err := importer.Open(req.Path, importer.Options{
		Delimiter: req.Options.Delimiter,
		Encoding:  req.Options.Encoding,
		HasHeader: req.Options.HasHeader,
	})
	if err != nil {
		return nil, fmt.Errorf("打开文件失败: %w", err)
	}
	defer rd.Close()

	order, err := resolveOrder(columns, rd.Header(), req.Columns, req.Options.HasHeader)
	if err != nil {
		return nil, err
	}

	tu := tunnel.NewTunnel(s.ins, s.tunnel)
	var opts []tunnel.Option
	if partitioned {
		opts = append(opts, tunnel.SessionCfg.WithPartitionKey(part))
	}
	if req.CreatePartition {
		opts = append(opts, tunnel.SessionCfg.WithCreatePartition())
	}
	if req.Overwrite {
		opts = append(opts, tunnel.SessionCfg.Overwrite())
	}

	p("创建会话", 7, "申请 Tunnel 上传会话")
	session, err := tu.CreateUploadSession(s.project, tableName, opts...)
	if err != nil {
		return nil, fmt.Errorf("创建上传会话失败: %w", err)
	}
	writer, err := session.OpenRecordWriter(0)
	if err != nil {
		return nil, fmt.Errorf("打开写入器失败: %w", err)
	}

	var rows int64
	lastPct := 0
	fail := func(err error) (*model.ImportResult, error) {
		// 未提交的会话会由服务端自动过期，不产生脏数据
		_ = writer.Close()
		return nil, err
	}

	for {
		if err := ctx.Err(); err != nil {
			return fail(err)
		}
		fields, err := rd.Next()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return fail(fmt.Errorf("第 %d 行解析失败: %w", rows+1, err))
		}

		row := make([]string, len(columns))
		for i, src := range order {
			if src >= 0 && src < len(fields) {
				row[i] = fields[src]
			}
		}
		rec, err := importer.BuildRecord(columns, row)
		if err != nil {
			return fail(fmt.Errorf("第 %d 行：%w", rows+1, err))
		}
		if err := writer.Write(rec); err != nil {
			return fail(fmt.Errorf("第 %d 行写入失败: %w", rows+1, err))
		}
		rows++

		if pct := rd.Percent(); pct > lastPct+3 {
			lastPct = pct
			p("写入数据", 8+pct*87/100, fmt.Sprintf("已写入 %d 行", rows))
		}
	}

	if rows == 0 {
		_ = writer.Close()
		return nil, errors.New("文件里没有可导入的数据行")
	}

	p("提交", 96, fmt.Sprintf("提交 %d 行", rows))
	if err := writer.Close(); err != nil {
		return nil, fmt.Errorf("关闭写入器失败: %w", err)
	}
	if err := session.Commit([]int{0}); err != nil {
		return nil, fmt.Errorf("提交失败: %w", err)
	}

	elapsed := time.Since(started).Milliseconds()
	msg := fmt.Sprintf("已写入 %d 行，耗时 %.1fs", rows, float64(elapsed)/1000)
	p("完成", 100, msg)
	if log != nil {
		log(model.LogLine{Level: "SUCCESS", Text: fmt.Sprintf("导入 %s%s 完成：%s", tableName, partLabel(part), msg)})
	}
	return &model.ImportResult{
		Table:     tableName,
		Rows:      rows,
		ElapsedMs: elapsed,
		Partition: part,
		Message:   msg,
	}, nil
}

func partLabel(p string) string {
	if p == "" {
		return ""
	}
	return " 分区 " + p
}

// resolveOrder 计算「目标列 → 文件字段下标」的映射，-1 表示该列没有来源（补 NULL）。
// mapping 非空时按用户指定的「文件列 → 目标列名」映射；否则按表头列名匹配，再退化到按位置。
func resolveOrder(cols []importer.Column, header, mapping []string, hasHeader bool) ([]int, error) {
	idxOf := make(map[string]int, len(cols))
	for i, c := range cols {
		idxOf[strings.ToLower(c.Name)] = i
	}

	order := make([]int, len(cols))
	for i := range order {
		order[i] = -1
	}

	if len(mapping) > 0 {
		for src, target := range mapping {
			t := strings.TrimSpace(target)
			if t == "" {
				continue
			}
			di, ok := idxOf[strings.ToLower(t)]
			if !ok {
				return nil, fmt.Errorf("目标表里没有列 %s", t)
			}
			if order[di] >= 0 {
				return nil, fmt.Errorf("列 %s 被重复映射", t)
			}
			order[di] = src
		}
		return order, nil
	}

	if hasHeader && len(header) > 0 {
		matched := 0
		for src, h := range header {
			name := strings.ToLower(strings.TrimSpace(h))
			di, ok := idxOf[name]
			if !ok {
				continue
			}
			if order[di] >= 0 {
				continue
			}
			order[di] = src
			matched++
		}
		if matched == 0 {
			return nil, errors.New("表头与目标表的列名都不匹配，请手动指定列的对应关系")
		}
		return order, nil
	}

	// 无表头：按位置顺序对应
	n := len(cols)
	if hasHeader {
		// 声明了表头却没读到，说明文件是空的
		return nil, errors.New("文件没有读取到表头")
	}
	for i := 0; i < n; i++ {
		order[i] = i
	}
	return order, nil
}
