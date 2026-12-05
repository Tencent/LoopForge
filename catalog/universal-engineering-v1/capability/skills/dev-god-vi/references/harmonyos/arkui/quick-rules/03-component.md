# Component tùy chỉnh và đặt tên

- `@Component` và `@ComponentV2` không decorate cùng một struct; chọn theo hệ thống trạng thái của dự án. struct không phải là lớp nghiệp vụ thông thường có thể kế thừa.
- Mỗi entry trang giữ một `@Entry`; dự án Router đa trang có thể có các entry riêng biệt, không bắt buộc toàn ứng dụng chỉ giữ lại một.
- Trong cùng một phạm vi, tránh ghi đè component hệ thống và kiểu đã import. Các lớp/interface trùng tên ở các module khác nhau có thể tồn tại độc lập; khi có chẩn đoán gộp khai báo (declaration merging), hãy kiểm tra trước xem có thiếu ranh giới module hoặc xảy ra trùng tên thực sự hay không, không bắt buộc mọi tên lớp đều phải thêm tiền tố duy nhất toàn dự án.
- Các hàm vòng đời (như `aboutToAppear`, `aboutToDisappear`) cần được triển khai theo signature chính thức, dùng để xử lý nghiệp vụ ở thời điểm tương ứng. **Chúng không phải là từ khóa dành riêng bị cấm định nghĩa trong nghiệp vụ.** Không định nghĩa thêm các cài đặt nội bộ của framework như `rerender`, `initialRender`, `getUIContext` để ghi đè runtime.
- Biến cục bộ thông thường đặt tên là `value`, `builder` không vì thế mà vi phạm. Nếu thành viên của component xảy ra xung đột thực tế với thuộc tính/phương thức được sinh ra, hãy dựa vào chẩn đoán để khử mơ hồ bằng tên nghiệp vụ, không coi tất cả tên thuộc tính chuỗi là từ khóa ngôn ngữ.
- Không phụ thuộc vào khối mã tĩnh của V1 struct để khởi tạo ứng dụng; đặt phần khởi tạo dùng chung vào vòng đời module/Ability có thể kiểm chứng. Đối với accessor, bổ từ truy cập và thành viên tĩnh, hãy kiểm tra phạm vi hỗ trợ của chế độ biên dịch component hiện tại.
- Khởi tạo component sử dụng lời gọi mô tả UI, các lớp thông thường như controller sử dụng `new`.

[Cú pháp build](04-build.md) · [Trạng thái](05-state.md)
