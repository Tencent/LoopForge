# 18. Điểm vào chẩn đoán lỗi

> Nguồn: phiên bản mới `hmos-arkui-develop-skill`; xem phần tích hợp và phạm vi phiên bản tại [Điểm vào kho tri thức](../index.md).

Trước tiên hãy giữ lại toàn bộ nội dung lỗi, số dòng của tệp và phiên bản công cụ. Một con số đơn lẻ có thể tương ứng với cả một nhóm lỗi, không thể chỉ dựa vào mã số để đoán nguyên nhân gốc rễ.

| Đầu mối chẩn đoán | Ưu tiên kiểm tra |
|---|---|
| 100003 / Giới hạn ngăn xếp Router | [Điều hướng](../quick-rules/08-navigation.md) |
| 100005 / 100006 / Tạo đích đến Navigation | [Ánh xạ định tuyến và NavDestination](../quick-rules/08-navigation.md) |
| 100021 / Sửa đổi nút thất bại | [Quyền sở hữu nút](../quick-rules/11-extension.md) |
| 10505001 / Thuộc tính không tồn tại | [API thực tế](../quick-rules/07-attribute-params.md), [Xung đột định danh thực tế](../quick-rules/03-component.md) |
| 10605038 / arkts-no-untyped-obj-literals | [Ngữ cảnh kiểu đối tượng](../quick-rules/00-arkts-syntax.md) |
| 10605040 / arkts-no-obj-literals-as-types | [Kiểu có tên](../quick-rules/00-arkts-syntax.md) |
| 10905202 / Xung đột nội dung Button | [Khởi tạo và children](../quick-rules/04-build.md) |
| 130000 / 130002 / Chẩn đoán trình lắng nghe | [Hệ thống trạng thái và danh tính callback](../quick-rules/05-state.md), sau đó tra cứu khai báo API cụ thể |
| 140109 / Thay đổi tham số Builder | [Quyền sở hữu đầu vào Builder](../quick-rules/05-state.md) |
| arkts-no-decl-merging | [Khai báo cùng phạm vi và ranh giới mô-đun](../quick-rules/03-component.md) |
| arkts-no-destruct-* / arkts-no-any-unknown / arkts-no-spread | [Ràng buộc cú pháp của chế độ ngôn ngữ đích](../quick-rules/00-arkts-syntax.md) |

Đây là các đầu mối định vị chẩn đoán từ tài liệu tham khảo gốc, không phải từ điển mã lỗi cố định bất biến trên mọi SDK.
