# Block Editor · A night under the stars

**Field notes 07**　/　Coastal Astronomy Club　·　Saturday night

Tonight we'll find the <mark>Summer Triangle</mark> by eye and frame the Milky Way above the lighthouse. Select a few words to try *italics*, **bold** or <u>underline</u>.

> [!TIP]
> This notebook is yours to edit. Check off a task, change a table cell or turn on **Split editor** to watch the Markdown change alongside your notes.

[Jump to the camera lab](#camera-lab) or drag across the route table to copy several cells.

## The plan at a glance

```mermaid
graph LR
  A[Meet at the pier] --> B{Clear sky?}
  B -->|yes| C([Photograph])
  B -->|no| D[Tell stories]
```

<details>
<summary>What if it rains?</summary>

We meet at the boathouse instead and go through last month's frames.

</details>

## Before we leave

- [x] Check sunset and agree to meet at the old pier
- [x] Charge the camera and clear a spare memory card
- [ ] Pack a red torch, a star chart and a flask of tea
- [ ] Type `/` on a blank line to add a task of your own

## Tonight's route

| Time | Stop | Plan | Stay |
| :--- | :--- | :--- | ---: |
| 19:40 | Old pier | Frame the lighthouse in daylight | 20 min |
| 20:00 | Lookout | Let our eyes adjust and find the first star | 30 min |
| 20:30 | North slope | Trace the triangle and photograph the sky | 60 min |
| 21:30 | Camp | Compare notes and trade photographs | 30 min |

---

## A map without a compass

> At first there was one star. Then my eyes adjusted, and I could see a path between them.

### Start with Vega

1. Look up for a bright blue-white star. That's **Vega**.
2. Follow the Milky Way south to **Altair**, flanked by two fainter stars.
3. Look back along the Milky Way for **Deneb**, the tail of the swan.[^triangle]

### Who brings what?

- Lin takes the photographs
  - Wide-angle lens, tripod and shutter release
  - Backup location: ~~breakwater~~ **north slope**
- Ari keeps the log
  - Sketch the stars relative to the horizon
  - Record cloud cover, wind and exposure times

## Camera lab

Start at `ISO 1600` and `f/2.8` with autofocus off. Take one frame and zoom in to check the stars before changing the settings.

### How long can we leave the shutter open?

For a full-frame camera, the 500 rule gives a rough exposure in seconds from a focal length in millimetres.[^rule]

$$
t \approx \frac{500}{f}
$$

At 24 mm, $500 / 24 \approx 20.8$ seconds. Let's start with **15 seconds**.

```go
package main

import "fmt"

func main() {
    for _, lens := range []int{14, 24, 35, 50} {
        fmt.Printf("%d mm → %.1f seconds\n", lens, 500.0/float64(lens))
    }
}
```

> [!NOTE]
> Even a dim red torch can leave a streak in a long exposure. Call out “lights off” before pressing the shutter.

## After dark

**22:15**　The sea breeze cleared the clouds. In our second frame the lighthouse beam swept just below the Milky Way.

**22:40**　A mist on the lens. Tiny drops of H<sub>2</sub>O gave every bright star a soft halo.

**23:05**　Our first meteor! Next time we'll stack consecutive exposures into star trails and measure how far the sky turns in an hour.

### Back home

- [ ] Pick three photographs and write captions here
- [ ] Visit [NASA's Astronomy Picture of the Day](https://apod.nasa.gov/apod/) for inspiration
- [ ] Save the notebook as your own `.md` file

---

## Notebook index

[TOC]

[^triangle]: The Summer Triangle spans three constellations, Lyra, Aquila and Cygnus.

[^rule]: This is an estimate. Sensor resolution, position in the sky and print size all affect how much motion you'll see.
