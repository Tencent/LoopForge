---
name: webgl-motion-graphics
description: >-
  Real-time WebGL, Three.js custom GLSL shaders, interactive particle/mesh
  scenes, and Framer Motion spring choreography. Use when building hero visual
  canvases, interactive backgrounds, 3D card optics, or high-FPS micro-interactions.
---

# WebGL & Motion Graphics Engineering

Use this skill to deliver a powerful, responsive, GPU-accelerated visual experience without sacrificing readability or frame rate.

## 1. Visual Architecture Layers
Separate the visual stack into three clean z-index layers so graphics amplify content instead of obscuring it:
- **Layer 0 (`z-0`, fixed/full-bleed):** WebGL / Three.js GLSL shader canvas (interactive iridescent mesh, flow-field particles, or subtle architectural grid).
- **Layer 1 (`z-10`, atmospheric veil):** Radial vignette + subtle film-grain overlay (`pointer-events-none`) to guarantee high text legibility over dynamic shaders.
- **Layer 2 (`z-20`, interactive UI):** Glassmorphic surfaces, crisp typography, cursor-reactive specular cards, and Framer Motion choreography.

## 2. Custom GLSL & Three.js Rules
1. **Interactive Uniforms:** Drive shader uniforms smoothly using damped interpolation (`lerp`) on `uMouse`, `uTime`, `uScroll`, and `uMode` so motion feels fluid and organic rather than jittery.
2. **Switchable Visual Modes:** Provide user-facing scene controls (e.g., *Prism Field*, *Neural Lattice*, *Minimal Horizon*) so users can experience multiple graphics modes or switch to a calm backdrop when reading.
3. **Strict Resource Hygiene:**
   - Clamp pixel ratio: `renderer.setPixelRatio(Math.min(window.devicePixelRatio, 2))`.
   - Handle `resize` with `ResizeObserver` or window listener.
   - Pause `requestAnimationFrame` when `document.hidden === true`.
   - Dispose `geometry`, `material`, and `renderer` in React `useEffect` cleanup.
4. **WebGL Fallback:** Wrap WebGL initialization in `try/catch`; if unsupported, fall back cleanly to an animated CSS/Canvas2D mesh gradient without throwing runtime errors.

## 3. Motion Choreography (Framer Motion)
- Use physical spring presets instead of linear easing:
  - Snappy UI feedback: `{ type: "spring", stiffness: 420, damping: 32 }`
  - Modal / Drawer glide: `{ type: "spring", stiffness: 300, damping: 30 }`
  - Staggered card reveals: `staggerChildren: 0.04` (fast enough to feel instant, never sluggish).
- Implement **Specular Pointer Tracking** on cards via CSS variables (`--mx`, `--my`) updated on `onPointerMove` — avoids React re-renders during mouse movement!
- Always honor `prefers-reduced-motion: reduce`.
