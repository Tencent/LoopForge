---
name: ui-visual-audit
description: >-
  Post-build visual, UX, accessibility, and performance QA checklist. Use after
  implementing or modifying UI components, shaders, or responsive layouts to
  catch visual defects, broken interactions, or performance regressions.
---

# UI & Visual Quality Audit

Run this checklist after `npm run build` succeeds.

## 1. Visual & Aesthetic Check
- [ ] First viewport clearly presents the product thesis, live graphics canvas, and primary CTA without crowding.
- [ ] Typography hierarchy (Display / Body / Mono) is loaded and visibly distinct.
- [ ] Glass/surface layers maintain readable text contrast over animated WebGL backgrounds.
- [ ] Cards align cleanly across 1-column (mobile), 2-column (tablet), and 3-column (desktop) breakpoints.

## 2. Interactive Flow Check
- [ ] Instant search filters across title, description, tags, and prompt content.
- [ ] Category, model, and sort controls combine cleanly without state glitches.
- [ ] Opening a prompt launches the live variable playground where `{{variable}}` tokens update compiled output in real time.
- [ ] Copy button provides clear visual confirmation ("Copied").
- [ ] Create Prompt modal validates inputs, publishes immediately to the feed, and persists across page reloads (`localStorage`).
- [ ] Upvote and Bookmark actions persist and update counts accurately.

## 3. Graphics & Performance Check
- [ ] WebGL canvas resizes smoothly without distortion or memory leaks.
- [ ] Switching shader modes (`Prism Mesh` / `Neural Lattice` / `Calm Grid`) updates smoothly.
- [ ] Reduced-motion toggle pauses heavy motion cleanly.
- [ ] Zero console errors or uncaught runtime exceptions.
