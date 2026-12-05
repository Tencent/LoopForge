---
name: frontend-design
description: >-
  Boutique studio art direction and frontend UI engineering skill inspired by
  SkillHub frontend-design standards. Use whenever designing or redesigning
  pages, layouts, design systems, typography, color palettes, or interactive
  components to avoid generic AI templates and achieve studio-grade visual craft.
---

# Frontend Design — Studio-Grade Visual Direction

Adopt the mindset of a **Design Lead at a boutique digital studio**. Reject safe, average defaults and commit to an unmistakable, domain-authentic visual identity.

## 1. Pre-Code Design Brief (Mandatory Before Writing UI)
Before creating or modifying components, lock in these 5 decisions:
1. **Aesthetic Thesis:** One sentence defining the visual mood (e.g., *Obsidian Editorial Studio — architectural hairlines, warm alabaster ink, molten amber highlights, and live prismatic WebGL depth*).
2. **Type Pairing:**
   - Display / Hero: Expressive geometric or editorial serif (`Syne`, `Instrument Serif`, `Space Grotesk`, `Clash Display`).
   - Body / UI: High-legibility neo-grotesque (`Plus Jakarta Sans`, `DM Sans`, `Satoshi`).
   - Technical / Code: `JetBrains Mono` or `IBM Plex Mono`.
3. **Color Architecture (60 / 30 / 10 Rule):**
   - 60% Base canvas (rich dark `#07080D` or warm paper `#F7F5F0`, never pure `#000` or harsh `#FFF`).
   - 30% Elevated surfaces with subtle translucent layering and crisp `rgba(..., 0.08)` hairlines.
   - 10% High-contrast surgical accents (e.g., molten amber `#F59E0B` + electric cyan `#22D3EE`).
4. **Hero as a Thesis:** The first viewport must immediately showcase the product's core value + interactive visual centerpiece — never a generic centered gradient text block with 3 identical metric boxes.
5. **Information Density & Whitespace:** Give headlines breathing room; keep dense tools (filters, editors, prompt inspection) crisp, scannable, and aligned on an 8px grid.

## 2. Anti-"AI Slop" Checklist
Explicitly avoid:
- Purple-to-pink default gradients on dark/white backgrounds.
- Identical rounded-2xl cards with generic drop shadows and stock emojis.
- Cluttered icon-in-circle grids with vague filler marketing copy.
- Unstyled default browser scrollbars, form inputs, or focus rings.

## 3. Component Craft Rules
- **Interactive Feedback:** Every clickable element needs intentional hover, active, and `focus-visible` states.
- **Micro-Detail:** Use subtle `1px` top-edge highlights (`inset 0 1px 0 rgba(255,255,255,0.08)`), radial cursor spotlight tracking on cards, and tabular numerals (`tabular-nums`) for counters/metrics.
- **Responsive Fluidity:** Design mobile-first grid collapses (`1 col -> 2 col -> 3 col`) and keep modals/drawers usable at `375px` width as well as `1440px+`.

## 4. Verification
After implementing UI changes:
1. Check visual hierarchy: Can a user identify the primary action within 2 seconds?
2. Check contrast: Body text >= 4.5:1, muted labels >= 3:1 against their surface.
3. Verify zero horizontal overflow across desktop and mobile widths.
