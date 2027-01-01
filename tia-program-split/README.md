# tia-program-split

把 TIA Portal 导出的合并源文件（一个文件里包含多个 `TYPE` / `DATA_BLOCK` / `FUNCTION` / `FUNCTION_BLOCK` / `ORGANIZATION_BLOCK` 块）拆分成每个块一个独立文件。

本模块是原 C# 程序 `TIAProgramSplit.exe` 的 Go 重写版本：拆分语义、输出目录结构和输出文件内容与原程序一致，命令行和日志按 Go 工具习惯做了整理。

## 安装与构建

需要 Go 1.25 或更新版本。

```bash
go build -o tia-program-split .
```

在仓库根目录（Go workspace）也可以直接执行：

```bash
go build ./tia-program-split
```

使用 `go install` 安装：

```bash
go install github.com/gududege/golang-toolkit/tia-program-split@latest
```

版本在构建时通过 ldflags 注入：

```bash
go build -ldflags="-X main.version=1.0.0" -o tia-program-split .
```

## 输入文件

输入是 TIA Portal 导出的合并源码文本文件，可包含一个或多个块。支持以下块类型（也是输出子目录名，按此顺序处理）：

| BlockType | 块头关键字 | 块结束标记 |
|---|---|---|
| `TYPE` | `TYPE "Name"` | `END_TYPE` |
| `DATA_BLOCK` | `DATA_BLOCK "Name"` | `END_DATA_BLOCK` |
| `FUNCTION` | `FUNCTION "Name"` | `END_FUNCTION` |
| `FUNCTION_BLOCK` | `FUNCTION_BLOCK "Name"` | `END_FUNCTION_BLOCK` |
| `ORGANIZATION_BLOCK` | `ORGANIZATION_BLOCK "Name"` | `END_ORGANIZATION_BLOCK` |

块头必须位于行首，关键字后跟空白和双引号包围的块名。块内可以包含 TIA 导出的 `TITLE = % version: ... % CN: ...` 行和 `VERSION : ...` 行（用于记录版本信息，不影响拆分结果）。

支持 UTF-8（带或不带 BOM）、UTF-16 LE/BE（带 BOM）、UTF-32 LE/BE（带 BOM）输入；块之间可以有空行或注释等块外内容，块外内容会被忽略。

## 拆分规则

- 输出文件名为 `<块名><输入文件扩展名>`，例如输入 `blocks.scl` 中的 `FUNCTION_BLOCK "FB_Main"` 输出为 `FB_Main.scl`。
- 默认按块类型分到子目录：`<输出目录>/<BlockType>/<块名><扩展名>`。传入 `--group=false` 时所有文件直接写入 `<输出目录>`。
- 输出目录默认为输入文件同目录下的 `<输入文件名去扩展名>_Split`。例如 `blocks.scl` 的默认输出目录为 `blocks_Split`。
- 每个输出块正文保留原内容，行尾统一为 CRLF，文件编码为不带 BOM 的 UTF-8，块末尾不额外添加换行。
- 同名块：后面的块覆盖前面的块，并在输出顺序中排到后面。
- 没有解析到任何块时不创建输出目录，只给出警告，退出码仍为 `0`。
- 块缺少对应的 `END_*` 行时报告语法错误并返回非零退出码。

## 命令行

```bash
tia-program-split -i blocks.scl -o blocks_Split
```

| 参数 | 必填 | 默认值 | 含义 |
|---|---|---|---|
| `-i, --input FILE` | 是 | 无 | 待拆分的源文件 |
| `-o, --output DIR` | 否 | `<输入名>_Split` | 输出目录 |
| `-g, --group` | 否 | `true` | 按块类型分到子目录；用 `--group=false` 关闭分组 |
| `-l, --log-file FILE` | 否 | 无 | 日志文件路径（追加写入；自动创建目录） |
| `--log-level LEVEL` | 否 | `info` | 日志级别：`verbose`、`debug`、`info`、`warn`、`error`、`fatal`（也接受原程序写法 `Verbose`、`Debug`、`Information`、`Warning`、`Error`、`Fatal`） |
| `-v, --version` | 否 | 无 | 显示版本 |
| `-h, --help` | 否 | 无 | 显示帮助 |

也兼容原程序的位置参数写法：`tia-program-split <input> [output]`。原程序的 `-ll <level>` 和 `-?` 也会被自动映射到 `--log-level` 和 `-h`。

示例：

```bash
# 默认输出到 blocks_Split，按类型分组
tia-program-split -i blocks.scl

# 指定输出目录，关闭分组
tia-program-split -i blocks.scl -o out --group=false

# 写日志文件并输出调试日志
tia-program-split -i blocks.scl -l split.log --log-level debug
```

退出码：`0` 成功；`1` 运行失败（输入不存在、解析失败、写文件失败等）；`2` 命令行参数错误。

## 日志

日志默认输出到 stderr，格式为 `[HH:mm:ss LVL] message`；指定 `--log-file` 时同时写入日志文件，文件内时间格式为 `YYYY-MM-DD HH:mm:ss.fff ±hh:mm`。进度步骤与汇总信息（解析块数、各类型数量）默认输出，逐块块名列表在 `debug` 级别输出。

## 与原程序的差异

- 命令行改为标准的 `-i/--input`、`-o/--output` 等选项，同时保留位置参数写法。
- 原程序的 `-g|--group` 选项因为属性只有 getter 实际不生效，程序始终按类型分组；新实现默认仍按类型分组，但可以通过 `--group=false` 关闭。
- 日志不按天滚动，写入 `--log-file` 指定路径时直接追加；日志文本格式略有简化。
- 解析失败时不再默默忽略缺少 `END_*` 的块，而是报错并返回非零退出码。
- 原程序依赖 .NET Framework 4.8，新实现为单个原生可执行文件，可跨平台构建。

## 开发

```bash
go test ./...
```

可选的差分测试会直接运行原 `TIAProgramSplit.exe` 并逐字节比较输出目录树（默认跳过）：

```bash
TIA_PROGRAM_SPLIT_ORIG='W:\TIAProgramSplit.exe' \
TIA_PROGRAM_SPLIT_SAMPLE='W:\Temp\golang-toolkit\extractor\test-data\tia-blocks.scl' \
go test -run TestMatchesOriginalExecutable -v .
```
