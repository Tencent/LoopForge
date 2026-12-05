# Mẫu GLSL Shader & Tối Ưu Vòng Lặp 60fps (`shader-performance-patterns.md`)

## 1. Mẫu Damped Lerp Chống Giật Chuột & Cuộn
```ts
const currentMouse = new THREE.Vector2(0.5, 0.5);
const targetMouse = new THREE.Vector2(0.5, 0.5);
// Trong requestAnimationFrame:
currentMouse.lerp(targetMouse, 0.06);
uniforms.uMouse.value.copy(currentMouse);
```

## 2. Checklist Quản Lý Bộ Nhớ WebGL (Tránh Memory Leak)
- [ ] `renderer.setPixelRatio(Math.min(window.devicePixelRatio, 2))`
- [ ] Tạm dừng cập nhật thời gian khi `document.hidden === true`
- [ ] Trong `useEffect` cleanup: gọi `cancelAnimationFrame(rafId)`, tháo mọi `EventListener`, gọi `.dispose()` trên mọi `Geometry`, `Material`, `Texture` và `WebGLRenderer`.
- [ ] Bọc `new THREE.WebGLRenderer(...)` trong `try/catch` để chuyển sang nền CSS radial gradient khi thiết bị tắt tăng tốc phần cứng.
