# Block editor：进度与接续指南

更新于 2026-12-24。目标：把 `ui/mdeditor` + `ui/richtext`（示例 `examples/block-editor`）做得扎实、可靠、准确、快速。
提交信息**不加** `Co-Authored-By`，其余遵守 `AGENTS.md`。

## 已完成

- 保存：文末空块、撤销恢复原写法；只改嵌套层级也会存对（`sameNesting`，`ui/richtext/markdown_source.go`）。
- `[[双链]]`、补全菜单、中文斜杠菜单。
- A：块带着子块一起选中、移动、复制、删除；拖动和 Tab 改层级；大文档只读改动附近的段落（`paras.go`、`stands.go`）。
- C：文件和图片的粘贴、拖入、排队、取消；示例的草稿附件、保存时搬运、恢复阅读位置（`files.go`、`position.go`）。
- D：表格排序，导出 HTML/PDF。
- E：链接预览卡片，系统拼写检查（`plugins/spellcheck`）。

A、C、D、E 都合并在 `worktree-agent-ad9e52e9be4937af6`。

## 检查结果（Windows）

- host/linux/darwin 的 build 和 vet、`mygo_noinspector`、js/wasm vet 通过；`go fix -diff` 的输出与改动前相同。
- 随机编辑测试通过；`hello`、`counter-native` 的体积不变。
- `go test ./...` 有 4 个包失败，改动前的 `53bae38a9` 在同一台机器上也失败：
  `internal/l10n`（`TestCatalogs`）、`plugins/automation`（`TestDiscovery*`）、`plugins/terminal`（`TestQuotePaths`）、`ui/video`（`TestReader*`、`TestStreamEnds`、`TestOpenDataContainers`、`TestFormatMatrix`）。
- 性能（同一测试、同一台机器，每次操作加一帧的中位数；改动后的计时精度约 1 ms）：

  | 段落数 | 打一个字：前 → 后 | 移动一块：前 → 后 |
  |---|---|---|
  | 1 千 | 0.5 → <1 ms | 1.5 → <1 ms |
  | 1 万 | 4.5 → 约 1 ms | 15.5 → 约 1 ms |
  | 5 万 | 21.6 → 约 2 ms | 81 → 约 5 ms |

## 还没做

- 没有在真实窗口里手动点过示例；macOS、Linux 上没有运行过拼写检查、PDF 导出和文件剪贴板。
- 没有跑 iOS、Android 的 vet。
- 示例里较早的界面文字仍有不少是英文（本次新增的都有中文）。

暂不做：协作、数据库视图、多栏布局。
