// Copyright 2026 The Ebiten Authors
//
// Licensed under the Apache License, Version 2.0 (the "License");
// you may not use this file except in compliance with the License.
// You may obtain a copy of the License at
//
//     http://www.apache.org/licenses/LICENSE-2.0
//
// Unless required by applicable law or agreed to in writing, software
// distributed under the License is distributed on an "AS IS" BASIS,
// WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
// See the License for the specific language governing permissions and
// limitations under the License.

//go:build ignore

//kage:unit pixels

package main

var Progress float
var ScreenWidth float
var FadeWidth float
var WipeActive float

func Fragment(dstPos vec4, src0Pos vec2, color vec4) vec4 {
	c := imageSrc0UnsafeAt(src0Pos)
	if WipeActive < 0.5 {
		return c
	}

	pos := dstPos.xy - imageDstOrigin()
	distFromRight := ScreenWidth - 1.0 - pos.x

	// Mask fixed to the viewport: transparent zone grows from the right edge.
	// Linear ramp over FadeWidth pixels (drawMask-style soft edge, not per-texel stairs).
	t := (distFromRight - (Progress - FadeWidth)) / FadeWidth
	m := clamp(t, 0.0, 1.0)
	return vec4(c.rgb * m, c.a * m)
}
