# Bố cục và container

| Container | Yêu cầu thành phần con trực tiếp thường gặp |
|---|---|
| List | ListItem / ListItemGroup |
| Grid | GridItem |
| Tabs | TabContent |
| WaterFlow | FlowItem; header/footer và các thành phần tương tự xử lý theo từng overload cụ thể |

Render có điều kiện và điều khiển lặp không làm mất ràng buộc đối với thành phần con. Phân biệt rõ thành phần con trực tiếp với nội dung bên trong nó; không áp đặt nhầm giới hạn của container lên bất kỳ tầng hậu duệ nào.

- Cuộn ảo LazyForEach/Repeat yêu cầu container được hỗ trợ và phạm vi bố cục xác định được. Kiểm tra chiều cao danh sách, cuộn lồng nhau và phép đo mục con để tránh bố cục toàn bộ dữ liệu cùng một lúc.
- Bản thân Scroll không phải là giải pháp thay thế cho mọi phương án tải lười danh sách; với danh sách dài, ưu tiên chọn container ảo hóa tương ứng.
- Enum trục chéo của Row/Column lần lượt là VerticalAlign/HorizontalAlign; hướng và việc xuống dòng của Flex cùng ảnh hưởng đến căn chỉnh.
- Điểm neo được tham chiếu của RelativeContainer cần có ID phân giải được; xác nhận phạm vi thuộc về của điểm neo và ràng buộc chuỗi, không thể coi việc ép gắn ID cho mọi thành phần con là cách sửa lỗi.
- Vùng an toàn, bàn phím, xoay màn hình, chia đôi màn hình, thu phóng phông chữ hệ thống và xung đột cuộn cần được kiểm tra theo từng trang đích.

[API Bố cục](../quick-apis/01-layout.md) · [Render](06-rendering.md)
