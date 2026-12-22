# Block Editor · 星空观测手记

**第 07 期**　/　海边天文社　·　周六夜间观测

今晚的目标是用肉眼找到 <mark>夏季大三角</mark>，再拍一张带有灯塔剪影的星空。选中这句话试试 *斜体*、**加粗** 或 <u>下划线</u>。

> [!TIP]
> 这是一篇可以直接编辑的手记。试着勾选任务、修改表格，或打开「分屏编辑」看看左侧的 Markdown 如何变化。

[跳转到相机实验室](#相机实验室)，或在路线表中拖选多个单元格试试复制。

## 行程一览

```mermaid
graph LR
  A[码头集合] --> B{天晴吗?}
  B -->|是| C([拍摄])
  B -->|否| D[讲故事]
```

<details>
<summary>下雨怎么办？</summary>

改在船屋集合，一起看上个月的照片。

</details>

## 图表

点图右上角的“编辑”改源码，改完点代码块右上角的“渲染”回到图。双指捏合缩放，按住拖动可以移动，点准星图标回到居中。

### 时序图

```mermaid
sequenceDiagram
  autonumber
  participant A as Lin
  participant B as 相机
  A->>+B: 按下快门
  alt 天气晴朗
    B-->>A: 一张星空照片
  else 有云
    B-->>-A: 一片漆黑
  end
  Note over A,B: 记得关掉手电
```

### 状态图

```mermaid
stateDiagram-v2
  direction LR
  [*] --> 架设
  架设 --> 拍摄 : 对焦完成
  state 拍摄 {
    [*] --> 曝光
    曝光 --> 检查
  }
  拍摄 --> 收工
  收工 --> [*]
```

### 类图

```mermaid
classDiagram
  class Star {
    <<abstract>>
    +String name
    +shine()* void
  }
  Star <|-- Vega
  Star <|-- Deneb
  Constellation "1" o-- "many" Star : 包含
```

### ER 图

```mermaid
erDiagram
  OBSERVER ||--o{ PHOTO : takes
  PHOTO }o--|| LENS : uses
  OBSERVER {
    string name PK "姓名"
    string role
  }
```

### 饼图

```mermaid
pie showData title 今晚的时间分配
  "拍摄" : 60
  "观测" : 30
  "交流" : 30
  "步行" : 20
```

### 甘特图

```mermaid
gantt
  title 今晚的安排
  dateFormat HH:mm
  axisFormat %H:%M
  section 准备
  白天构图 :done, a1, 19:40, 20m
  适应黑暗 :active, a2, after a1, 30m
  section 拍摄
  描出大三角 :crit, b1, after a2, 60m
  整理笔记 :after b1, 30m
```

### 思维导图

```mermaid
mindmap
  root((观星))
    器材
      相机
      三脚架
    目标
      夏季大三角
      银河
    记录
      照片
      日志
```

## 出发前

- [x] 查好日落时间，约好在旧码头碰面
- [x] 把相机电池充满，格式化备用存储卡
- [ ] 带上红光手电、星图和一壶热茶
- [ ] 在空白行输入 `/`，给自己加一项任务

## 今晚的路线

| 时间 | 地点 | 观测计划 | 停留 |
| :--- | :--- | :--- | ---: |
| 19:40 | 旧码头 | 趁天还亮，选好灯塔的构图 | 20 分钟 |
| 20:00 | 观景台 | 等眼睛适应黑暗，辨认第一颗亮星 | 30 分钟 |
| 20:30 | 北侧草坡 | 找到三颗主星，拍摄银河 | 60 分钟 |
| 21:30 | 营地 | 对照星图，交换各自的照片 | 30 分钟 |

---

## 一张不用指南针的星图

> 最先看见的是一颗星。等眼睛习惯了黑暗，才发现星与星之间也有路。

### 从织女星出发

1. 抬头找一颗明亮的蓝白色星星，那是**织女星**。
2. 顺着银河向南，找出两侧各有一颗小星相伴的**牛郎星**。
3. 回到银河的另一端，找到天鹅座尾部的**天津四**。[^triangle]

### 装备分工

- 林夏负责摄影
  - 广角镜头、三脚架、快门线
  - 备选机位：~~防波堤~~ **北侧草坡**
- 阿远负责记录
  - 画出星星与地平线的相对位置
  - 记录云量、风向和每次曝光的时间

## 相机实验室

设置 `ISO 1600`、光圈 `f/2.8`，关闭自动对焦。先拍一张试片，放大检查星点，再决定下一张怎么拍。

### 快门时间怎么算？

用「500 法则」粗估全画幅相机的曝光时间，焦距以毫米计。[^rule]

$$
t \approx \frac{500}{f}
$$

用 24 mm 镜头时，$500 / 24 \approx 20.8$ 秒。先从 **15 秒** 开始试拍。

```go
package main

import "fmt"

func main() {
    for _, lens := range []int{14, 24, 35, 50} {
        fmt.Printf("%d mm → %.1f 秒\n", lens, 500.0/float64(lens))
    }
}
```

> [!NOTE]
> 光线很暗时，红色手电也会在长曝光里留下痕迹。按快门前，记得提醒大家关灯。

## 快门开着的时候

长曝光时看一小段动画打发时间，下面是它的配乐。

![Blender 开放动画《Sintel》](media/sintel.mp4)

![《Sintel》配乐](media/sintel.m4a)

预告片在网上，点它之前不会联网。

![《Sintel》预告片](https://media.w3.org/2010/05/sintel/trailer.mp4)

《Sintel》© Blender Foundation，[durian.blender.org](https://durian.blender.org)，CC BY 3.0。

## 凌晨的记录

**22:15**　海风把云吹散了。第二张试片里，灯塔的光束刚好从银河下方扫过。

**22:40**　镜头上有一层薄雾。空气中的 H<sub>2</sub>O 凝成了小水珠，星点周围多了一圈柔光。

**23:05**　第一次拍到了流星。下次想试试把连续的照片叠成星轨，看看一小时里星空转过多少度。

### 回家以后

- [ ] 选出三张照片，在这里写上标题
- [ ] 去 [NASA 每日一图](https://apod.nasa.gov/apod/) 看看别人的星空
- [ ] 把手记保存成自己的 `.md` 文件

---

## 手记目录

[TOC]

[^triangle]: 夏季大三角是跨越天琴座、天鹰座和天鹅座的星群。

[^rule]: 这是经验估算。传感器分辨率、星星的位置和成片尺寸都会影响可接受的曝光时间。
