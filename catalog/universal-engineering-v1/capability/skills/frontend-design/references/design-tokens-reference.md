# Hệ Thống Token Thiết Kế & Bảng Màu Studio (`design-tokens-reference.md`)

## 1. Công Thức Màu 60 / 30 / 10 (Obsidian Editorial Studio)
```css
:root {
  /* 60% Base Canvas — giàu chiều sâu, không dùng đen kịt #000 */
  --bg-obsidian: #07080d;
  /* 30% Elevated Glass Surfaces — phân tầng bằng blur + viền 1px */
  --bg-elevated: rgba(15, 18, 28, 0.72);
  --border-hairline: rgba(244, 242, 236, 0.09);
  /* 10% High-Contrast Surgical Accents */
  --accent-amber: #f59e0b;
  --accent-cyan: #22d3ee;
  --ink-primary: #f4f2ec;
  --ink-secondary: #a6adbe;
}
```

## 2. Bảng Cặp Font Chuẩn Studio (Không Dùng Inter Đơn Điệu)
- **Editorial Tech:** `Syne` (Display) + `Instrument Serif Italic` (Điểm nhấn) + `Plus Jakarta Sans` (Body) + `JetBrains Mono` (Code).
- **Minimal SaaS:** `Space Grotesk` (Display) + `DM Sans` (Body) + `IBM Plex Mono` (Code).
- **Báo chí / Nghiên cứu:** `Fraunces` (Display) + `Plus Jakarta Sans` (Body) + `JetBrains Mono` (Dữ liệu).
