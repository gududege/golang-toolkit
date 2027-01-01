# tia-program-merge

递归扫描一个或多个目录下的 TIA Portal 源文件，提取每个文件中的程序块，按调用依赖和固定块类型顺序排序后，合并成一个源文件。

与 `tia-program-split` 互为反向操作：split 把合并源文件拆成单个块文件，merge 把块文件（或任意包含块的文件）重新合并为一个源文件。

## 安装与构建

需要 Go 1.25 或更新版本。

```bash
go build -o tia-program-merge .
```

在仓库根目录（Go workspace）也可以直接执行：

```bash
go build ./tia-program-merge
```

版本在构建时通过 ldflags 注入：

```bash
go build -ldflags="-X main.version=1.0.0" -o tia-program-merge .
```

## 命令行

```bash
tia-program-merge -p <dir> [-p <dir> ...] -o <output-file>
```

| 参数 | 必填 | 默认值 | 含义 |
|---|---|---|---|
| `-p, --scan-path DIR` | 是 | 无 | 输入目录，可重复传入；支持多次 `-p` 或逗号分隔 |
| `-o, --output-file FILE` | 是 | 无 | 合并输出文件路径 |
| `-l, --log-file FILE` | 否 | 无 | 日志文件路径（追加写入；自动创建目录） |
| `--log-level LEVEL` | 否 | `info` | 日志级别：`verbose`、`debug`、`info`、`warn`、`error`、`fatal`（也接受 `Verbose`、`Debug`、`Information`、`Warning`、`Error`、`Fatal`） |
| `-v, --version` | 否 | 无 | 显示版本 |
| `-h, --help` | 否 | 无 | 显示帮助 |

示例：

```bash
# 合并单个目录下的所有块文件
tia-program-merge -p ./blocks -o merged.scl

# 多个输入目录：后面的目录覆盖前面的目录
tia-program-merge -p ./base -p ./overrides -o merged.scl

# 输出调试日志和日志文件
tia-program-merge -p ./base -p ./overrides -o merged.scl -l merge.log --log-level debug
```

退出码：`0` 成功；`1` 运行失败（目录不存在、没有可用块、写文件失败等）；`2` 命令行参数错误。

## 扫描规则

- 按 `-p` 参数的传入顺序扫描；每个目录内部用递归遍历（`filepath.WalkDir`），文件按相对路径字典序处理。
- 只处理扩展名为 `.scl`、`.awl`、`.udt`、`.db` 的文件（大小写不敏感）。
- 文本/二进制判定：检查文件前缀（最多前 8 KiB）。以下情况视为文本文件：
  - ASCII 文本；
  - UTF-8 文本（带或不带 BOM，允许中文等非 ASCII 注释）；
  - UTF-16 LE/BE 文本（带 BOM）。
  出现 NUL 字节、非法 UTF-8/UTF-16、其他控制字符，或 UTF-32 BOM 的文件视为二进制文件，跳过并记日志。
- 解码文本后使用与 `tia-program-split` 相同的块解析规则：
  - 块头：行首 `TYPE "名"`、`DATA_BLOCK "名"`、`FUNCTION "名"`、`FUNCTION_BLOCK "名"`、`ORGANIZATION_BLOCK "名"`；
  - 块尾：对应整行的 `END_TYPE`、`END_DATA_BLOCK`、`END_FUNCTION`、`END_FUNCTION_BLOCK`、`END_ORGANIZATION_BLOCK`；
  - 支持 `TITLE = % version: ... % CN: ...` 和 `VERSION : ...` 行；
  - 每个块正文统一为 CRLF，块末尾不带换行。
- 一个文件可以包含多个块，文件里所有块都会被提取。
- 解析失败的文件（例如块缺少对应 `END_*` 行）会记录 warning 并跳过，不中断整个合并流程。
- 没有任何块的文件只记 debug 日志后跳过。

## 同名覆盖规则

块名在全局范围内唯一，覆盖时不区分块类型：

- 扫描顺序即导入优先级：`-p` 中后面的目录覆盖前面的目录；同一目录内按路径字典序，后面的文件覆盖前面的文件；同一文件内后出现的块覆盖先出现的块。
- 同名且块类型相同：后导入的块生效，记录 `information` 日志（包含块名、类型、新旧文件路径）。
- 同名但块类型不同：后导入的块生效，记录 `warning` 日志（包含旧类型 → 新类型、新旧文件路径）。

## 块排序规则

最终生效的块按以下规则排序：

1. **依赖前置**：如果块 A 的正文引用了块 B（B 在最终块集合中存在），则 B 必须排在 A 前面；引用关系具有传递性。
2. **固定类型档位**：`UDT` → `Global Data_Block` → `Function` → `Function Block` → `Instance Data Block` → `OB`。
3. **拓扑排序**：优先队列版 Kahn 算法——在入度为 0 的块中，优先选择（类型档位, 导入序号）最小的块。这样既保证“被引用块在上、引用块在下”，又在没有依赖约束时满足固定类型顺序；同一档位内保持导入顺序。

### 块类型到档位的映射

| 源块类型 | 档位 |
|---|---|
| `TYPE` | `UDT` |
| `DATA_BLOCK`（有 `VAR...END_VAR` 或 `STRUCT...END_STRUCT`） | `Global Data_Block` |
| `DATA_BLOCK`（裸类型引用指向 `TYPE` 块，如 `DB_Global` 引用 `UDT_Global`） | `Global Data_Block` |
| `DATA_BLOCK`（裸类型引用指向 `FUNCTION_BLOCK` 块，如 `DI_*` 引用 `FB_*`） | `Instance Data Block` |
| `DATA_BLOCK`（无法进一步判定时的兜底，沿用 tia-scan-calls 的无声明段规则） | `Instance Data Block` |
| `FUNCTION` | `Function` |
| `FUNCTION_BLOCK` | `Function Block` |
| `ORGANIZATION_BLOCK` | `OB` |

### 引用关系识别

- 与 `tia-scan-calls` 一致：用所有最终块名构造整词匹配正则 `\b(?:name1|name2|...)\b`，在块正文中查找引用（区分大小写、名字做转义）。
- 忽略块对自身的引用（不产生依赖或环）。
- 忽略指向最终块集合之外的名字。
- 引用匹配基于原始正文文本，**不会剔除注释和字符串**（与 `tia-scan-calls` 行为一致）；块名中的非 ASCII 字符使用 Go 的 ASCII 词边界，可能无法匹配。
- **环处理**：若存在循环引用，记录一条 warning（列出剩余块名），然后按（类型档位, 导入序号）最小者依次输出并打破环，保证不丢块且结果确定。

## 输出格式

- 块与块之间空一行：`<block1 body>\r\n\r\n<block2 body>\r\n\r\n...`。
- 文件末尾保留一个 CRLF。
- UTF-8 无 BOM。
- 自动创建输出文件的父目录；输出文件已存在时覆盖。
- 最终没有任何可用块时会报错并返回退出码 `1`，不生成输出文件。

## 日志

日志默认输出到 stderr，格式为 `[HH:mm:ss LVL] message`；指定 `--log-file` 时同时写入日志文件（时间格式 `YYYY-MM-DD HH:mm:ss.fff ±hh:mm`）。

日志内容包括：

- 候选文件数、解析出的块次数、跳过的非文本文件数、解析失败文件数、无块文件数；
- 各块档位的块数量；
- 同名覆盖日志（同类型 info，不同类型 warning）；
- 循环引用 warning；
- 最终输出路径与块数。

## 已知限制

- 文本判定只检查文件前缀（前 8 KiB），不扫描整个文件。
- 不支持 UTF-32 编码的输入文件（按需求只接受 ASCII/UTF-8(+BOM)/UTF-16）。
- 引用匹配沿用 `tia-scan-calls` 的整词文本匹配，未解析 SCL 语法，注释或字符串中出现的块名也会被当作引用。
- 块名大小写敏感。

## 开发

```bash
go test ./...
```

端到端验证示例（使用仓库中的 209 块样例）：

```bash
cd W:\Temp\golang-toolkit
go build -o .\tia-program-split.exe .\tia-program-split
go build -o .\tia-program-merge.exe .\tia-program-merge
.\tia-program-split.exe -i .\extractor\test-data\tia-blocks.scl -o .\split_out
.\tia-program-merge.exe -p .\split_out -o .\merged.scl
```

合并结果可再交给 `tia-program-split` 拆分，拆出的块文件应与原始块文件内容一致。
