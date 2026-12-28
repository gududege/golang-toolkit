# hmi-alarm

把 TIA Portal 导出的 DB/UDT 和报警定义 Excel 转换为 WinCC 离散量报警表，并提供初始化、更新报警定义的能力。

只有命令行，没有 TUI。业务输入输出全部是 XLSX / XLSM / TIA DB 文本文件；JSON 只写运行日志，程序不会把 JSON 当作任何业务输入。

子命令：

| 子命令 | 用途 |
|---|---|
| `init` | 没有旧定义时，直接从 DB/UDT 生成空白报警定义工作簿 |
| `update` | 用新的 DB/UDT 结构更新已有定义，保留用户填写的报警配置 |
| `generate` | 根据定义工作簿和 WinCC 模板生成离散量报警表 |

退出码：`0` 成功；`1` 运行或输出失败；`2` 命令行参数错误。

## 安装

使用 `go install` 安装：

```bash
go install github.com/gududege/golang-toolkit/hmi-alarm@latest
```

或从 Release 页面下载对应平台的压缩包。也可以从源码构建。

## 环境与构建

需要 Go 1.25 或更新版本。

```bash
go build -o hmi-alarm .
```

在仓库根目录（Go workspace）也可以直接执行：

```bash
go build ./hmi-alarm
```

以下示例使用 `hmi-alarm` 命令；Windows 下可执行文件为 `hmi-alarm.exe`，如果当前目录不在 PATH 中，可使用 `.\hmi-alarm.exe` 或完整路径。

## TIA 输入文件

### Data Block 文件约定和多 DB

TIA Portal 导出的 Data Block 文件名必须与主 Data Block 名字一致，例如 `DB_Main.db` 里必须是 `DATA_BLOCK "DB_Main"`，`DB_Aux.db` 里必须是 `DATA_BLOCK "DB_Aux"`。文件名比较不区分大小写。

每个 `--db` 文件必须至少包含一个 `DATA_BLOCK`，且文件基本名必须匹配其中某个 Data Block 名；否则命令失败。这用于避免拿错导出文件。

`--db` 可以重复传入，多个 DB 按命令行顺序合并解析：

```bash
hmi-alarm update --db DB_Main.db --db DB_Aux.db --defs alarm-defs.xlsx --out alarm-defs.next.xlsx --log update-log.json
```

`init`、`update`、`generate` 都支持多个 `--db`。

多文件合并规则：

- 同名 DB 只保留首次出现的定义，并记录 `DUPLICATE_INPUT` 警告。
- 同名 UDT 结构一致时去重；结构不一致时 `init` 直接失败，`update` / `generate` 保留首次定义并记录 `DUPLICATE_INPUT` 警告。
- `--udt` 只取其中的 `TYPE` 定义，文件里的 `DATA_BLOCK` 会被忽略，也不做 Data Block 文件名匹配。`--udt` 同样可重复传入。

### 支持的 TIA 导出语法

- `TYPE "Name" ... STRUCT ... END_STRUCT` 和 `DATA_BLOCK "Name" ... VAR ... END_VAR`。
- 成员支持行尾 `//` 注释和 `(* ... *)` 块注释，注释写入 `TIA_Comment`。
- 成员前的 `{ ... }` 属性块会被跳过；类型后的 `:=` 初始值会被忽略。
- 支持带引号或带 DB 前缀的类型名，例如 `"DB_Main"."UDT_X"`，比较和输出时规范化为 `UDT_X`。
- 支持匿名内联 `Struct ... END_STRUCT` 成员，按 `Struct` 中间节点展开。
- 元素类型为基础类型的 `Array` 不展开；元素类型为 UDT 或匿名 `Struct` 的 `Array` 继续展开子节点，路径写成 `数组节点.成员`。
- 解析失败时报错包含文件名和行号。

## 子命令

### 1. `init`：首次生成空的报警定义清单

没有旧定义文件时，直接解析 DB/UDT 建立定义清单：

```bash
hmi-alarm init --db DB_Main.db --out alarm-defs.xlsx --log init-log.json
```

多 DB 示例：

```bash
hmi-alarm init --db DB_Main.db --db DB_Aux.db --out alarm-defs.xlsx --log init-log.json
```

参数：

| 参数 | 必填 | 默认值 | 含义 |
|---|---|---|---|
| `--db FILE` | 是 | 无 | TIA data block 导出文件，可重复传入 |
| `--udt FILE` | 否 | 无 | 只含 `TYPE` 的 UDT 导出文件，可重复传入 |
| `--out FILE` | 是 | 无 | 初始定义工作簿，必须为 `.xlsx` |
| `--log FILE` | 否 | `init-log.json` | 初始化日志 JSON |
| `--overwrite` | 否 | false | 允许覆盖已有输出 |
| `--strict` | 否 | false | 存在警告时视为失败，不写输出 |
| `--verbose` | 否 | false | 进度写入 stderr |

生成的 `Alarm_UDT` 工作表共 9 列（A–I），按深度优先顺序列出每个根对象的全部节点：

- 中间节点显示其类型：UDT、`Struct` 或 `Array[...]`。
- 最终叶子节点显示基础数据类型，如 `Bool`、`Word`、`String[20]`。
- `Array` 节点始终保留；元素类型为基础类型时不再展开，元素类型为 UDT 或匿名 `Struct` 时继续展开，子节点路径写成 `数组节点.成员`（例如 `Parts.Comm_Error`）。UDT 和 `Struct` 继续向下展开。
- `Component_Type` 只写根对象类型，不把子 UDT 类型另建为新的根对象。

根对象的选择规则：

- 每个 `DATA_BLOCK` 顶层实例的类型如果是 UDT，就作为根对象；同一类型只出现一次，顺序按 DB 和实例声明顺序。
- 没有被任何 UDT 引用的 UDT 也作为根对象追加在后面。
- 被其他 UDT 引用的辅助 UDT 只作为中间节点展开，不单独成为根对象。

| Component_Type | Symbolic_Name | Type |
|---|---|---|
| UDT_Device_Status | Manual_Mode | Bool |
| UDT_Device_Status | Module_1 | UDT_Module_Status |
| UDT_Device_Status | Module_1.Comm_Error | Bool |
| UDT_Device_Status | Unit_1 | UDT_Unit_Status |
| UDT_Device_Status | Unit_1.Fault | Bool |

节点数量取决于 DB/UDT 内容；`init-log.json` 的 `summary.types` 和 `summary.members` 会记录根对象数和展开后的节点总数。

自动填写 `Component_Type`、`Symbolic_Name`、`Type`、`TIA_Comment`，`SCADA`、`HMI`、`Alarm_Text`、`Remedy_Text`、`Alarm_Severity` 留空；不生成 `Update_Status` 列，也不根据变量名前缀或注释自动推断报警配置。

用户填写 D–H 列后，这份文件即可交给 `generate` 或 `update`。只有叶子 `Bool` 行会生成报警，中间节点行不生成报警。

`init` 的默认样式沿用项目约定的输入定义表样式：Calibri 11 数据、加粗 Calibri 12 表头、细边框、无填充，表头行高 30.6、数据行高 21.6，列宽按 A–H 参考值并给 `TIA_Comment` 设置可用宽度，带筛选范围。

### 2. `update`：用新 DB 更新报警定义

```bash
hmi-alarm update --db DB_Main.db --defs alarm-defs.xlsx --out alarm-defs.next.xlsx --log update-log.json
```

如果已有旧工作簿，可以直接用 `update` 转换为标准定义文件：

```bash
hmi-alarm update --db DB_Main.db --defs "legacy-defs.xlsm" --defs-sheet "Legacy_UDT" --out alarm-defs.xlsx --log update-log.json
```

参数：

| 参数 | 必填 | 默认值 | 含义 |
|---|---|---|---|
| `--db FILE` | 是 | 无 | TIA data block 导出文件，可重复传入 |
| `--udt FILE` | 否 | 无 | 只含 `TYPE` 的 UDT 导出文件，可重复传入 |
| `--defs FILE` | 是 | 无 | 现有报警定义工作簿，`.xlsx` 或 `.xlsm` |
| `--defs-sheet NAME` | 否 | `Alarm_UDT` | 定义工作表名；旧工作簿通常传 `Legacy_UDT` |
| `--out FILE` | 是 | 无 | 更新后的定义工作簿，必须为 `.xlsx` |
| `--log FILE` | 否 | `update-log.json` | 更新日志 JSON |
| `--overwrite` | 否 | false | 允许覆盖已有输出 |
| `--strict` | 否 | false | 存在警告时视为失败，不写输出 |
| `--verbose` | 否 | false | 进度写入 stderr |

输入格式自动识别：

- 定义表中只要有一行 `Symbolic_Name` 含 `.`，就按「已展开节点定义」处理：先把当前 DB/UDT 展开成和 `init` 相同的全部节点，再比较。
- 否则按旧式「直接成员定义」处理：每个 UDT 只比较直接成员，和旧工作簿保持一致。
- 旧工作簿中的 `Status`、`Previous_Type` 列会被忽略；输出统一写标准 10 列，工作表名固定为 `Alarm_UDT`。

更新规则：

- 按 `(Component_Type, Symbolic_Name)` 比较，键比较不区分大小写；重复键在读取时直接报错。
- 列按表头名称定位，不依赖固定列号；表头行会在前 20 行内查找。
- 已有成员保留 D–H 列的人工配置，更新 `Type` 和 `TIA_Comment`。
- 新成员加入表格，`Update_Status=Added`，报警字段为空。
- 已有行有内容变化（例如 `Type` 或 `TIA_Comment` 变化）时标记 `Update_Status=Updated`。
- 没有变化的行 `Update_Status` 留空。
- 消失的行不再出现在输出表格中，只在日志中记录 `removed`。
- 输出行顺序跟随当前 DB/UDT 声明顺序，表格始终是当前结构的最新节点集合。
- 再次运行相同输入，第二次报告中的新增、更新、删除和 UDT 增删均为 0。

注意：定义工作簿可能同时包含 `DB_Main` 和 `DB_Aux` 的 UDT。只传其中一个 DB 时，另一个 DB 对应的行会从表中删除并记录到日志。应把所有相关 DB 都通过 `--db` 传入。

### 3. `generate`：生成 HMI 离散量报警表

```bash
hmi-alarm generate --db DB_Main.db --defs alarm-defs.xlsx --template "alarm-template.xlsm" --template-sheet CFG-DiscreteAlarms --out HMI_Alarms.xlsx --log HMI_Alarms.log.json
```

多 DB 示例：

```bash
hmi-alarm generate --db DB_Main.db --db DB_Aux.db --defs alarm-defs.xlsx --template "alarm-template.xlsm" --template-sheet CFG-DiscreteAlarms --out HMI_Alarms.xlsx --log HMI_Alarms.log.json
```

参数：

| 参数 | 必填 | 默认值 | 含义 |
|---|---|---|---|
| `--db FILE` | 是 | 无 | TIA data block 导出文件，可重复传入 |
| `--udt FILE` | 否 | 无 | 额外的 UDT 导出文件，可重复传入 |
| `--defs FILE` | 是 | 无 | 报警定义工作簿，`.xlsx` 或 `.xlsm` |
| `--defs-sheet NAME` | 否 | `Alarm_UDT` | 定义工作表名 |
| `--template FILE` | 是 | 无 | WinCC 模板工作簿，`.xlsx` 或 `.xlsm` |
| `--template-sheet NAME` | 否 | `CFG-DiscreteAlarms` | 模板工作表名 |
| `--out FILE` | 是 | 无 | 结果工作簿，必须为 `.xlsx` |
| `--log FILE` | 否 | `<out>.log.json` | 生成日志 JSON |
| `--overwrite` | 否 | false | 允许覆盖已有输出 |
| `--strict` | 否 | false | 存在警告时视为失败，不写输出 |
| `--verbose` | 否 | false | 进度写入 stderr |

生成规则：

- 每个 DB 顶层实例作为一个 `Entry`；所有 DB 的实例都处理。
- 每个实例按 `Component_Type` 匹配定义表中的根对象 UDT，然后生成其中满足条件的 Bool 报警。
- 定义表按 `Symbolic_Name` 是否带 `.` 区分已展开定义和旧式直接成员定义：
  - 已展开定义：直接遍历根对象下的全部节点，只处理叶子 `Bool` 行，中间节点（UDT / `Struct` / `Array` 等）跳过。若中间节点行被标了 `HMI=X`，记录 `NON_BOOL_ALARM` 警告并跳过。
  - 旧式直接成员定义：按类型图递归展开子 UDT；只有父成员本身 `HMI=X` 时才进入子 UDT。这是为了兼容旧工作簿。
- 只有满足以下全部条件的 Bool 行才生成报警：
  - `HMI` 为真（`X`、`1`、`TRUE`、`YES`，不区分大小写）。
  - `Alarm_Text` 非空，否则跳过并计入 `skippedEmptyText`。
  - `Alarm_Severity` 非空，否则记录 `MISSING_SEVERITY` 警告并跳过。
  - `Alarm_Severity` 不是 `Info`（不区分大小写）；`Info` 跳过并计入 `skippedInfoSeverity`。
- `SCADA` 列目前不参与 `generate` 的逻辑判断，只供用户维护。
- `TIA_Comment`、`Update_Status` 不参与逻辑判断；缺少这两列也能生成报警。

模板和输出：

- 结果表读取模板工作表第 1 行作为表头、第 2 行作为占位符模板行；列数和列名跟随模板。
- 支持占位符：`{ID}`、`{Entry}`、`{Symbol}`、`{Alarm_Text}`、`{Remedy_Text}`、`{Alarm_Severity}`。
- `{Symbol}` 替换为点分完整路径；`Name` 列在替换后统一清理为合法名称；`ID` 列按生成顺序从 1 连续重编。
- 未知占位符保留原样，并写 `UNKNOWN_PLACEHOLDER` 警告；同一单元格内重复的未知占位符只告警一次。
- 不执行模板宏，不重新计算公式，只读写单元格文本/缓存值。
- 输出工作表名为 `HMI_Alarms`，表头加粗并带浅色填充，冻结首行并设置筛选范围。

## 报警定义工作簿

标准工作表名为 `Alarm_UDT`：

| 列 | 表头 | 维护者 | 含义 |
|---|---|---|---|
| A | `Component_Type` | 工具/用户 | 根对象 UDT 名称 |
| B | `Symbolic_Name` | 工具/用户 | 节点相对路径，如 `Module_1` 或 `Module_1.Comm_Error` |
| C | `Type` | 工具/用户 | 基础类型，或中间节点的 UDT / `Struct` / `Array[...]` 类型 |
| D | `SCADA` | 用户 | `X` 表示启用；当前不参与生成 |
| E | `HMI` | 用户 | `X` 表示启用该节点的报警 |
| F | `Alarm_Text` | 用户 | 报警文本 |
| G | `Remedy_Text` | 用户 | 处理建议 |
| H | `Alarm_Severity` | 用户 | `Info`、`Warning`、`Error`、`Offline` 等；`Info` 不生成 |
| I | `TIA_Comment` | 工具 | DB/UDT 中的成员注释 |
| J | `Update_Status` | 工具 | 仅 `update` 输出：`Added`、`Updated` 或空白 |

- `init` 输出 A–I 共 9 列，不生成 `Update_Status`。
- `update` 输出 A–J 共 10 列，`Update_Status` 是本轮更新的展示标记。
- 旧工作簿只有 A–H 列也能读取；旧的 `Status`、`Previous_Type` 列会被忽略，不会写入新表。
- `TIA_Comment`、`Update_Status` 不参与 `update`、`generate` 的逻辑判断；缺少这两列也能运行。
- D–E 列的真值识别为 `X`、`1`、`TRUE`、`YES`（不区分大小写），输出时统一写 `X` 或空。
- 读取时要求 `Component_Type`、`Symbolic_Name`、`Type` 三列存在且每行有值；`Component_Type` 与 `Symbolic_Name` 同时为空的行会被忽略，只剩一个为空则报错。

`Update_Status` 取值：

| 值 | 含义 |
|---|---|
| `Added` | 本次更新新增的行 |
| `Updated` | 行内容相对上一版有变化，例如类型或 TIA 注释变化 |
| 空白 | 与上一版一致 |

被删除的行不会保留在表格中，只在 `update-log.json` 的 `removed` 记录里保存。表格始终是当前 DB/UDT 的最新节点集合。

### 表格样式

- `init` 使用内置的默认样式，与项目约定的输入定义表样式一致：Calibri 11 数据、表头加粗 Calibri 12、细边框、无填充，表头行高 30.6、数据行高 21.6，列宽参考 A–H，并为 `TIA_Comment` 列设置可用宽度。
- `update` 从 `--defs` 的工作表读取样式并应用到输出：表头/数据单元格样式、列宽、表头/数据行高和冻结窗格都会保留。
- 如果旧的 defs 缺少新增列，`TIA_Comment` / `Update_Status` 的表头和数据样式依次回退到同表 `TIA_Comment`、`Alarm_Severity` 列；宽度对缺失列使用默认值，不会继承原工作表其他列的背景。
- 输出会按当前列数和实际行数重建筛选范围；`update` 输出统一从第 1 行开始写表头。

## 展开和命名规则

- `init` 按深度优先前序保存根对象下的全部节点：中间节点（UDT / `Struct` / `Array`）和叶子节点都保留，先输出节点本身，再输出其子节点。
- `Array` 节点保留；元素类型是基础类型时不展开，元素类型是 UDT 或匿名 `Struct` 时继续展开；UDT 和 `Struct` 继续展开。
- `Component_Type` 只保存根对象类型，子 UDT 类型不会额外生成根对象。
- 使用 `init` 生成的节点定义时，`generate` 只处理叶子 `Bool` 行，中间节点行直接跳过。
- 旧格式的直接成员定义表仍然支持：生成时按类型图递归展开；进入子 UDT 需要父成员自身 `HMI=X`。
- 每个 DB 顶层实例作为一个 `Entry`。
- 只输出叶子 `Bool`，且该成员 `HMI=X`、`Alarm_Text` 非空、`Alarm_Severity` 非空且不为 `Info`。
- `Info` 级别不生成 HMI 报警（现有 WinCC 表只有 `Error`、`Warning`、`Offline` 三种报警类）。
- `Symbolic` 是实例内相对路径，不含 DB 名和 Entry。

路径和名称：

| 字段 | 示例 |
|---|---|
| Entry | `Entry_1` |
| Symbolic（相对路径） | `Module_1.Comm_Error` |
| 触发变量（完整路径） | `DB_Main_Entry_1.Module_1.Comm_Error` |
| Name | `DB_Main_Entry_1_Module_1_Comm_Error` |

完整路径沿用现有工作流的约定：`DB 名 + "_" + Entry + "." + 相对路径`。`Name` 是把完整路径中的 `# $ * % . / ; ? [ ]`、反引号、`~` 和双引号替换为 `_`。相同 `Name` 重复出现时记录 `DUPLICATE_NAME` 警告，行仍然输出。

## 日志

日志只是诊断输出，不参与下一次运行。所有日志为 UTF-8 JSON，`schemaVersion` 当前为 1，时间使用 RFC3339。失败时如果日志路径可写，也会写出 `status: "error"` 和 `error.message`。

公共字段：

| 字段 | 含义 |
|---|---|
| `schemaVersion` | 日志格式版本，当前为 1 |
| `command` | `init`、`update` 或 `generate` |
| `startedAt` / `finishedAt` | 开始和结束时间，RFC3339 |
| `status` | `success` 或 `error` |
| `inputs` | 本次输入路径和选项 |
| `outputs` | 本次输出路径 |
| `warnings` | 警告数组，元素含 `code`、`message`，部分含 `componentType`、`symbolicName`、`row`、`column` |
| `error` | 失败时的 `{ "message": "..." }` |

### `init-log.json`

```json
{
  "schemaVersion": 1,
  "command": "init",
  "startedAt": "2026-01-01T10:00:00+08:00",
  "finishedAt": "2026-01-01T10:00:01+08:00",
  "status": "success",
  "inputs": {
    "db": ["DB_Main.db", "DB_Aux.db"],
    "udt": null
  },
  "outputs": {
    "defs": "alarm-defs.xlsx"
  },
  "summary": {
    "types": 2,
    "members": 5,
    "commentedMembers": 3,
    "warnings": 0
  },
  "warnings": []
}
```

`summary.types` 是根对象数，`summary.members` 是展开后的全部节点数，`commentedMembers` 是有注释的节点数。

### `update-log.json`

```json
{
  "schemaVersion": 1,
  "command": "update",
  "startedAt": "2026-01-01T10:05:00+08:00",
  "finishedAt": "2026-01-01T10:05:01+08:00",
  "status": "success",
  "inputs": {
    "db": ["DB_Main.db", "DB_Aux.db"],
    "defs": "alarm-defs.xlsx",
    "defsSheet": "Alarm_UDT"
  },
  "outputs": {
    "defs": "alarm-defs.next.xlsx"
  },
  "summary": {
    "oldTypes": 2,
    "newTypes": 2,
    "oldMembers": 4,
    "newMembers": 4,
    "unchanged": 2,
    "added": 1,
    "updated": 1,
    "removed": 1,
    "udtAdded": 0,
    "udtRemoved": 0
  },
  "changes": [
    {
      "change": "updated",
      "componentType": "UDT_Module_Status",
      "symbolicName": "Comm_Error",
      "columns": [
        {
          "column": "TIA_Comment",
          "oldValue": "",
          "newValue": "Communication error"
        }
      ]
    },
    {
      "change": "added",
      "symbolicName": "Spare_1_1"
    },
    {
      "change": "removed",
      "symbolicName": "Old_Alarm_1"
    }
  ],
  "warnings": []
}
```

`changes` 的记录规则：

- `updated`：包含 `componentType`、`symbolicName` 和 `columns`；`columns` 只列出值发生变化的列及 `oldValue` / `newValue`。
- `added` / `removed`：只包含 `symbolicName`，不记录旧值、新值或 `componentType`。
- UDT 类型的新增和删除只体现在 `summary.udtAdded` / `summary.udtRemoved`，不写 `changes`。
- `oldTypes` / `newTypes` 是组件类型数量，`oldMembers` / `newMembers` 是定义行数。

### `<out>.log.json`

```json
{
  "schemaVersion": 1,
  "command": "generate",
  "startedAt": "2026-01-01T10:10:00+08:00",
  "finishedAt": "2026-01-01T10:10:01+08:00",
  "status": "success",
  "inputs": {
    "db": ["DB_Main.db", "DB_Aux.db"],
    "defs": "alarm-defs.xlsx",
    "defsSheet": "Alarm_UDT",
    "template": "alarm-template.xlsm",
    "templateSheet": "CFG-DiscreteAlarms"
  },
  "outputs": {
    "xlsx": "HMI_Alarms.xlsx"
  },
  "counts": {
    "dbEntries": 2,
    "alarms": 3,
    "skippedNonBool": 0,
    "skippedEmptyText": 0,
    "skippedInfoSeverity": 0,
    "warnings": 0
  },
  "warnings": []
}
```

`counts.dbEntries` 是所有 DB 顶层实例数，`alarms` 是实际生成行数；`skippedNonBool` 是已标记 `HMI` 但不能生成的中间/非 Bool 节点数，`skippedInfoSeverity` 是 `Info` 级别跳过数。缺少级别的报警不计入单独的跳过计数，只产生 `MISSING_SEVERITY` 警告。

### 警告代码

| 代码 | 出现位置 | 含义 |
|---|---|---|
| `DUPLICATE_INPUT` | init / update / generate | 输入间重复 UDT 或 DB；保留首次定义 |
| `CONFLICTING_UDT` | init | 同名 UDT 结构冲突，直接失败 |
| `UNRESOLVED_ROOT` | init / update | DB 顶层实例类型没有对应 UDT 定义 |
| `UNRESOLVED_TYPE` | init / update | 成员类型没有对应 UDT 定义 |
| `EMPTY_UDT` | init | 根 UDT 没有成员 |
| `UDT_CYCLE` | init / update / generate | 类型引用形成环 |
| `MAX_DEPTH` | init / update / generate | 展开深度超过 16 |
| `UNKNOWN_PLACEHOLDER` | generate | 模板中有不支持的 `{...}` 占位符 |
| `MISSING_SEVERITY` | generate | Bool 报警缺少 `Alarm_Severity` |
| `NON_BOOL_ALARM` | generate | 非 Bool 节点被标记为 `HMI`，已跳过 |
| `UNKNOWN_TYPE` | generate | 旧式定义引用了未定义或空的类型 |
| `DUPLICATE_NAME` | generate | 清洗后的报警 `Name` 重复 |

`--strict` 下任何警告都会使命令在写业务输出前失败（失败日志仍会尽量写出）。

失败时如果日志路径可写，也会写出 `status: "error"` 的日志。

## 输出保护和路径检查

- `--out` 和 `--log` 不能与任何输入文件路径相同。
- `--out` 与 `--log` 不能是同一个文件。
- 目标文件或日志已存在时，必须显式传 `--overwrite`，否则命令失败。
- 输出先写临时文件再原子替换；失败不会留下半截输出文件。
- `--out` 必须是 `.xlsx`；`--defs` 和 `--template` 支持 `.xlsx` / `.xlsm`。

## 版本

```bash
hmi-alarm -v
```

版本在构建时通过 ldflags 注入：

```bash
go build -ldflags="-X main.version=1.0.0" -o hmi-alarm .
```

## 开发

```bash
go test ./...
```

测试包含基于样例数据的端到端校验：

- 用样例 DB/UDT 初始化定义表，确认根对象、中间节点类型和人工字段正确。
- 用初始化结果再次更新，验证零变更。
- 用旧格式定义工作簿更新两次，验证第二次零变更。
- 用样例定义表和模板生成报警表，并与基线输出逐单元格对比。
