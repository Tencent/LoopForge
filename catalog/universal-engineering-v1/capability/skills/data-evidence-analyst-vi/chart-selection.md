# Lựa chọn biểu đồ

Chọn hình thức trực quan hóa dựa trên câu hỏi, không phải dựa trên thứ dễ dựng nhất.

## Ánh xạ từ câu hỏi sang biểu đồ

| Câu hỏi | Biểu đồ ưu tiên | Ghi chú |
|----------|-----------------|-------|
| Chỉ số thay đổi như thế nào theo thời gian? | biểu đồ đường (line chart) | chú thích các điểm đứt gãy cấu trúc và dữ liệu bị thiếu |
| Nhóm nào cao nhất hoặc thấp nhất? | biểu đồ cột đã sắp xếp (sorted bar chart) | giữ chung một đường cơ sở |
| Hình dạng phân phối như thế nào? | biểu đồ tần suất (histogram) hoặc biểu đồ hộp (box plot) | tránh chỉ tóm tắt bằng giá trị trung bình |
| Hai biến có liên hệ với nhau không? | biểu đồ phân tán (scatter plot) | hiển thị xu hướng và các điểm ngoại lai riêng biệt |
| Các phần đóng góp vào tổng thể như thế nào? | biểu đồ cột chồng kèm tổng (stacked bar with totals) | giữ số lượng danh mục ở mức thấp |
| Người dùng đang rơi rụng ở đâu? | biểu đồ phễu (funnel chart) | xác định rõ khung thời gian |
| Các nhóm cohort giữ chân người dùng theo thời gian như thế nào? | bảng cohort hoặc bản đồ nhiệt (heatmap) | hiển thị quy mô cohort bên cạnh tỷ lệ giữ chân |

## Quy tắc mặc định

- Các cột bắt đầu từ mốc 0 trừ khi có lý do thuyết phục để làm khác.
- Hiển thị số lượng gốc bên cạnh tỷ lệ phần trăm khi mẫu số nhỏ.
- Ưu tiên nhãn trực tiếp thay cho chú giải khi có thể.
- Dùng một biểu đồ cho mỗi câu hỏi ra quyết định, không phải một biểu đồ cho mỗi chỉ số hiện có.

## Các phản mẫu trực quan

- Biểu đồ tròn có nhiều lát cắt -> việc so sánh trở thành đoán mò.
- Biểu đồ hai trục -> người xem suy diễn ra những mối quan hệ vốn không tồn tại.
- Biểu đồ chỉ hiển thị giá trị lũy kế -> che giấu sự suy giảm hoặc phục hồi gần đây.
- Trục biểu đồ cột bị cắt xén -> phóng đại các chênh lệch nhỏ.
- Biểu đồ vùng chồng với nhiều danh mục -> không thể so sánh các lớp với nhau.

## Trước khi phát hành biểu đồ

Kiểm tra:

1. Biểu đồ này trả lời câu hỏi ra quyết định nào.
2. Đường cơ sở có hiển thị rõ ràng hay không.
3. Độ chi tiết và khung thời gian có khớp với mạch phân tích hay không.
4. Các chú thích có giải thích rõ sự cố gián đoạn, đợt ra mắt hoặc dữ liệu bị thiếu hay không.
5. Liệu một bảng số liệu có rõ ràng hơn biểu đồ hay không.
