---
name: hmi-alarm
description: 通过命令行在 TIA DB/UDT 与报警定义 Excel 之间转换：init 生成空白定义表，update 更新节点并保留人工报警配置，generate 生成 WinCC 离散量报警表。处理 TIA DB/UDT 导出文件、Alarm_UDT 定义表、WinCC 模板或更新报警清单时使用。
---

# hmi-alarm CLI

## 何时使用

- 用户给了 TIA Portal 导出的 `.db` / UDT 文件，需要首次建立报警定义清单。
- 用户已有报警定义 `.xlsx` / `.xlsm`，DB 结构变化后需要更新定义表。
- 用户需要根据定义表和 WinCC 模板生成离散量报警表。
- 用户需要把旧 `legacy-defs.xlsm` 的 `Legacy_UDT` 表转成标准定义文件。
- 不用于修改 PLC 程序、操作 TIA Portal 或执行 Excel 宏。

## 运行前检查

1. 工作目录通常是项目根目录，可执行文件是 `hmi-alarm.exe`。
2. 如果可执行文件不存在，先构建：`go build -o hmi-alarm.exe .`。
3. 在 Windows 中直接运行 `hmi-alarm.exe`；如果当前目录不在 PATH 中，可使用 `.\hmi-alarm.exe` 或完整路径。
4. 每次命令只写成一行，不要用 `\` 或反引号续行。路径含空格或中文时加双引号。
5. 运行前确认输出文件不存在；若存在，只有用户明确同意覆盖时才加 `--overwrite`，否则换一个输出路径。

## 硬性规则

- 业务输入输出只使用 TIA `.db` 文本和 `.xlsx` / `.xlsm` 工作簿；JSON 只能作为日志查看，绝不能用 JSON 代替定义或模板输入。
- `--out` 必须是 `.xlsx`；`--defs`、`--template` 可以是 `.xlsx` 或 `.xlsm`。
- 每个 `--db` 文件必须包含 `DATA_BLOCK`，且文件基本名必须等于其中某个 `DATA_BLOCK` 名字（不区分大小写，不带扩展名）。文件名不一致时命令会失败，需要重命名导出文件或修正源文件。
- `--db` 可以重复传入，所有相关 DB 都要传入。定义表可能同时包含 `DB_Main` 和 `DB_Aux`；遗漏一个 DB 时，`update` 会删除并记录这个 DB 的行。
- 多个 `--db` 按命令行顺序合并解析。
- `--udt` 只读取 `TYPE` 定义，不参与 Data Block 文件名校验，可以重复传入。
- 不要修改原始输入文件。输出写到新文件或用户指定路径。
- 不要改定义表的 `Component_Type`、`Symbolic_Name`、`Type`、`TIA_Comment`、`Update_Status` 结构列，除非用户明确要求调整结构；用户维护的报警配置是 D–H 列（`SCADA`、`HMI`、`Alarm_Text`、`Remedy_Text`、`Alarm_Severity`）。

## 标准流程

1. 判断任务：
   - 没有定义文件 -> `init`。
   - 有定义文件，DB/UDT 有新版本 -> `update`。
   - 需要生成 WinCC 离散量报警表 -> `generate`。
   - 旧工作簿转换 -> 用旧工作簿跑 `update`。
2. 执行命令后检查退出码：
   - `0` 成功。
   - `1` 运行或输出失败，查看 stderr 和 JSON 日志的 `status`、`error.message`、`warnings`。
   - `2` 命令行参数错误，检查必填参数和文件扩展名。
3. 用日志核对结果，再向用户报告生成的文件路径和关键统计。

## 子命令

### init：首次生成空白定义表

```bash
hmi-alarm.exe init --db DB_Main.db --out alarm-defs.xlsx --log init-log.json
```

多 DB：

```bash
hmi-alarm.exe init --db DB_Main.db --db DB_Aux.db --out alarm-defs.xlsx --log init-log.json
```

可选参数：`--udt FILE`（可重复）、`--overwrite`、`--strict`、`--verbose`。

行为：

- 生成工作表 `Alarm_UDT`，共 9 列 A–I：`Component_Type`、`Symbolic_Name`、`Type`、`SCADA`、`HMI`、`Alarm_Text`、`Remedy_Text`、`Alarm_Severity`、`TIA_Comment`。
- 深度优先前序列出根对象的全部节点：中间节点显示 UDT / `Struct` / `Array[...]`，叶子显示基础类型；`Array` 元素为基础类型时不展开，元素为 UDT 或匿名 `Struct` 时继续展开。
- `Component_Type` 只写根对象，不单独写中间 UDT 类型。
- `TIA_Comment` 自动填写；D–H 报警配置全部留空；不生成 `Update_Status` 列。
- 节点数量取决于 DB/UDT 内容，以 `init-log.json` 的 `summary` 为准。
- 成功时 stdout 输出 `initialized <out>: N root objects, M nodes (K warnings)`。

### update：按新 DB 结构更新报警定义

```bash
hmi-alarm.exe update --db DB_Main.db --defs alarm-defs.xlsx --out alarm-defs.next.xlsx --log update-log.json
```

多 DB：

```bash
hmi-alarm.exe update --db DB_Main.db --db DB_Aux.db --defs alarm-defs.xlsx --out alarm-defs.next.xlsx --log update-log.json
```

旧工作簿转换：

```bash
hmi-alarm.exe update --db DB_Main.db --defs "legacy-defs.xlsm" --defs-sheet "Legacy_UDT" --out alarm-defs.xlsx --log update-log.json
```

可选参数：`--udt FILE`（可重复）、`--defs-sheet NAME`（默认 `Alarm_UDT`）、`--overwrite`、`--strict`、`--verbose`。

行为：

- 标准输出为 10 列 A–J，在 A–I 后增加 `Update_Status`；工作表名固定为 `Alarm_UDT`。
- 输入定义表带 `.` 的 `Symbolic_Name` 视为已展开定义；否则视为旧式直接成员定义。程序自动选择比较方式。
- 保留已有行的 D–H 配置，更新 `Type` 和 `TIA_Comment`。
- 新增行写 `Update_Status=Added`，D–H 留空。
- 内容有变化的已有行写 `Update_Status=Updated`；无变化留空。
- 被删除的行不出现在新表中，只在日志 `changes` 中记录 `removed`。
- 输出保留输入定义表的表头/数据样式、列宽、行高和冻结窗格；旧表没有的列使用回退样式。
- 成功时 stdout 输出 `updated <out>: N rows (A added, U updated, R removed, W warnings)`。
- 相同输入再次更新应得到 `added=0, updated=0, removed=0`（可用新输出路径再跑一次验证）。

### generate：生成 WinCC 离散量报警表

```bash
hmi-alarm.exe generate --db DB_Main.db --defs alarm-defs.xlsx --template "alarm-template.xlsm" --template-sheet CFG-DiscreteAlarms --out HMI_Alarms.xlsx --log HMI_Alarms.log.json
```

多 DB：

```bash
hmi-alarm.exe generate --db DB_Main.db --db DB_Aux.db --defs alarm-defs.xlsx --template "alarm-template.xlsm" --template-sheet CFG-DiscreteAlarms --out HMI_Alarms.xlsx --log HMI_Alarms.log.json
```

可选参数：`--udt FILE`（可重复）、`--defs-sheet NAME`（默认 `Alarm_UDT`）、`--template-sheet NAME`（默认 `CFG-DiscreteAlarms`）、`--log FILE`（默认 `<out>.log.json`）、`--overwrite`、`--strict`、`--verbose`。

行为：

- 每个 DB 顶层实例作为一个 `Entry`；按 `Component_Type` 匹配定义表中的根 UDT。
- 只有叶子 `Bool` 且 `HMI` 为真、`Alarm_Text` 非空、`Alarm_Severity` 非空且不是 `Info` 的行会生成报警。
- `HMI` 真值可写 `X`、`1`、`TRUE`、`YES`（不区分大小写）。
- `SCADA` 列当前不参与生成逻辑。
- `Info` 级别跳过并计入 `skippedInfoSeverity`，不产生报警。
- 中间节点本身（UDT / `Struct` / `Array`）不生成报警；展开定义中若中间节点行被标 `HMI=X`，会产生 `NON_BOOL_ALARM` 警告。数组元素是 UDT 或匿名 `Struct` 时，其子节点仍按正常规则生成。
- 模板第 1 行是表头，第 2 行是占位符模板行。支持 `{ID}`、`{Entry}`、`{Symbol}`、`{Alarm_Text}`、`{Remedy_Text}`、`{Alarm_Severity}`；`{Symbol}` 是完整触发路径，`Name` 列自动使用清洗后的名字，`ID` 列从 1 连续重编。
- 输出工作表固定为 `HMI_Alarms`。
- 成功时 stdout 输出 `generated <out>: N alarms from M DB entries (W warnings)`。

## 校验清单

每次运行后都要读取 JSON 日志，不要只看 Excel 是否生成：

- 确认 `status` 为 `success`，`error` 不存在。
- `init-log.json`：核对 `summary.types`、`summary.members`、`summary.commentedMembers`；输出表应有 A–I 九列表头，D–H 为空，无 `Update_Status` 列。
- `update-log.json`：核对 `summary` 的 `added`、`updated`、`removed`、`udtAdded`、`udtRemoved`；查看 `changes`：
  - `updated` 的 `columns` 只包含变化的列及 `oldValue` / `newValue`。
  - `added` / `removed` 只有 `symbolicName`。
  - `removed` 的行不应出现在输出表。
  - 输出表应有 A–J 十列表头，已有行 D–H 与输入一致。
  - 可再用新输出路径跑一次 `update`，确认二次运行零变更。
- `<out>.log.json`：核对 `counts.alarms`、`counts.dbEntries`、`counts.skippedNonBool`、`counts.skippedEmptyText`、`counts.skippedInfoSeverity`；确认输出行数等于 `alarms`（不含表头）。
- 有任何 `warnings` 时，向用户说明警告代码和影响；用户要求严格校验时使用 `--strict`。

可以用可用的表格查看工具或 Python/openpyxl 抽查工作簿表头、行数和关键单元格。不要依赖 JSON 日志作为业务数据来源。

## 常见错误和处理

- `output ... already exists; pass --overwrite to replace it`：换输出路径；确认后加 `--overwrite`。
- `file name "X" does not match DATA_BLOCK "Y"`：DB 导出文件名与块名不一致，重命名文件或重新导出。
- `no DATA_BLOCK found`：传入了不含 `DATA_BLOCK` 的文件，检查 `--db`。
- `worksheet "..." not found`：检查 `--defs-sheet` / `--template-sheet` 名称。
- `has no header row with Component_Type, Symbolic_Name and Type`：定义表缺少必要表头或格式不对。
- `duplicate definition for ...`：定义表内 `Component_Type` + `Symbolic_Name` 大小写不敏感重复，需要用户先清理。
- `strict mode: N warning(s) found`：存在警告；查看日志 `warnings`，确认无影响后再去掉 `--strict` 或修复数据。
- 生成结果为 0 条：通常是 `init` 后尚未填写 `HMI` / `Alarm_Text` / `Alarm_Severity`，或定义表 `Component_Type` 与 DB 顶层实例类型不匹配，或只填了 `Info` 级别。

## 决策要点

- `init` 生成的表需要用户先填写 D–H 才能生成报警，不要把空白表直接拿去 `generate` 期待结果。
- DB 顶层实例类型来自 `--db` 文件中的 `DATA_BLOCK` 实例声明；`Component_Type` 需与这些 UDT 类型名对应。
- 多个 DB 都要通过 `--db` 传入，尤其 `update`，否则遗漏 DB 的行会被当作删除。
- 定义表格式自动识别：有带 `.` 的 `Symbolic_Name` 即按展开节点处理，否则按旧式直接成员处理。
- 完整用法、字段定义和日志结构见项目 `README.md`。
