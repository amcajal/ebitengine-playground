# Tangram Collision Detection — Design Context

## Goal

Detect whether two tangram pieces (each represented by a PNG image with a transparent background) are overlapping, and **quantify** that overlap as a pixel count. The collision must be between the **actual visible shapes** painted on the PNGs, not just their rectangular bounding boxes.

---

## Why bounding-box (AABB) collision alone is not enough

Each `TangramPiece` holds a PNG image. The image has a transparent background — only the geometric shape (e.g. a triangle, a circle, etc.) is opaque. If we only checked whether the bounding rectangles of two pieces overlap, we would get **false positives**: the rectangles may intersect even though the actual shapes inside them do not touch at all.

Example:
- Piece A: a 100×50 PNG with a triangle that only occupies the left half. The right half is fully transparent.
- Piece B: a 100×50 PNG with a circle that only occupies the right half.

Their bounding boxes can overlap completely, yet the triangle and the circle never touch. A bounding-box check would incorrectly report a collision.

---

## Why geometric / SAT-based collision is also not ideal

An alternative is to describe each shape mathematically (vertices, edges) and use the **Separating Axis Theorem (SAT)** to detect overlap. This works well for simple convex polygons. However:

- It breaks for concave shapes.
- It requires maintaining a `GeoFigure` data model (vertices, area functions, etc.) for every shape.
- Adding a new shape means writing new math, not just adding a new PNG.

For a system where shapes are defined by their PNG assets and can be arbitrary, this approach becomes a maintenance burden.

---

## The chosen approach: pixel mask intersection

Since the shapes are defined by their PNG pixel data (opaque = inside the shape, transparent = outside), the collision check can operate directly on that pixel data. This is **shape-agnostic**: it works for any shape, no matter how complex, as long as it is encoded as a PNG with a transparent background.

### How it works

1. **AABB pre-check (cheap):** Compute the intersection rectangle of the two pieces' bounding boxes. If the rectangles do not overlap at all, return 0 immediately — no pixel scanning needed.

2. **Pixel scan over the overlap region only:** For each pixel `(x, y)` inside the intersection rectangle:
   - Look up the **alpha value** of piece A's image at the local offset `(x - pieceA.X, y - pieceA.Y)`.
   - Look up the **alpha value** of piece B's image at the local offset `(x - pieceB.X, y - pieceB.Y)`.
   - If **both** alpha values are `> 0` (i.e. both pixels are opaque / part of a visible shape), it is a **collision pixel** — increment the counter.

3. **Return the collision pixel count.** This integer represents how many pixels of the two shapes are physically overlapping. It can be used for any downstream logic (e.g. "overlap must be 0 to accept a placement", or "display overlap area in cm²").

The key insight of the mask: a transparent pixel on either image cancels the check for that coordinate. Only pixels where **both shapes are present** are counted.

---

## Why pixels must be pre-cached (GPU→CPU readback)

In Ebitengine, `*ebiten.Image` stores its pixel data on the **GPU** (graphics card memory). Asking for the colour of a single pixel — e.g. via `img.At(x, y)` — requires the GPU to send that data back to the CPU. Doing this inside a loop, once per pixel, makes that round-trip hundreds or thousands of times and is very slow.

### The fix: pre-cache pixel bytes at startup

Call `img.ReadPixels(buf []byte)` **once per image** when the game initialises. This reads the entire image's RGBA byte data into a plain Go `[]byte` slice in CPU memory. After that, looking up any pixel is just array indexing:

```go
// RGBA layout: each pixel is 4 bytes (R, G, B, A) stored row by row.
idx := (y*imageWidth + x) * 4
alpha := pixelCache[idx+3]
```

Since the rotated images are pre-built at startup anyway (see v2 implementation), their pixel caches can be built at the same time. No GPU involvement at collision-check time.

---

## Summary of the collision algorithm

```
Input:  pieceA, pieceB  (each with position X,Y and a pre-cached []byte pixel buffer)

1. Compute overlap rectangle:
     overlapX      = max(pieceA.X, pieceB.X)
     overlapY      = max(pieceA.Y, pieceB.Y)
     overlapRight  = min(pieceA.X + pieceA.Width,  pieceB.X + pieceB.Width)
     overlapBottom = min(pieceA.Y + pieceA.Height, pieceB.Y + pieceB.Height)

2. If overlapRight <= overlapX or overlapBottom <= overlapY → return 0 (no overlap)

3. collisionCount = 0
   For y in [overlapY .. overlapBottom):
     For x in [overlapX .. overlapRight):
       localAx = x - pieceA.X,  localAy = y - pieceA.Y
       localBx = x - pieceB.X,  localBy = y - pieceB.Y
       alphaA = pixelCacheA[(localAy * pieceA.ImageWidth + localAx) * 4 + 3]
       alphaB = pixelCacheB[(localBy * pieceB.ImageWidth + localBx) * 4 + 3]
       if alphaA > 0 AND alphaB > 0:
           collisionCount++

4. Return collisionCount
```

---

## Key properties of this design

| Property | Value |
|---|---|
| Shape-agnostic | ✅ Works for any PNG-defined shape |
| Adding new shapes | Just add a new PNG asset — no math changes |
| Accuracy | Pixel-perfect |
| Performance | Fast: AABB pre-filter + pre-cached bytes, check runs only on demand (button press), not every frame |
| Output | Integer pixel count — usable for binary yes/no or quantitative overlap logic |

---

## Future extension: free rotation angles and the Sutherland-Hodgman algorithm

### The problem with AABB under free rotation

The current collision logic relies on pieces rotating only at multiples of 90°. At those angles, the axis-aligned bounding box (AABB) of the piece is tight — it equals the actual shape's bounding box. This breaks under free rotation:

- A rectangle rotated 45° has an AABB that is significantly larger than the rectangle itself.
- Two pieces whose AABBs overlap may not actually intersect at all.
- Two pieces whose AABBs do not overlap may in fact be closer than the AABB suggests.

Using the AABB directly for the scan region under free rotation would produce wrong pixel counts (and wrong collision decisions).

### The solution: Sutherland-Hodgman (S-H) polygon clipping

The **Sutherland-Hodgman algorithm** clips one convex polygon against another convex polygon and returns the intersection as a new polygon. A rotated rectangle is a convex polygon (4 vertices), so S-H applies directly.

**Inputs to S-H:**
- The 4 corner vertices of piece A's rotated rectangle in screen coordinates.
- The 4 corner vertices of piece B's rotated rectangle in screen coordinates.

**Output:** A convex polygon (up to 8 vertices) representing the exact intersection area of the two rectangles. If the polygons do not intersect, S-H returns an empty polygon — this is the early exit (equivalent to the current AABB no-overlap check).

#### Computing the 4 corner vertices from a TangramPiece

Given a piece with top-left `(X, Y)`, original dimensions `(W, H)`, and rotation angle `θ` (in radians, around the piece centre), the 4 corners in screen space are computed by rotating each corner offset around the centre:

```
centre = (X + W/2, Y + H/2)

corners in local space (before rotation):
  (-W/2, -H/2),  (+W/2, -H/2),  (+W/2, +H/2),  (-W/2, +H/2)

each corner in screen space:
  screenX = centre.X + localX * cos(θ) - localY * sin(θ)
  screenY = centre.Y + localX * sin(θ) + localY * cos(θ)
```

### Bridging back to the pixel scan: AABB of the S-H polygon

The S-H output is a polygon, not a rectangle. To keep the pixel scan loop unchanged, compute the **axis-aligned bounding box of the S-H polygon** — simply the min/max of all its vertices' X and Y coordinates. This gives a rectangle that contains the intersection polygon.

The pixel scan then runs over this rectangle exactly as today, with **one additional guard**: before checking alpha values, verify that the current pixel `(x, y)` is actually inside the S-H intersection polygon (point-in-polygon test). Since S-H always produces a convex polygon, the point-in-polygon test is a simple sequence of cross products — cheap.

### What changes in the code

The current code already has an explicit seam for this transition (`computeOverlapRegion` and `OverlapRect` are marked `--- FUTURE SWAP POINT ---`). The required changes are:

| What changes | How |
|---|---|
| `TangramPiece.Width/Height` | Stop tracking AABB; instead compute 4 corner vertices on the fly from `X, Y, originalW, originalH, Rotation` |
| `isInsideBoard` | Replace AABB check with "all 4 corners are inside the board" vertex check |
| `computeOverlapRegion` | Replace AABB math with Sutherland-Hodgman; return the intersection polygon instead of `OverlapRect` |
| `OverlapRect` | Replace with a polygon type (e.g. `[]Vec2`); derive the scan rectangle as `min/max` of its vertices |
| Pixel scan loop (inner body) | Add one line: `if !pointInPolygon(x, y, polygon) { continue }` before the alpha check |
| `drawPiece` | **No change** — already uses `GeoM.Rotate` with the raw angle |
| `buildRotatedImageOnDemand` | Update canvas size to use the actual rotated bounding box instead of `effectiveDims` |

### Updated algorithm pseudocode (free rotation)

```
Input:  pieceA, pieceB  (each with X, Y, originalW, originalH, Rotation in radians)

1. Compute the 4 screen-space corner vertices of each piece.

2. Run Sutherland-Hodgman on the two vertex lists.
   If result polygon is empty → return 0 (no intersection).

3. Compute the AABB of the result polygon:
     scanMinX = min(vertex.X for all vertices)
     scanMinY = min(vertex.Y for all vertices)
     scanMaxX = max(vertex.X for all vertices)
     scanMaxY = max(vertex.Y for all vertices)

4. Build rotated images on demand (as today) and read their pixel bytes.

5. collisionCount = 0
   For y in [scanMinY .. scanMaxY):
     For x in [scanMinX .. scanMaxX):
       if NOT pointInConvexPolygon(x, y, resultPolygon): continue  ← new line
       localAx = x - pieceA.X,  localAy = y - pieceA.Y
       localBx = x - pieceB.X,  localBy = y - pieceB.Y
       alphaA = pixelBytesA[(localAy * imageWidthA + localAx) * 4 + 3]
       alphaB = pixelBytesB[(localBy * imageWidthB + localBx) * 4 + 3]
       if alphaA > 0 AND alphaB > 0:
           collisionCount++

6. Return collisionCount
```
