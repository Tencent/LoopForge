---
name: vibe-coding-workflow
description: >-
  Structured end-to-end vibe coding workflow from natural-language idea to
  verified, production-ready code. Use when building new features, iterating
  rapidly on UI/UX, or scaffolding full modules in this project.
---

# Vibe Coding Workflow — Fast, Complete, Zero-Regression

Follow this 5-stage loop whenever translating a high-level vibe prompt into working code.

## Stage 1: Frame & Lock the Spec (60 seconds)
- Extract the core user job, visual direction, and concrete acceptance criteria.
- Identify which files will be created or touched.
- If a design decision is unspecified, pick the highest-craft default and state it clearly rather than stalling on minor questions.

## Stage 2: Design Tokens & Data Contracts First
- Define/update TypeScript interfaces (`src/types/`) and CSS tokens (`src/index.css`) before building components.
- Ensure every interactive state (empty, filtered, selected, submitting, copied, error) is modeled explicitly.

## Stage 3: Vertical Slice Implementation
- Build complete, working vertical slices (graphics + UI + state + persistence) instead of half-finished skeletons.
- Zero `TODO`, zero placeholder alerts, zero unhooked buttons.
- Keep components modular (< 250 lines per file where practical) so future vibe-coding prompts can edit one concern cleanly without breaking others.

## Stage 4: Automated Build & Type Verification
Run the verification gate after every meaningful change:
```powershell
npm.cmd run build
```
Fix all TypeScript and bundler warnings/errors before moving on.

## Stage 5: Visual & Interactive Self-Audit
- Activate `ui-visual-audit` to verify layout, contrast, responsiveness, animation smoothness, and end-to-end user flows.
- Summarize what was built, how to run it, and the exact next vibe-coding prompt ideas the user can try.
