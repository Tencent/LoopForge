## 15. Chủ đề và kiểu dáng

> Nguồn: `hmos-arkui-develop-skill` phiên bản mới; xem tích hợp và phạm vi phiên bản tại [Cổng cơ sở tri thức](../index.md).

| API | Chữ ký | Mô tả |
|-----|------|------|
| **WithTheme** | `WithTheme({theme}) { ... }` | Gắn chủ đề cho cây con |
| **@Styles** | `@Styles function name() { .width(100).height(100) }` | Trích xuất kiểu dáng dùng chung |
| **@Extend** | `@Extend(Component) function name(params) { ... }` | Phương thức mở rộng thành phần |
| **stateStyles** | `.stateStyles({ normal: ..., pressed: ..., disabled: ..., focused: ..., selected: ... })` | Phương thức thuộc tính thành phần, giá trị kiểu dáng cụ thể tuân theo kiểu của SDK |

---
