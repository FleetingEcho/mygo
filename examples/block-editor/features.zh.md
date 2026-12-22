# 功能展示

运行方式：`go run ./examples/block-editor examples/block-editor/features.zh.md`

点一下图回到它的源码，光标离开后又变回图。在图上双指捏合，或按住 Cmd/Ctrl 滚轮缩放；放大后拖动平移，点右下角百分比复位。

## 流程图

```mermaid
flowchart LR
  subgraph S[服务端]
    DB@{ shape: cyl, label: "数据库" } --> API[接口]
  end
  U([用户]) --> S
  S --> C@{ shape: diam, label: "成功?" }
  C -->|是| Y((完成))
  C -.->|否| U
```

## 时序图

```mermaid
sequenceDiagram
  autonumber
  participant A as 浏览器
  participant B as 服务器
  A->>+B: 登录
  alt 密码正确
    B-->>A: 令牌
  else 密码错误
    B-->>-A: 拒绝
  end
  Note over A,B: 全程 HTTPS
```

## 状态图

```mermaid
stateDiagram-v2
  direction LR
  [*] --> 待办
  待办 --> 进行中 : 开始
  state 进行中 {
    [*] --> 编码
    编码 --> 评审
  }
  进行中 --> 完成
  完成 --> [*]
```

## 类图

```mermaid
classDiagram
  class Animal {
    <<abstract>>
    +String name
    +eat()* void
  }
  Animal <|-- Duck
  Animal <|-- Fish
  Duck "1" *-- "many" Feather : has
  Fish o-- Scale
```

## ER 图

```mermaid
erDiagram
  CUSTOMER ||--o{ ORDER : places
  ORDER ||--|{ LINE_ITEM : contains
  CUSTOMER {
    string id PK "编号"
    string name
  }
```

## 饼图

```mermaid
pie showData title 代码构成
  "Go" : 86
  "文档" : 9
  "其他" : 5
```

## 甘特图

```mermaid
gantt
  title 发布计划
  dateFormat YYYY-MM-DD
  excludes weekends
  section 设计
  调研 :done, a1, 2026-01-05, 5d
  原型 :active, a2, after a1, 4d
  section 开发
  编码 :crit, b1, after a2, 10d
  发布 :milestone, after b1, 0d
```

## 思维导图

```mermaid
mindmap
  root((编辑器))
    内容块
      表格
      代码
    图表
      Mermaid
    媒体
      视频
      音频
    导出
```

## 暂不支持的图会显示代码

```mermaid
gitGraph
  commit
  branch dev
  commit
```

## 视频和音频

![一段测试视频](media/clip.mp4)

![一段测试音频](media/tune.m4a)

## 折叠

点标题左边的小三角折叠整节，也可以把光标放在标题上按 Cmd+Enter。

<details>
<summary>点开看看折叠块</summary>

折叠块里的内容可以照常编辑。

- 第一项
- 第二项

</details>

## 多块选择

光标放在某一块里按 Esc 选中它，Shift+上下扩选，Cmd+Shift+上下移动，Cmd+D 复制，Backspace 删除，Enter 回到编辑。

第一段。

第二段。

第三段。

## 相邻的代码块

下面两个代码块中间只有一个空行，应当保持为两块。

```go
x := 1
```

```go
y := 2
```
