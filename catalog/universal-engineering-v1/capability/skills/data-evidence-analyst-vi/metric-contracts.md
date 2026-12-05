# Hợp đồng chỉ số

Sử dụng tài liệu này khi một KPI, ô trên dashboard hoặc số liệu báo cáo có thể được diễn giải theo nhiều hơn một cách.

## Mẫu hợp đồng

Ghi nhận từng chỉ số theo đúng thứ tự này trước khi tin dùng các phép so sánh:

1. Câu hỏi kinh doanh mà chỉ số này nhằm trả lời.
2. Thực thể (entity) và độ chi tiết (grain): người dùng, tài khoản, đơn hàng, phiên (session), ngày, tuần, tháng.
3. Tử số và mẫu số kèm logic bao gồm chính xác.
4. Bộ lọc và các trường hợp loại trừ: lưu lượng truy cập nội bộ, hoàn tiền, tài khoản kiểm thử, người dùng đang tạm dừng.
5. Khung thời gian, múi giờ và tần suất làm mới dữ liệu.
6. Nguồn dữ liệu chuẩn (source of truth) và người phụ trách.
7. Các lưu ý đã biết, thay đổi theo phiên bản và phạm vi diễn giải an toàn.

## Đầu ra hợp đồng tối thiểu

| Trường | Ví dụ |
|-------|---------|
| Chỉ số | Tỷ lệ chuyển đổi trả phí |
| Câu hỏi | Chất lượng onboarding có đang cải thiện không? |
| Độ chi tiết | theo tuần |
| Tử số | các gói đăng ký trả phí lần đầu |
| Mẫu số | các lượt bắt đầu onboarding đủ điều kiện |
| Bộ lọc | loại trừ nhân viên và tài khoản QA |
| Múi giờ | UTC |
| Nguồn | warehouse.subscriptions_daily |
| Người phụ trách | Trưởng nhóm Growth |
| Lưu ý | Loại trừ tuần ra mắt do việc theo dõi dữ liệu chưa đầy đủ |

## Điều kiện dừng

Không trình bày một chỉ số là ổn định nếu:

- Tử số hoặc mẫu số đã thay đổi giữa các kỳ.
- Quyền sở hữu nguồn dữ liệu không rõ ràng.
- Các bộ lọc được áp dụng tùy biến (ad hoc) và không được ghi thành tài liệu.
- Khung thời gian hoặc múi giờ khác nhau giữa các đối tượng so sánh.
- Nhãn hiển thị trên dashboard che giấu một thay đổi về công thức.

## Câu hỏi kiểm tra nhanh

- "Chính xác thì những gì được tính vào tử số?"
- "Những ai bị loại trừ và tại sao?"
- "Mốc cơ sở (baseline) để so sánh là gì?"
- "Định nghĩa này có thay đổi theo thời gian không?"
- "Trong nội bộ, ai sẽ là người phản biện con số này?"
