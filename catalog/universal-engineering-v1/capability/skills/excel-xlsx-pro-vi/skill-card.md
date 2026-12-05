## Mô tả: <br>
Hệ thống tạo bảng tính MiniMax dành cho dữ liệu dạng bảng, phân tích số liệu và tạo bảng tính có hỗ trợ XLSX/XLSM/CSV, xây dựng workbook bằng Python, tính toán lại công thức qua LibreOffice và bộ công cụ xác thực MiniMaxXlsx. <br>

Skill này sẵn sàng cho mục đích sử dụng thương mại/phi thương mại. <br>

## Nhà phát hành: <br>
[KrisLiu16](https://clawhub.ai/user/KrisLiu16) <br>

### Giấy phép/Điều khoản sử dụng: <br>


## Trường hợp sử dụng: <br>
Các nhà phát triển, chuyên viên phân tích và người tạo bảng tính sử dụng skill này để tạo các workbook Excel sẵn sàng phát hành từ dữ liệu dạng bảng, bao gồm công thức, định dạng kiểu dáng, biểu đồ nhúng, PivotTables và các bước kiểm tra xác thực trước khi bàn giao. <br>

### Phạm vi địa lý triển khai sử dụng: <br>
Toàn cầu <br>

## Rủi ro đã biết và biện pháp giảm thiểu: <br>
Rủi ro: Việc tính toán lại công thức có thể tạo ra các thay đổi lâu dài đối với hồ sơ macro LibreOffice cục bộ. <br>
Biện pháp giảm thiểu: Chỉ sử dụng bước tính toán lại khi chủ động tạo bảng tính, đồng thời cô lập hoặc sao lưu hồ sơ LibreOffice trước lần sử dụng đầu tiên. <br>
Rủi ro: Skill này gọi các lệnh shell cục bộ và công cụ xử lý workbook, điều này có thể sửa đổi các tệp trong thư mục làm việc. <br>
Biện pháp giảm thiểu: Xem xét kỹ các lệnh được tạo, đường dẫn đầu vào và đường dẫn đầu ra trước khi thực thi, đồng thời luôn sao lưu dữ liệu nguồn hoặc các workbook hiện có. <br>
Rủi ro: Tệp thực thi MiniMaxXlsx được skill tham chiếu nhưng không có trong artifact được kiểm tra. <br>
Biện pháp giảm thiểu: Xác minh riêng nguồn gốc và tính toàn vẹn của tệp thực thi trước khi chạy các lệnh MiniMaxXlsx. <br>
Rủi ro: Phạm vi kích hoạt rộng có thể áp dụng quy trình xử lý bảng tính cho các tác vụ không có chủ đích sử dụng bộ công cụ cục bộ này. <br>
Biện pháp giảm thiểu: Chỉ sử dụng skill này cho các tác vụ tạo bảng tính, phân tích hoặc xác thực có chủ đích. <br>


## Tài liệu tham khảo: <br>
- [Trang skill trên ClawHub](https://clawhub.ai/KrisLiu16/minimax-xlsx) <br>
- [SKILL.md](artifact/SKILL.md) <br>
- [Hướng dẫn tạo biểu đồ](artifact/charts.md) <br>
- [Sổ tay thao tác Pivot](artifact/pivot.md) <br>
- [Hướng dẫn định dạng kiểu dáng](artifact/styling.md) <br>


## Đầu ra của Skill: <br>
**Loại đầu ra:** [Tệp, Mã nguồn, Lệnh shell, Hướng dẫn] <br>
**Định dạng đầu ra:** [Các tệp XLSX/XLSM/CSV kèm hướng dẫn Markdown, mã Python và các lệnh gọi shell khi cần thiết] <br>
**Tham số đầu ra:** [1D] <br>
**Các thuộc tính khác liên quan đến đầu ra:** [Các workbook đầu ra dự kiến phải vượt qua bước tính toán lại công thức, kiểm tra chẩn đoán, kiểm tra biểu đồ khi áp dụng và xác thực OpenXML trước khi bàn giao.] <br>

## Phiên bản Skill: <br>
1.0.0 (nguồn: bằng chứng máy chủ release.version) <br>

## Cân nhắc về mặt đạo đức: <br>
Người dùng nên đánh giá xem skill này có phù hợp với môi trường của mình hay không, kiểm tra mọi tệp được tạo hoặc sửa đổi trước khi tin cậy sử dụng, và áp dụng các yêu cầu về an toàn, bảo mật và tuân thủ của tổ chức trước khi triển khai. <br>
