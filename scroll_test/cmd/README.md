# cmd — Ebitengine Scroll Playground

Each subdirectory is a standalone runnable experiment (`go run ./cmd/<name>/`).
They are listed roughly in the order they were built, from simplest to most
complex.

---

## Foundational experiments

### `basic`
Infinite horizontal scroll of a single pre-composited image (sicilia blended
into parma via the gradient mask). The simplest possible scrolling loop — no
galaxy generation, no transitions.

### `masks`
CLI tool (no window). Loads sicilia, parma and the gradient mask, runs
`compose.FadeOverlay`, and writes the result to `out.png`. Used to verify the
compose package in isolation.

### `spaceship`
No background. A spaceship sprite that moves around the screen with WASD /
arrow keys, switching directional sprites. Used to prototype the player
entity before integrating it with a scrolling background.

### `frontback`
Infinite scroll with a manual **crossfade** transition (press `T`). The
incoming image is drawn fully opaque underneath; the outgoing image fades out
on top via a decreasing alpha. Demonstrates the `colorm.ColorM` alpha trick.

### `fadeout`
Infinite scroll with a manual **wipe** transition (press `T`). Three images
are laid end-to-end on a virtual tape (outgoing → pre-composited blend →
incoming) and the viewport scrolls through them. The blend image is built with
`compose.FadeOverlay` + gradient mask. Demonstrates spatial vs. temporal
transitions.

### `leftright`
Infinite scroll with a GPU-side **shader wipe** transition (press `T`). A
custom Kage shader (`wipe.go`) draws a soft-edge mask that moves right-to-left
across the front image, revealing the back image underneath. Demonstrates
`ebiten.DrawRectShader`.

---

## Galaxy background experiments

These use [8-Bit Hubble Golang](https://github.com/amcajal/8_bit_hubble_golang)
to procedurally generate the background images.

### `neonknights`
Infinite scroll of a procedurally generated galaxy strip. Implements automatic
**front-back wipe transitions** between galaxies: when the scroll reaches the
end of a strip the viewport travels through a 3-segment tape (front → composite
→ back). Press `T` to trigger manually. The reference implementation for the
tape-wipe transition pattern.

### `scrollParallax`
One procedurally generated galaxy, **5 independent layers** (background,
small/medium/large sprites, special sprites). Each layer scrolls at a different
speed (`i × baseSpeed`), layer 0 is static. No transitions. Demonstrates
parallax depth using `RetainLayers: true`.

### `animatedBg`
One procedurally generated galaxy with **8 animation frames** (`Animated:
true`). Both scroll offset and frame index advance independently every tick,
giving the illusion of blinking stars while the background scrolls. No
transitions.

---

## Versioned game prototypes

Each `vN` builds on the previous one, keeping background and entity concerns
cleanly separated.

### `v1`
Galaxy background (infinite scroll, auto-wipe transitions after N laps) +
player spaceship (WASD movement). Background logic lives in the `galaxyBg`
sub-package; spaceship logic in `spaceshipt`.

### `v2`
Same as v1, with internal refactors to the spaceship package. Window title
still reads "v1" — the version bump was structural, not feature-driven.

### `v3`
Adds **enemies and projectiles** on top of v2. The `entity` package introduces
a unified `Entity` type (friend / enemy / projectile) with AABB collision
detection. Press `P` to fire. Auto-wipe transitions in the background continue
to run independently.

### `v4`
Full rewrite of the background layer. Combines **animated frames** (8-frame
blinking cycle), **parallax scrolling** (5 layers at different speeds), and
**automatic transitions** in a single `Background` struct. No entity logic yet.
The reference implementation before the tape-system refactor.

### `v5`
Replaces v4's monolithic background with a **tape system**: each of the 5
parallax layers is an independent `Tape` struct that owns its images, speed,
and an optional `Transition` interface. Two transition types are implemented:

| Type | File | Effect |
|---|---|---|
| `CrossFadeTransition` | `crossfade.go` | Temporal — front alpha fades to 0 over time |
| `WipeTransition` | `wipe.go` | Spatial — 3-segment tape scrolled through the viewport |

A **builder** (`builder.go`) exposes named modes via a single entry point:

```go
bg, err := background.New(background.ModeAnimatedParallaxCrossFade)
```

Available modes:

| Constant | Tapes | Frames | Transition |
|---|---|---|---|
| `ModeStaticImage` | 1 | 1 | none |
| `ModeInfiniteScroll` | 1 | 1 | none |
| `ModeScrollFrontBack` | 1 | 1 | CrossFade |
| `ModeScrollWipe` | 1 | 1 | Wipe |
| `ModeAnimated` | 1 | 8 | none |
| `ModeParallax` | 5 | 1 | none |
| `ModeAnimatedParallax` | 5 | 8 | none |
| `ModeAnimatedParallaxCrossFade` | 5 | 8 | CrossFade |

Change `activeMode` in `main.go` to switch between all modes without touching
any other code.

### `v6`  ← **current focus**
Strips out animation and parallax to focus entirely on **seamless galaxy
transitions** at the tape level. All 5 tapes share the same scroll speed (no
depth effect). Key properties:

- **Image size**: 1500 × 360 px per generated strip (wider than the 640 px
  screen to give ~25 s of scroll per galaxy at 60 TPS).
- **SeamlessRollTransition** (`seamlessroll.go`): perpetual — draws the current
  strip at `−scrollX` and the next strip immediately to its right at
  `−scrollX + StripWidth`. Never signals `IsDone`, so the swap logic is
  handled centrally by `Background.Update` on each full-lap tick.
- **Background blend seam** (`blendbg.go`): tape 0 (the dense starfield
  background) has its rightmost 150 px pre-composited with the next
  background's rightmost 150 px via a linear gradient mask (α 0 → 255).
  This smooths the colour transition between galaxies (e.g. cosmic-latte →
  black) without any runtime shader work. Tapes 1–4 are sparse sprite layers
  where the hard cut is imperceptible.
- **Sync + async generation**: two galaxies are generated synchronously at
  startup (A current, B next) so the first frame is never blank. After each
  swap a goroutine generates the following galaxy and hot-replaces
  `nextFrames` under a mutex — safely completing long before the viewport
  reaches the blend zone.

```go
bg, err := background.New() // no mode parameter in v6
```
