// Package importer 把本地 CSV/TSV 文件读成行流，供上传到 ODPS 表。
//
// 支持自动嗅探分隔符、UTF-8/GBK 编码，并对 BOM 做剥除处理；
// 读取全程流式，不会把整份文件读进内存。
package importer

import (
	"bufio"
	"bytes"
	"encoding/csv"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"unicode/utf8"

	"golang.org/x/text/encoding/simplifiedchinese"
	"golang.org/x/text/transform"
)

const sniffBytes = 64 << 10

// 候选分隔符，按优先级排列
var candidates = []string{",", "\t", ";", "|"}

// Options 解析方式。Delimiter/Encoding 为空时走自动嗅探。
type Options struct {
	Delimiter string
	HasHeader bool
	Encoding  string
}

// Preview 文件预览。
type Preview struct {
	Path      string
	Name      string
	Size      int64
	Delimiter string
	Encoding  string
	HasHeader bool
	Header    []string
	Rows      [][]string
	ScanLines int64
}

// Sniff 探测分隔符、编码与是否含表头。
func Sniff(path string) (Options, error) {
	f, err := os.Open(path)
	if err != nil {
		return Options{}, err
	}
	defer f.Close()

	buf := make([]byte, sniffBytes)
	n, err := io.ReadFull(f, buf)
	if err != nil && !errors.Is(err, io.ErrUnexpectedEOF) && !errors.Is(err, io.EOF) {
		return Options{}, err
	}
	head := buf[:n]

	enc := detectEncoding(head)
	text := decodeString(head, enc)
	// 只取完整行，避免最后半行影响判断
	if idx := strings.LastIndexByte(text, '\n'); idx > 0 {
		text = text[:idx]
	}

	delim := detectDelimiter(text)
	rows := splitLines(text, delim)

	return Options{
		Delimiter: delim,
		Encoding:  enc,
		HasHeader: detectHeader(rows),
	}, nil
}

// Inspect 读取文件开头若干行用于预览。opt 中为空的字段会被自动补全。
func Inspect(path string, opt Options, maxRows int) (*Preview, error) {
	if maxRows <= 0 {
		maxRows = 20
	}
	fi, err := os.Stat(path)
	if err != nil {
		return nil, err
	}

	r, err := Open(path, opt)
	if err != nil {
		return nil, err
	}
	defer r.Close()

	p := &Preview{
		Path:      path,
		Name:      filepath.Base(path),
		Size:      fi.Size(),
		Delimiter: r.opt.Delimiter,
		Encoding:  r.opt.Encoding,
		HasHeader: r.opt.HasHeader,
		Header:    r.Header(),
	}
	for len(p.Rows) < maxRows {
		row, err := r.Next()
		if err != nil {
			if errors.Is(err, io.EOF) {
				break
			}
			return nil, err
		}
		p.Rows = append(p.Rows, row)
	}
	p.ScanLines = int64(len(p.Rows))
	return p, nil
}

// countingReader 统计已读取的原始字节数，用于上传进度。
type countingReader struct {
	r io.Reader
	n int64
}

func (c *countingReader) Read(p []byte) (int, error) {
	n, err := c.r.Read(p)
	c.n += int64(n)
	return n, err
}

// Reader 流式读取，每次返回一行字段。
type Reader struct {
	file    *os.File
	csv     *csv.Reader
	opt     Options
	header  []string
	counted *countingReader
	size    int64
}

// Open 打开文件并按 opt 构造读取器。opt 为空的项会自动嗅探。
func Open(path string, opt Options) (*Reader, error) {
	auto, err := Sniff(path)
	if err != nil {
		return nil, err
	}
	if opt.Delimiter == "" {
		opt.Delimiter = auto.Delimiter
	}
	if opt.Encoding == "" || opt.Encoding == "auto" {
		opt.Encoding = auto.Encoding
	}
	// HasHeader 是布尔值，无法区分"未设置"，由调用方决定是否采用 auto.HasHeader

	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}

	counted := &countingReader{r: f}
	size := int64(0)
	if fi, err := f.Stat(); err == nil {
		size = fi.Size()
	}

	var src io.Reader = counted
	switch strings.ToLower(opt.Encoding) {
	case "gbk", "gb18030", "gb2312":
		src = transform.NewReader(src, simplifiedchinese.GBK.NewDecoder())
	default:
		src = stripBOM(src)
	}

	cr := csv.NewReader(bufio.NewReaderSize(src, 256<<10))
	cr.Comma = rune(opt.Delimiter[0])
	cr.FieldsPerRecord = -1 // 列数不齐的行不直接报错，交给上层判断
	cr.LazyQuotes = true
	cr.ReuseRecord = false

	r := &Reader{file: f, csv: cr, opt: opt, counted: counted, size: size}
	if opt.HasHeader {
		h, err := cr.Read()
		if err != nil && !errors.Is(err, io.EOF) {
			f.Close()
			return nil, fmt.Errorf("读取表头失败: %w", err)
		}
		for i := range h {
			h[i] = strings.TrimSpace(strings.TrimPrefix(h[i], "\ufeff"))
		}
		r.header = h
	}
	return r, nil
}

// Header 返回表头（无表头时为空）。
func (r *Reader) Header() []string { return r.header }

// Next 返回下一行字段，读到末尾返回 io.EOF。
func (r *Reader) Next() ([]string, error) {
	for {
		row, err := r.csv.Read()
		if err != nil {
			return nil, err
		}
		// 跳过完全空白的行，避免把空行当成一条记录写进去
		blank := true
		for _, c := range row {
			if strings.TrimSpace(c) != "" {
				blank = false
				break
			}
		}
		if blank {
			continue
		}
		return row, nil
	}
}

// Close 关闭文件。
func (r *Reader) Close() error { return r.file.Close() }

// Percent 返回按文件字节估算的读取进度（0-100）。
// bufio 会预读，进度可能略快于实际消费，调用方按上限 99 展示即可。
func (r *Reader) Percent() int {
	if r.size <= 0 || r.counted == nil {
		return 0
	}
	p := int(r.counted.n * 100 / r.size)
	if p > 99 {
		p = 99
	}
	if p < 0 {
		p = 0
	}
	return p
}

// ---------- 内部工具 ----------

func detectEncoding(head []byte) string {
	if bytes.HasPrefix(head, []byte{0xEF, 0xBB, 0xBF}) {
		return "utf-8"
	}
	if utf8.Valid(head) {
		return "utf-8"
	}
	return "gbk"
}

func decodeString(head []byte, enc string) string {
	switch strings.ToLower(enc) {
	case "gbk", "gb18030", "gb2312":
		out, err := simplifiedchinese.GBK.NewDecoder().Bytes(head)
		if err == nil {
			return string(out)
		}
		return string(head)
	default:
		return strings.TrimPrefix(string(head), "\ufeff")
	}
}

// detectDelimiter 选让各行字段数最稳定且最多的分隔符。
func detectDelimiter(text string) string {
	lines := make([]string, 0, 20)
	for _, ln := range strings.Split(text, "\n") {
		ln = strings.TrimRight(ln, "\r")
		if strings.TrimSpace(ln) == "" {
			continue
		}
		lines = append(lines, ln)
		if len(lines) >= 20 {
			break
		}
	}
	if len(lines) == 0 {
		return ","
	}

	best := ","
	bestScore := -1
	for _, d := range candidates {
		counts := make(map[int]int)
		for _, ln := range lines {
			n := len(strings.Split(ln, d))
			if n > 1 {
				counts[n]++
			}
		}
		if len(counts) == 0 {
			continue
		}
		// 出现次数最多的字段数，乘以字段数得到"信息量"
		mode, freq := 0, 0
		for n, c := range counts {
			if c > freq || (c == freq && n > mode) {
				mode, freq = n, c
			}
		}
		score := freq*100 + mode
		if score > bestScore {
			bestScore, best = score, d
		}
	}
	return best
}

func splitLines(text, delim string) [][]string {
	var rows [][]string
	for _, ln := range strings.Split(text, "\n") {
		ln = strings.TrimRight(ln, "\r")
		if strings.TrimSpace(ln) == "" {
			continue
		}
		rows = append(rows, strings.Split(ln, delim))
		if len(rows) >= 5 {
			break
		}
	}
	return rows
}

// detectHeader 判断首行是否为表头：表头通常是文本，而数据行会有数字。
func detectHeader(rows [][]string) bool {
	if len(rows) == 0 {
		return false
	}
	if len(rows) == 1 {
		// 只有一行，按有表头处理更符合直觉（用户多半导出带标题）
		return true
	}
	first, data := rows[0], rows[1:]

	numericFirst := 0
	for _, c := range first {
		if looksNumeric(c) {
			numericFirst++
		}
	}
	if len(first) > 0 && numericFirst*2 >= len(first) {
		return false
	}

	numericData := 0
	total := 0
	for _, row := range data {
		for _, c := range row {
			total++
			if looksNumeric(c) {
				numericData++
			}
		}
	}
	// 数据行里出现了数字，而首行没有 → 首行是表头
	return total > 0 && numericData > 0 && numericFirst == 0
}

func looksNumeric(s string) bool {
	s = strings.TrimSpace(s)
	if s == "" {
		return false
	}
	dot, digit := false, false
	for i, c := range s {
		switch {
		case c >= '0' && c <= '9':
			digit = true
		case c == '.' && !dot:
			dot = true
		case (c == '-' || c == '+') && i == 0:
		default:
			return false
		}
	}
	return digit
}

// stripBOM 去掉 UTF-8 BOM，否则首列名会带上不可见字符导致列匹配失败。
func stripBOM(r io.Reader) io.Reader {
	br := bufio.NewReaderSize(r, 64<<10)
	if b, err := br.Peek(3); err == nil && bytes.Equal(b, []byte{0xEF, 0xBB, 0xBF}) {
		_, _ = br.Discard(3)
	}
	return br
}
