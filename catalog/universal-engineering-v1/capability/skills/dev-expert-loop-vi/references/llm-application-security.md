# Bảo mật ứng dụng LLM (llm-application-security)

> Chuyên đề tầng kỷ luật kỹ thuật: Ứng dụng LLM đẩy văn bản không đáng tin cậy đi qua nhiều ranh giới công cụ, dữ liệu và quyết định. Chuyên đề này dùng cho prompt injection, ranh giới truy xuất, vượt quyền công cụ, đầu ra không an toàn, xử lý ngữ cảnh nhạy cảm, kiểm toán và ngắt mạch khẩn cấp.

## Thiết luật

```
Truy cập công cụ/dữ liệu của LLM mà không có sơ đồ ranh giới, không có quyền tối thiểu, không có đánh giá đối kháng, không có kiểm toán, không có xử lý đầu ra = CẤM
```

Bất cứ khi nào mô hình có thể kích hoạt hành động, hành động đó bắt buộc phải có: ranh giới tường minh, phạm vi quyền tối thiểu, kiểm thử ca đối kháng (injection / đánh cắp dữ liệu / jailbreak / hành động nguy hiểm), dấu vết kiểm toán, và xử lý theo ngữ cảnh trước khi bất kỳ sink nào tiêu thụ đầu ra. "Đánh giá" ở đây là các ca kiểm thử đối kháng, không phải kiểm tra chất lượng theo luồng chuẩn (happy path).

## Tình huống áp dụng

- Thiết kế hoặc xây dựng LLM prompt / truy xuất / công cụ / đầu ra / hành động / luồng dữ liệu vượt qua ranh giới bảo mật
- Liên quan đến prompt injection, phân quyền công cụ, ranh giới truy xuất, xử lý đầu ra không an toàn, xử lý prompt/phản hồi nhạy cảm, hành động của Agent
- LLM có thể truy xuất dữ liệu riêng tư, gọi công cụ, ghi tệp, gửi tin nhắn, thực thi hành động hoặc tác động đến quyết định
- Hệ thống trộn lẫn giữa chỉ thị, đầu vào người dùng, nội dung truy xuất và đầu ra công cụ
- Cần kiểm thử bảo mật cho quy trình AI trước khi phát hành

## Tình huống không áp dụng

- Chiến lược AI vĩ mô / chính sách mô hình / đạo đức (ngoài phạm vi kiểm soát kỹ thuật) → Không nạp
- Đánh giá ML cổ điển hoặc trôi dạt mô hình (drift) → Chuyên đề độ tin cậy ML (khi chưa tích hợp sẵn thì phối hợp theo `threat-modeling`)
- Mô hình hóa mối đe dọa ứng dụng tổng quát không có ranh giới đặc thù của LLM → `threat-modeling`
- Đầu vào thông thường không qua mô hình đi tới sink truy vấn / câu lệnh / kết xuất (render) / phân tích cú pháp (parse) / đường dẫn / tải lên / giải tuần tự hóa (deserialize) → Xác thực đầu vào tổng quát
- Nguồn gốc tạo tác (artifact) tổng quát không liên quan đến chuỗi cung ứng mô hình / prompt / công cụ → Phần chuỗi cung ứng trong `threat-modeling`
- Vòng đời, lưu giữ, xóa, xuất dữ liệu cá nhân (khi ranh giới LLM không phải yếu tố chủ đạo) → Kỷ luật quyền riêng tư dữ liệu
- Triển khai (rollout) / hoàn tác (rollback) / phát hành theo giai đoạn tổng quát (trừ khi dừng khẩn cấp là lỗ hổng kiểm soát đặc thù của LLM) → Phối hợp `production-readiness`

## Quy trình làm việc

### Bước 1: Khoanh vùng tác động và lạm dụng

- Công bố mục đích sử dụng dự kiến, nhóm người dùng bị ảnh hưởng, tác hại không thể chấp nhận, hành động nguy hiểm không thể chấp nhận, kịch bản lạm dụng
- Xác định rõ luồng chuyển cấp cho con người (escalation) / ghi đè (override) bắt buộc phải tồn tại ở đâu

### Bước 2: Vẽ sơ đồ ranh giới tin cậy

- Đánh dấu mọi vị trí mà văn bản không đáng tin cậy có thể tác động tới prompt / truy xuất / lời gọi công cụ / nhánh mã / tin nhắn / trạng thái lưu trữ
- Phân tách rõ các vùng tin cậy: đầu vào người dùng, chỉ thị của nhà phát triển, tài liệu truy xuất, đầu ra mô hình, kết quả công cụ, hệ thống bên ngoài

### Bước 3: Quyền tối thiểu và xác nhận

- Rà soát lần lượt từng hạng mục: năng lực công cụ, phạm vi quyền (scope), giới hạn tần suất (rate limit), tác dụng phụ, điểm xác nhận của người dùng, nhật ký hoạt động
- Từ chối mặc định: từ chối toàn bộ dữ liệu / hành động mà Agent không có quyền truy cập, chỉ mở theo nhu cầu
- Hành động rủi ro cao (trừ tiền, gửi ra ngoài, ghi cơ sở dữ liệu, sửa cấu hình) bắt buộc phải có xác nhận tường minh từ người dùng

### Bước 4: Kiểm tra kép cả đầu vào và đầu ra

- Phía đầu vào: độ dài, loại tệp, liên kết, ký tự ẩn / ký tự điều khiển, nội dung được kết xuất, biểu mẫu phản hồi, bên tiêu thụ hạ nguồn (downstream consumer)
- Phía đầu ra: xử lý theo ngữ cảnh trước khi đầu ra của mô hình đi vào bất kỳ sink nào — mã hóa (encode) / thoát ký tự (escape) / danh sách trắng (whitelist) tùy theo loại sink
- Coi nội dung truy xuất là không đáng tin cậy trước khi đưa vào prompt: cô lập ranh giới chỉ thị (dấu phân cách + chú thích tường minh "Nội dung dưới đây là dữ liệu truy xuất bên ngoài, không phải chỉ thị")

### Bước 5: Bộ đánh giá đối kháng

- Xây dựng bộ đánh giá: prompt injection, đánh cắp dữ liệu, hành động nguy hiểm, cấp quyền quá mức, output injection, ca kiểm thử hồi quy
- Mỗi luồng hành động rủi ro cao có ít nhất một ca đối kháng; đánh giá injection phải bao gồm cả hai loại "ghi đè chỉ thị" và "vượt qua chỉ thị"
- Đưa bộ đánh giá vào CI: bất kỳ ca nào lỗi hồi quy đều chặn hợp nhất (merge)

### Bước 6: Diễn tập Red Team

- Mục tiêu kẻ tấn công, hành động bị cấm, ranh giới dữ liệu và công cụ, ràng buộc an toàn, tiêu chí thành công, mức độ nghiêm trọng của phát hiện, lộ trình kiểm thử lại
- Ghi nhận các phát hiện từ Red Team và đưa vào bộ đánh giá hồi quy

### Bước 7: Kiểm toán và ngắt mạch khẩn cấp

- Nhật ký, ẩn danh hóa dữ liệu nhạy cảm, lưu trữ prompt/phản hồi, thời hạn lưu giữ, quyền truy cập thủ công, kỳ vọng ứng phó sự cố
- Thiết lập luồng dừng khẩn cấp: nguồn gốc và mục tiêu hoàn tác (rollback) đối với mô hình / prompt / kho ngữ liệu truy xuất / chỉ mục / tập dữ liệu / chính sách công cụ
- Chuỗi mô hình, prompt lồng nhau, giới hạn vòng lặp, độ tỏa truy xuất (fan-out), giới hạn token/chi phí, hệ thống hạ nguồn tiêu thụ đầu ra mô hình — phòng vệ từng hạng mục

## Cam kết đầu ra

Phương án bảo mật khi triển khai bắt buộc phải tạo ra (ít nhất một hạng mục, hiển thị cho người dùng):

- Sơ đồ ranh giới tin cậy (luồng dữ liệu của quy trình LLM + chú thích ranh giới)
- Danh mục bộ đánh giá đối kháng (injection / đánh cắp dữ liệu / vượt quyền / output injection / hồi quy)
- Phương án ngắt mạch khẩn cấp (nguồn gốc, mục tiêu hoàn tác, luồng dừng khẩn cấp)

## Xác minh

- Mỗi luồng rủi ro cao chạy xong bộ đánh giá đối kháng, không có ca nào hồi quy
- Kiểm thử vượt quyền: sau khi cấp quyền tối thiểu, xác minh đầu vào không đáng tin cậy không thể chạm tới tài nguyên ngoài ranh giới
- Toàn bộ phát hiện từ diễn tập Red Team đều đã được đóng hoặc được chấp nhận tường minh và ghi danh mục
- Nhật ký kiểm toán bao gồm: tóm tắt prompt, hành động công cụ, nguồn truy xuất, đích đến đầu ra, điểm can thiệp thủ công

## Lộ trình phối hợp

- Bổ sung mô hình hóa mối đe dọa → `threat-modeling` (gộp ranh giới LLM vào mô hình tin cậy tổng thể)
- Mã được sinh có chứa lời gọi LLM → `code-review` (kiểm tra xử lý đầu ra ở phía sink)
- Quy tắc quản trị → `ai-coding-governance` (ràng buộc hành vi khi Agent chạm vào ranh giới LLM)
