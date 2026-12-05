## 14. Mở rộng tùy chỉnh và điểm vào node

> Nguồn: Phiên bản mới của `hmos-arkui-develop-skill`; xem tích hợp và phạm vi phiên bản tại [Điểm vào kho tri thức](../index.md).

Bảng này dùng để định vị kiểu dữ liệu, không phải bản triển khai hoàn chỉnh có thể sao chép trực tiếp. Cần xem SDK đích để biết generic, chữ ký phương thức và các thuộc tính có thể chỉnh sửa.

| Khả năng | Kiểu/Phương thức cần tra cứu | Mục đích |
|---|---|---|
| Sửa đổi thuộc tính | AttributeModifier, applyNormalAttribute | Tái sử dụng cấu hình thuộc tính của thành phần |
| Cập nhật thuộc tính | AttributeUpdater | Chiến lược cập nhật gắn kết với thành phần |
| Sửa đổi vẽ | DrawModifier | Mở rộng ở giai đoạn vẽ |
| Sửa đổi cử chỉ | GestureModifier | Cấu hình cử chỉ động |
| Sửa đổi nội dung | ContentModifier | Nội dung tùy chỉnh của thành phần, tuân theo khai báo của từng thành phần cụ thể |
| Node khung | `new FrameNode(uiContext)` | Node tùy chỉnh; phân biệt với proxy hệ thống chỉ đọc |
| Node vẽ | `new RenderNode()` | Sử dụng thuộc tính và phương thức draw theo đúng khai báo, không tạo giả setter |
| Node Builder | `new BuilderNode(uiContext, options?)` | Các thao tác build/update/dispose cần đi kèm đồng bộ theo quyền sở hữu |
| Bộ điều khiển node | NodeController / makeNode | Phối hợp với NodeContainer để gắn kết |

[Ràng buộc mở rộng](../quick-rules/11-extension.md)
