# Block editor：进度与接续指南

写于 2026-12-24。本地分支 `lazygitGo-development`，**只在本地提交，不推送**。
目标：把 `ui/mdeditor` + `ui/richtext`（示例 `examples/block-editor`）做得扎实、可靠、准确、快速。
提交信息末尾加 `Co-Authored-By: Claude Opus 5.6 <noreply@anthropic.com>`，遵守 `AGENTS.md`。

## 已完成并提交

| 提交 | 内容 |
|---|---|
| `b4be17598` | 文末空块存错；撤销恢复原写法；公式旁加粗；保存时不写光标处的空白；随机编辑测试；修好两个原本失败的测试 |
| `4c098310c` | `[[双链]]` 读写（`ui/richtext/wiki.go`，解析器 `ExtWikiLinks`） |
| `e55d8939b` | 补全菜单 `Options.Completers`、斜杠命令 `SlashItem.Action`、`、`/`／` 触发；示例的中文块名、拼音、日期、笔记、提及（`examples/block-editor/commands.go`） |
| `cd0a8e5c3` | 以上功能的文档 |

已跑：`ui/mdeditor`、`ui/richtext`、`ui/markdown`、示例的测试通过。
**未跑**：全平台构建、全仓库测试、程序体积、性能。

## 子代理（写本文时都在运行，未合并）

工作树在 `.claude/worktrees/agent-<id>`，分支 `worktree-agent-<id>`。
会话中断后代理可能停在半路，**改动可能还没提交，不要删工作树**。

| id | 任务 |
|---|---|
| `a650d2bda419ce8bf` | A：块层级、拖动改层级、Tab 缩进、大文档提速。起点是 `53bae38a9`，早于上面所有提交 |
| `aba08aff8f6b864c0` | C：文件粘贴/拖入全流程、去掉 8 张图上限、恢复阅读位置 |
| `ad99a2a2a405c8573` | D：表格按列排序、导出 HTML/PDF |
| `ad9e52e9be4937af6` | E：链接悬停预览、系统拼写检查 |

已通知 C、D、E：处理 `wiki:` 地址，并在自己的工作树里先合并本分支。

C 的要求（用户特别强调，文件从哪来、放到哪都要考虑清楚）：
- 来源：单个、多个、混合文件，文件夹，截图，文件管理器复制的文件，`.md`，音视频。
- 插入位置：拖放落在鼠标松开处，粘贴落在光标处；表格、代码块、列表、选区内都要合法；多个文件算一步撤销。
- 存放：已保存文档默认放 `assets`；已在文档文件夹内的只引用；外部文件询问复制还是链接并记住；未保存文档先暂存，首次保存时搬过去并改引用。
- 重名不覆盖；失败不留半个文件；复制时不卡界面；连续拖入要排队。

## 怎么继续

1. 查看每个工作树：
   `git -C .claude/worktrees/agent-<id> status --short` 和 `git -C .claude/worktrees/agent-<id> log --oneline -5`。
   没做完的，在该工作树里接着做，或让新会话按上表的任务继续。
2. 逐个检查 diff，再合并到 `lazygitGo-development`，每合并一个就跑
   `go test ./ui/mdeditor ./ui/richtext ./examples/block-editor`。先合并 A。
   易冲突：`options.go`、`messages.go`、`editor.go`、`slash.go`、`handles.go`、`document.go`、示例的 `main.go`。
3. 给示例补齐新界面文字的中文，更新 `docs/ui/markdown-editor-parity.md`。
4. 全部检查（命令见 `AGENTS.md`）：host/linux/windows 的 build 和 vet、`mygo_noinspector`、js/wasm vet、`go fix -diff`、`go test ./...`、`counter-native` 与 `hello` 的体积对比。
   `go fix -diff` 在 `ui/markdown/parser/lazy_tree_test.go` 和 `ui/richtext/extensions_test.go` 有输出，这两个文件本次没改过。
5. 最后单独测性能，不要同时跑别的。改动前的基线（Ryzen 9800X3D）：

   | 段落数 | 打一个字 | 移动一块 |
   |---|---|---|
   | 1 千 | 3.6 ms | 11 ms |
   | 1 万 | 28 ms | 116 ms |
   | 5 万 | 135 ms | 571 ms |

   打字约 77% 的时间花在 `indexStands`（`ui/mdeditor/stands.go`）。

暂不做：协作、数据库视图、多栏布局。
