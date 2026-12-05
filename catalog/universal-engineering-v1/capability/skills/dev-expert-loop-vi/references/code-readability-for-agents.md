# Khả năng đọc mã nguồn dành cho Agent (code-readability-for-agents)

> Chuyên mục tầng kỷ luật kỹ thuật: Rà soát khả năng đọc của kho mã nguồn theo tiêu chuẩn "AI Agent có định vị được trong một lần hay không". Hiện nay ít nhất một nửa độc giả của kho mã nguồn là Agent — việc Agent không tìm thấy bản cài đặt chuẩn là vấn đề cấu trúc, không phải vấn đề của Agent.

## Nguyên tắc sắt

```
Agent không định vị được bản cài đặt chuẩn chỉ với một lần gọi công cụ → cấu trúc đã sai
```

Các tầng gián tiếp mà con người dựa vào trí nhớ để chịu đựng sẽ biến thành lỗi âm thầm đối với Agent: sửa nhầm tệp, viết lại hàm đã tồn tại, hoặc ảo giác ra các hàm phụ trợ "gần như khớp".

## Tình huống áp dụng

- Chuẩn bị cơ sở mã nguồn cho đóng góp có AI hỗ trợ: giảm xác suất sửa nhầm tệp và ảo giác helper
- Agent lặp đi lặp lại tình trạng "sửa nhầm tệp / viết lại hàm đã có / tạo ra diff gần như khớp với quy ước cục bộ"
- Cơ sở mã nguồn có god file, tệp vượt quá ngân sách đọc hợp lý, hoặc module có tên không gợi ý được nội dung
- Tìm kiếm mã nguồn với các động từ phổ biến (`process` / `handle` / `update` / `run`) trả về nhiều kết quả na ná nhau, khiến Agent đoán sai
- Khi lập kế hoạch tái cấu trúc, muốn ranh giới module giúp cả Agent tương lai lẫn con người đều suy luận được
- Chi phí làm quen ban đầu (cho người hoặc Agent) cao hơn bản thân công việc — bản cài đặt chuẩn bị chôn vùi dưới các tầng gián tiếp

## Tình huống không áp dụng

- Quyết định kiến trúc vĩ mô xuyên dịch vụ / xuyên ranh giới hệ thống → `architecture-decision`
- Dọn dẹp phụ thuộc, xóa mã chết, xử lý vấn đề tồn đọng từ phân tích tĩnh → phối hợp nhóm vệ sinh mã nguồn (xem kỷ luật phụ thuộc ngoài `threat-modeling`)
- Quy tắc lập trình AI cấp tổ chức (kiểm tra nghiệm thu, ranh giới dữ liệu, đường dẫn được bảo vệ) → `ai-coding-governance`
- Rà soát trước khi merge một diff đơn lẻ của Agent → `code-review`
- Vòng đời tài liệu, người phụ trách, độ mới của tài liệu → kỷ luật tài liệu (phối hợp với `doc-generation`)
- Thiết kế hợp đồng API bề mặt lộ ra ngoài hoặc tương thích ngược → `api-design`

## Quy trình làm việc

### Bước 1: Khoanh vùng phạm vi

- Xác định rõ phạm vi kho mã nguồn: thư mục nào nằm trong phạm vi rà soát, phần nào là vendored / mã sinh tự động / di sản có chủ đích thì loại trừ trực tiếp
- Thu thập nhật ký hoạt động gần đây của Agent: các trường hợp sửa nhầm tệp, các trường hợp không tìm thấy bản cài đặt chuẩn nên viết lại, các trường hợp ảo giác helper

### Bước 2: Vẽ bản đồ ranh giới module

- Liệt kê các package / thư mục cấp cao nhất, trách nhiệm được khai báo và nội dung thực tế được export
- Đánh dấu "quyền sở hữu duy nhất của bản cài đặt chuẩn": một hành vi nhất định chỉ nên và bắt buộc chỉ được cài đặt tại một vị trí duy nhất
- Kiểm tra tham chiếu chéo: cùng một hành vi xuất hiện nhiều bản cài đặt → đánh dấu là ứng viên hợp nhất

### Bước 3: Kiểm toán xung đột đặt tên

- Liệt kê tên hàm / lớp trùng lặp xuyên module, các trường hợp dùng động từ chung làm tên, va chạm chữ hoa/thường hoặc tên gần giống nhau
- Với các động từ và danh từ tần suất cao trong miền nghiệp vụ, đo thực tế xem tìm kiếm mã nguồn trả về bao nhiêu kết quả ứng viên và người ngoài sẽ chọn lọc từ đó như thế nào
- Tên công khai khớp ≥ 3 ứng viên → đổi tên hoặc thêm tiền tố module để đảm bảo chỉ khớp duy nhất một kết quả

### Bước 4: Ngân sách kích thước tệp và hàm

- Xuất danh sách tệp lớn nhất, hàm dài nhất, mức lồng nhau sâu nhất, đối chiếu với ngân sách kích thước đã thống nhất (nếu chưa có ngân sách thì đặt ra trước)
- Đưa ra đề xuất tách cho các tệp vượt ngân sách: tách theo trách nhiệm, không cắt cơ học theo số dòng
- Hàm vượt quá phạm vi đọc trên một màn hình → tách thành các hàm con như init / calc / final

### Bước 5: Xác minh khả năng định vị

- Với các truy vấn phổ biến trong miền nghiệp vụ ("trạng thái đơn hàng sửa ở đâu", "hàm định dạng này nằm ở đâu"), mô phỏng xem Agent có định vị được trong một lần gọi công cụ hay không
- Các mục định vị thất bại → xuất bản vá đặt tên / bố cục: đổi tên, di chuyển vị trí, thêm README / doc string cho module
- Tiêu chuẩn xác minh: một lần gọi đi thẳng tới bản cài đặt chuẩn, và không có ứng viên thứ hai nào "trông cũng có vẻ đúng"

### Bước 6: Đồng định vị kiểm thử và tài liệu

- Kiểm tra quy ước đặt tệp kiểm thử (cạnh mã nguồn / cây thư mục song song / phân tán): khả năng Agent tìm thấy kiểm thử dự báo chính xác khả năng tự xác minh của nó
- Trường hợp không đạt tiêu chí "một hàm → nhìn là thấy ngay kiểm thử tương ứng" → đưa vào danh sách cần cải thiện
- Mỗi module cần có README / doc string ngắn gọn: nêu rõ trách nhiệm, bề mặt công khai và các bất biến không hiển nhiên

## Hợp đồng đầu ra

Việc rà soát phải tạo ra (ít nhất một mục, hiển thị cho người dùng):

- Bản đồ khả năng đọc của kho mã nguồn: bản đồ ranh giới module + danh sách xung đột đặt tên + báo cáo kích thước + danh sách định vị thất bại
- Đề xuất vá đặt tên / bố cục (sắp xếp theo tiêu chuẩn "định vị được trong một lần gọi")
- Kết luận rõ ràng: những cấu trúc nào "không thể đọc được" dưới góc nhìn của Agent — không được phép cho qua với lý do "con người hiểu được"

## Xác minh

- Với mỗi mục định vị thất bại: sau khi sửa, kiểm tra lại bằng mô phỏng một lần gọi để xác nhận chỉ khớp duy nhất
- Với các mục xung đột đặt tên: số lượng ứng viên trả về khi tìm kiếm mã nguồn giảm từ ≥3 xuống 1
- Mục kích thước: số lượng tệp vượt ngân sách về 0 hoặc chấp nhận ngoại lệ một cách tường minh và ghi nhận lại
- Kiểm tra xác suất bằng chạy thực tế với Agent: giao cho Agent một tác vụ "sửa một hành vi nào đó" và quan sát xem có sửa đúng ngay trong lần đầu hay không

## Lộ trình phối hợp

- Cải tạo cấu trúc → `refactoring` (triển khai tách / đổi tên, dựng đường dẫn xác minh trước)
- Quyền sở hữu bản cài đặt chuẩn → `architecture-decision` (quyết định cấp ranh giới)
- Nếu hiệu suất Agent về sau vẫn kém → `ai-coding-governance` (vá lỗ hổng quy tắc)
