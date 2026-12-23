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

### Mental model: board space vs image space

The overlap rectangle and the pixel buffers use **different coordinate systems**. Keeping these three steps in mind is usually enough to reason about the loop:

1. **Overlap rect → “walk this region on the board.”**  
   The intersection of the two pieces’ bounding boxes is a rectangle in **board** coordinates `(x, y)`. The nested loops only decide *which board pixels to test*—they are not direct indexes into either image.

2. **`(x - piece.X, y - piece.Y)` → “which pixel inside this piece’s rotated image corresponds to that board point?”**  
   For each board pixel `(x, y)`, subtract each piece’s top-left `(X, Y)` to get **local** coordinates inside that piece’s axis-aligned placement box. Those locals index the **full** rotated bitmap for that piece (same layout as `buildRotatedImageOnDemand` / drawing). Piece A and piece B use the *same* `(x, y)` but different subtractions, so you get two lookups—`localA` and `localB`—for one board location.

3. **Alpha at `idxA` and `idxB` → both opaque ⇒ collision at `(x, y)` on the board.**  
   Row-major RGBA: `idx = (localY * imageWidth + localX) * 4 + 3` for the alpha byte. If both alphas are `> 0`, the visible shapes overlap at that **board** pixel (increment count; optional highlight overlay in v4/v5).

The rotated CPU buffers are whole-piece images, not a crop the size of the overlap rect. The overlap rect only limits **where you walk on the board**.

---

## Getting pixel data on the CPU (GPU→CPU readback)

In Ebitengine, `*ebiten.Image` lives primarily on the **GPU**. Calling `img.At(x, y)` (or equivalent per-pixel readback) inside the collision loop would trigger a GPU→CPU round trip **once per pixel** and is far too slow.

### The rule: bulk `ReadPixels`, then index in Go

Call `img.ReadPixels(buf []byte)` **once per bitmap you need to sample**, then use slice indexing for every pixel in the scan:

```go
// RGBA layout: each pixel is 4 bytes (R, G, B, A) stored row by row.
idx := (localY*imageWidth + localX) * 4
alpha := pixelBytes[idx+3]
```

Use **local** `(localX, localY)` from the mental model above, not raw board `(x, y)` (unless they happen to coincide with a piece at the origin).

### How the demos do it (versions)

| Version | Rotated bitmaps | When `ReadPixels` runs |
|--------|------------------|-------------------------|
| **v2 / v3** | Four rotation variants pre-built per piece | Once at init (after the game loop can run—see v3 comments); collision only touches cached `[]byte` |
| **v4 / v5** (current) | `buildRotatedImageOnDemand` per piece at **check** time | Once per piece **per collision check** (e.g. key **C**), not every frame |

Current code does **not** require four rotated images at startup. On demand, it renders the piece at its current rotation into a small off-screen image, reads the whole buffer once, then runs the board-space loop. An optional optimization is to cache those bytes when rotation/art does not change; v2/v3 chose to pre-build all 90° variants instead.

---

## Summary of the collision algorithm

```
Input:  pieceA, pieceB  (each with position X,Y, rotation, and CPU RGBA bytes for the rotated bitmap—cached or read on demand)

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
       alphaA = pixelBytesA[(localAy * widthA + localAx) * 4 + 3]
       alphaB = pixelBytesB[(localBy * widthB + localBx) * 4 + 3]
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
| Performance | Fast enough for this demo: AABB pre-filter + bulk `ReadPixels` (not per-pixel GPU readback); check on demand (e.g. button press), not every frame |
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
