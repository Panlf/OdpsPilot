# OdpsPilot

MaxCompute（ODPS）桌面查询与管理工作台。Wails v2 + Go + Vue 3 + TypeScript，单文件 exe，无外部运行时依赖（除系统自带 WebView2）。

## 功能

| 模块 | 能力 |
| --- | --- |
| SQL 查询 | 语法高亮编辑器、Tab 缩进 / 自动缩进、`Ctrl+Enter` / `F5` 执行、选中片段执行、多标签页、格式化、静态预检（扫描分区 / 数据量 / 费用估算）、结果多结果集切换、列排序、结果内筛选、四种格式导出 |
| SQL 库 | 本地脚本保存、目录分组、搜索、一键载入到编辑器、导入 .sql 文件 |
| 执行历史 | 按天分组、状态筛选、耗时 / 行数、重新载入、查看 Logview、清空与单条删除 |
| 运行中作业 | 当前项目 RUNNING 实例、进度条、自动刷新、终止、跳转日志 |
| 连接管理 | 多连接（真实 / Mock）、AccessKey 加密落盘、一键测连通性、导入导出配置（可选是否含密钥） |
| 表浏览 | 表列表 + 搜索、收藏、字段 / 数据预览 / 分区三视图、一键生成 SELECT、插入字段名 |
| 数据导入 | 选本地 CSV / TSV → 自动识别分隔符与编码（UTF-8 / GBK）→ 列对应关系可视化调整 → Tunnel 上传写入表（分区表可自动建分区、支持追加 / 覆盖） |
| 作业日志 | 实例日志列表面板、Logview 链接、复制日志 |
| 资源 / UDF | jar / py / file 资源列表、已注册函数列表、删除资源 |
| 主题 | 6 套主题（含经典深色），切换即时生效并持久化 |

## 环境要求

- Windows 10/11，已安装 [Microsoft Edge WebView2 Runtime](https://developer.microsoft.com/microsoft-edge/webview2/)（Win11 默认自带）
- 开发：Go 1.21+、Node 18+、`wails` CLI（`go install github.com/wailsapp/wails/v2/cmd/wails@latest`）

## 开发与构建

```bash
wails dev          # 热重载开发
wails build        # 产出 build/bin/OdpsPilot.exe
go test ./...      # 后端单元测试
cd frontend && npm run build   # 仅构建前端
```

只想看界面、不启动桌面窗口时，可用浏览器打开 `frontend/preview.html`（`npx vite` 起服务），该页面会注入 `src/dev/mock.ts` 里的假数据，生产构建不会打包这些内容。

## 应用图标

图标是两个 SVG 源（`build/icon-src/`）：`icon-full.html` 用于 32px 以上（两段折线 + 领航星），`icon-small.html` 用于 16/24px（单段斜线 + 星，缩到极小尺寸不会糊成一团）。配色取自 `sky` 主题的 accent 与 purple。

改图标时编辑这两个 HTML，再用无头浏览器渲染成 1024 PNG，最后合成 `build/appicon.png` 与多尺寸 `build/windows/icon.ico`：

```bash
EDGE="/c/Program Files (x86)/Microsoft/Edge/Application/msedge.exe"
for f in icon-full icon-small; do
  "$EDGE" --headless=new --disable-gpu --hide-scrollbars \
    --default-background-color=00000000 --window-size=1024,1024 \
    --screenshot="$PWD/build/icon-src/$f-1024.png" --virtual-time-budget=3000 \
    "file:///$PWD/build/icon-src/$f.html"
done
```

`--default-background-color=00000000` 用来保住圆角外的透明区域。界面里的品牌标识是 `frontend/src/components/BrandMark.vue`，用的是同一套几何，改了图标要同步改它。

Windows 资源管理器有图标缓存，替换后若还显示旧图标，重启 explorer 或等缓存刷新。

## 数据导入

入口在「表浏览 → 选中表 → 导入数据」。实现走 MaxCompute Tunnel Upload，不是拼 INSERT 语句，因此可以导入大文件。

- **格式**：CSV / TSV / TXT。分隔符（逗号、Tab、分号、竖线）与编码（UTF-8 / GBK）自动嗅探，可手动改；改完会重新解析并重排映射。
- **列对应**：只要表头能对上目标列名就整体按名字匹配，对不上的列留空（不导入）——避免出现"按位置硬塞导致写错列"。表头完全对不上或无表头时才按位置对应。每一列都能手动改。
- **分区**：分区表必须填分区值（如 `dt=20261129`，多级用逗号分隔），可勾选"不存在时自动创建"。
- **写入方式**：默认追加；勾选覆盖会清空目标分区（非分区表为整表）后写入，执行前二次确认。
- **类型转换**：按目标列类型转换，空值写 NULL；时间支持 `2026-11-29 13:45:00`、`2026/11/29`、`20261129` 等写法；数字列遇到非数字会报错并指出行号与列名，不会静默写脏数据。
- **中断**：导入过程可取消；未提交的 Tunnel 会话会由服务端过期，不会留下半份数据。

## 数据存放

| 内容 | 位置 |
| --- | --- |
| 连接配置 / SQL 库 / 历史 / 设置 | `%APPDATA%\OdpsPilot\config.json`（0600，AccessKey 加密） |
| 加密密钥 | `%APPDATA%\OdpsPilot\key.bin` |
| 启动日志 | `%LOCALAPPDATA%\OdpsPilot\logs\app.log` |
| WebView2 缓存 | `%LOCALAPPDATA%\OdpsPilot\webview2` |

密钥与本机绑定生成，把 `config.json` 拷到另一台机器后需要重新输入 AccessKey。

## 白屏 / 启动失败排查

窗口出现但内容空白，先看 `%LOCALAPPDATA%\OdpsPilot\logs\app.log`：

- 出现 `WebVie2wProcess failed with kind 1`：WebView2 **渲染进程崩溃**，此时窗口只剩背景色。日志里会同时打印 `[hint]` 处理建议，常见原因：
  1. 安全软件 / EDR 拦截 `msedgewebview2.exe`：把程序所在目录与 `msedgewebview2.exe` 加白名单；
  2. WebView2 运行时损坏：重装 Microsoft Edge WebView2 Runtime 后重启程序；
  3. 用户数据目录异常：关闭程序，删除 `%LOCALAPPDATA%\OdpsPilot\webview2` 再启动。
- 出现 `初始化失败` / `启动失败`：看紧随其后的错误文本，多为配置目录不可写或 `config.json` 被手工改坏（备份后删除可重置）。

## 目录结构

```
app.go                   Wails 绑定层（前端调用的全部方法）
main.go                  窗口配置、日志落盘
internal/model           前后端共用的数据结构
internal/store           本地 JSON 持久化 + AES-GCM 凭据加密
internal/engine          数据源接口、执行管理器、ODPS 适配、Mock 数据源、连接池
internal/sqlutil         SQL 格式化与静态预检
internal/exporter        CSV / JSON / TXT / XLSX 导出
internal/importer        CSV/TSV 解析：分隔符与编码嗅探、流式读取、按列类型转换
frontend/src             Vue 3 前端（views / components / lib / styles）
frontend/src/dev/mock.ts 浏览器预览用的假桥接（仅开发）
docs/ui-prototype.html   最初的原型稿
```

## 已知限制

- 结果集默认只保留前 `设置 → 最大显示行数`（默认 5000）行用于展示；超出部分在拉取阶段即按上限截断并标记 `truncated`，**此时导出会被拒绝**，需调大上限或收窄查询后重试。
- 查询不带 LIMIT 时按 `设置 → 查询默认 LIMIT`（默认 1000）自动追加，写语句与已带 LIMIT 的语句不受影响。
- 执行记录只存在内存中，应用重启后运行态清空（历史记录仍保留）。
- 函数（UDF）列表仅展示占位：SDK 未提供函数列表接口。

## License

[MIT](LICENSE)
