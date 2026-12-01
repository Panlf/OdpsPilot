package importer

import (
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/aliyun/aliyun-odps-go-sdk/odps/data"
)

// Column 目标表的一列。
type Column struct {
	Name string
	Type string // ODPS 类型字符串，可带参数，如 decimal(18,2)、varchar(64)
}

// 常见的时间写法，导入时统一归一化到 ODPS 要求的格式
var timeLayouts = []string{
	"2006-01-02 15:04:05",
	"2006-01-02 15:04:05.000",
	"2006-01-02 15:04:05.000000",
	"2006/01/02 15:04:05",
	"2006-01-02T15:04:05Z07:00",
	"2006-01-02T15:04:05",
	"2006-01-02 15:04",
	"2006-01-02",
	"2006/01/02",
	"20060102150405",
	"20060102",
}

// Convert 把文本值转换成 ODPS 数据值。
// 空字符串视为 NULL；非字符串类型下的 "null"/"NULL"/"\N" 也视为 NULL。
func Convert(raw, odpsType string) (data.Data, error) {
	base, args := parseType(odpsType)
	v := strings.TrimSpace(raw)

	isString := base == "string" || base == "varchar" || base == "char"
	if v == "" {
		return data.Null, nil
	}
	if !isString && (strings.EqualFold(v, "null") || v == `\N`) {
		return data.Null, nil
	}

	switch base {
	case "string", "varchar", "char":
		return data.String(v), nil

	case "bigint":
		n, err := strconv.ParseInt(v, 10, 64)
		if err != nil {
			return nil, fmt.Errorf("%q 不是合法 BIGINT", raw)
		}
		return data.BigInt(n), nil

	case "int":
		n, err := strconv.ParseInt(v, 10, 32)
		if err != nil {
			return nil, fmt.Errorf("%q 不是合法 INT", raw)
		}
		return data.Int(int32(n)), nil

	case "smallint":
		n, err := strconv.ParseInt(v, 10, 16)
		if err != nil {
			return nil, fmt.Errorf("%q 不是合法 SMALLINT", raw)
		}
		return data.SmallInt(int16(n)), nil

	case "tinyint":
		n, err := strconv.ParseInt(v, 10, 8)
		if err != nil {
			return nil, fmt.Errorf("%q 不是合法 TINYINT", raw)
		}
		return data.TinyInt(int8(n)), nil

	case "double":
		f, err := strconv.ParseFloat(v, 64)
		if err != nil {
			return nil, fmt.Errorf("%q 不是合法 DOUBLE", raw)
		}
		return data.Double(f), nil

	case "float":
		f, err := strconv.ParseFloat(v, 32)
		if err != nil {
			return nil, fmt.Errorf("%q 不是合法 FLOAT", raw)
		}
		return data.Float(float32(f)), nil

	case "boolean":
		switch strings.ToLower(v) {
		case "true", "1", "t", "yes", "y", "是":
			return data.Bool(true), nil
		case "false", "0", "f", "no", "n", "否":
			return data.Bool(false), nil
		}
		return nil, fmt.Errorf("%q 不是合法 BOOLEAN（用 true/false 或 1/0）", raw)

	case "decimal":
		precision, scale := 38, 18
		if len(args) >= 1 {
			precision = args[0]
		}
		if len(args) >= 2 {
			scale = args[1]
		}
		d := data.NewDecimal(precision, scale, v)
		if d == nil {
			return nil, fmt.Errorf("%q 不是合法 DECIMAL(%d,%d)", raw, precision, scale)
		}
		return d, nil

	case "datetime":
		t, err := parseTime(v)
		if err != nil {
			return nil, err
		}
		return data.DateTime(t), nil

	case "date":
		t, err := parseTime(v)
		if err != nil {
			return nil, err
		}
		return data.Date(time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, time.UTC)), nil

	case "timestamp":
		t, err := parseTime(v)
		if err != nil {
			return nil, err
		}
		return data.Timestamp(t), nil

	case "timestamp_ntz":
		t, err := parseTime(v)
		if err != nil {
			return nil, err
		}
		return data.TimestampNtz(t), nil

	case "binary":
		return data.Binary([]byte(v)), nil

	default:
		// 复杂类型（array/map/struct）JSON 文本可直接作为字符串写入
		return data.String(v), nil
	}
}

// BuildRecord 按列定义把一行字段组装成 Record。
// 字段少于列数时补 NULL，多于列数时忽略多余部分。
func BuildRecord(columns []Column, fields []string) (data.Record, error) {
	rec := data.NewRecord(len(columns))
	for i, col := range columns {
		raw := ""
		if i < len(fields) {
			raw = fields[i]
		}
		val, err := Convert(raw, col.Type)
		if err != nil {
			return nil, fmt.Errorf("第 %d 列 %s：%w", i+1, col.Name, err)
		}
		rec[i] = val
	}
	return rec, nil
}

// parseType 拆出基础类型名与括号参数：decimal(18,2) → ("decimal", [18,2])。
func parseType(odpsType string) (string, []int) {
	s := strings.ToLower(strings.TrimSpace(odpsType))
	base := s
	var args []int
	if i := strings.IndexByte(s, '('); i >= 0 {
		base = strings.TrimSpace(s[:i])
		inner := strings.TrimSuffix(s[i+1:], ")")
		for _, part := range strings.Split(inner, ",") {
			if n, err := strconv.Atoi(strings.TrimSpace(part)); err == nil {
				args = append(args, n)
			}
		}
	}
	if j := strings.IndexByte(base, '<'); j >= 0 {
		base = base[:j]
	}
	return strings.TrimSpace(base), args
}

func parseTime(v string) (time.Time, error) {
	// 纯数字时间戳：限定在 2000-2100 年才按时间戳解释，
	// 否则 datetime 列里混入的 10 位业务单号会被"合法地"转成 2009 年
	if n, err := strconv.ParseInt(v, 10, 64); err == nil {
		switch len(v) {
		case 10:
			if t := time.Unix(n, 0); t.Year() >= 2000 && t.Year() <= 2100 {
				return t.In(time.Local), nil
			}
		case 13:
			if t := time.UnixMilli(n); t.Year() >= 2000 && t.Year() <= 2100 {
				return t.In(time.Local), nil
			}
		}
	}
	for _, layout := range timeLayouts {
		if t, err := time.ParseInLocation(layout, v, time.Local); err == nil {
			return t, nil
		}
	}
	return time.Time{}, fmt.Errorf("%q 无法识别为时间（支持 2026-11-29 13:00:00 / 2026-11-29 / 20261129 等写法）", v)
}
