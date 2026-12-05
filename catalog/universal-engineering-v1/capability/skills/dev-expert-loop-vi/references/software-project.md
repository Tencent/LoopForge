# Điều phối tổng thể dự án phần mềm -- Quy trình điều phối tổng thể từ yêu cầu đến bàn giao cho dự án phần mềm phổ thông

Hướng tới dịch vụ API, module trang quản trị, plugin, công cụ CLI, script xử lý dữ liệu, tác vụ tự động hóa, ứng dụng backend quy mô vừa và nhỏ, và các dự án tính năng không thuộc loại website. Mục tiêu là trước khi bước vào phân rã tác vụ, cần xác định trước ranh giới dự án, phương án kiến trúc, dữ liệu/API/tích hợp, lộ trình triển khai, xác minh, phát hành và lưu trữ tri thức, tránh để các yêu cầu phức tạp rơi thẳng vào việc sinh mã rời rạc.

> Skill này không thay thế `task-decomposition-and-execution`, mà định nghĩa trước khi phân rã các giai đoạn và hạng mục nghiệm thu bắt buộc phải bao phủ cho dự án phần mềm phổ thông; sau đó gọi `task-decomposition-and-execution` để chuyển các giai đoạn thành tác vụ Wave.

## Yêu cầu đầu vào

1. **Loại dự án** (bắt buộc): Dịch vụ API/Module trang quản trị/Plugin/Công cụ CLI/Script dữ liệu/Tác vụ tự động hóa/Ứng dụng phía server
2. **Mục tiêu nghiệp vụ** (bắt buộc): Giải quyết vấn đề gì, ai là người sử dụng sau khi bàn giao
3. **Môi trường vận hành** (bắt buộc): Ngôn ngữ, framework, CMS/nền tảng, cơ sở dữ liệu, máy chủ, tác vụ định kỳ hoặc hàng đợi
4. **Đầu vào / Đầu ra** (bắt buộc): Đầu vào bên ngoài, nguồn dữ liệu, kết quả đầu ra, phương thức gọi
5. **Yêu cầu bàn giao** (tùy chọn): Phương thức đưa lên production, yêu cầu rollback, mục tiêu hiệu năng, yêu cầu bảo mật, giám sát cảnh báo, yêu cầu kiểm tra định kỳ, người nghiệm thu

## Quy trình thực hiện

### Bước 1: Khởi động dự án và xác nhận ranh giới

- **Điền mẫu khởi động dự án**: Điền thông tin khởi động dự án theo mục "Mẫu khởi động dự án" của tài liệu này (bao gồm tính năng tối hậu, số vòng lặp, số điểm thay đổi), làm chuẩn mực cho việc phân rã Wave và kiểm soát vòng lặp về sau
- Làm rõ loại dự án, mục tiêu nghiệp vụ, tiêu chuẩn thành công và ranh giới bàn giao
- Xác định xem có thuộc dự án website hay không; nếu có, chuyển sang `website-project`
- Làm rõ In scope / Out of scope, tránh trôi dạt yêu cầu
- Xác nhận điểm vào vận hành: HTTP API, menu trang quản trị, dòng lệnh, tác vụ định kỳ, tiêu thụ hàng đợi, plugin hook

### Bước 2: Đặc tả yêu cầu và khế ước hành vi

Gọi `spec-driven-development` để xuất đặc tả yêu cầu, đồng thời bổ sung:

- Đối tượng nghiệp vụ và luồng chuyển đổi trạng thái
- Tham số đầu vào, kết quả đầu ra, mã lỗi hoặc loại ngoại lệ
- Yêu cầu về phân quyền, tính lũy đẳng (idempotency), thử lại (retry), kiểm toán (audit) và ghi log
- Yêu cầu quan sát vận hành: chỉ số trọng yếu, trường log, ngưỡng cảnh báo, tần suất kiểm tra định kỳ
- Yêu cầu tương thích: phiên bản PHP, phiên bản CMS, phiên bản MySQL, trình duyệt hoặc môi trường hệ thống

### Bước 3: Kiến trúc và phương án kỹ thuật

Gọi sub-skill tương ứng theo loại dự án:

- API/Dịch vụ: gọi `api-design`
- Cơ sở dữ liệu/SQL: gọi `mysql-database`
- Phát triển mở rộng CMS/PHP: gọi `cms-development`
- Frontend/Trang quản trị: gọi `frontend-design`
- Kỹ thuật chưa xác định: gọi `tech-selection`

Bắt buộc phải làm rõ:

- Ranh giới module và tổ chức tệp tin
- Mô hình dữ liệu, khế ước giao diện, dịch vụ phụ thuộc
- Xử lý lỗi, ghi log, cấu hình và phân quyền
- Phương án khả năng quan sát (observability): đường dẫn log, quy chuẩn chỉ số, báo cáo ngoại lệ, người nhận cảnh báo
- Tác vụ chạy dài có cần `Init → Step → Poll` hay không
- **Lưu vết đánh đổi kiến trúc (ngưỡng độ phức tạp)**: Chỉ bắt buộc điền khi phương án này tồn tại **nhiều phương án ứng viên / ảnh hưởng liên module / quyết định tác động cao** — mỗi hạng mục phải kèm theo "Phương án ứng viên → trade-off tương ứng → Lý do chọn + Lý do loại bỏ phương án khác + Điều kiện thu hồi" (xem Bước 4 Design của `spec-driven-development` / Bước 4 của `tech-selection`). Với cách triển khai hợp lý duy nhất, thay đổi độ phức tạp thấp (như tính năng nhỏ trên một tệp) **không bắt buộc** lập luận phản biện loại trừ, tránh vi phạm phản mẫu "làm rõ quá mức"; các quyết định mơ hồ / tác động cao vẫn phải được gắn nhãn tường minh và trình người dùng chốt.

### Bước 3.5: Rà soát ranh giới module

Trước khi bước vào phân rã Wave, tiến hành rà soát tuân thủ đối với ranh giới các module liên quan trong phương án kiến trúc, ngăn ngừa thay đổi liên module mất kiểm soát.

**Các chiều rà soát**:

| Chiều đánh giá | Hạng mục kiểm tra | Dấu hiệu vi phạm |
| ---------- | ----------------------------------- | --------------------------------------------- |
| Chiều phụ thuộc | Quan hệ phụ thuộc giữa các module có một chiều và không có chu trình không | Phụ thuộc vòng / module tầng dưới phụ thuộc ngược lên tầng trên |
| Khế ước giao diện | Lời gọi liên module có đi qua giao diện tường minh không | Truy cập trực tiếp phần cài đặt nội bộ giữa các module / bỏ qua giao diện để gọi phương thức riêng tư |
| Quyền sở hữu dữ liệu | Mỗi thực thể dữ liệu có một module sở hữu duy nhất không | Cùng một bảng bị nhiều module ghi trực tiếp / xung đột khóa cache |
| Bán kính thay đổi | Một lần thay đổi có cần sửa đồng bộ ≥ 3 module không | Một thay đổi quy tắc nghiệp vụ phải sửa đồng thời nhiều module |
| Tính nhất quán thuật ngữ | Các module có dùng cùng một tên gọi cho cùng một khái niệm không | Cùng một khái niệm lại có tên gọi khác nhau ở các module khác nhau |

> Bảng trên là các chiều **ranh giới kỹ thuật (engineering boundary)**. Với hệ thống nghiệp vụ phức tạp (nhiều miền con/thuật ngữ đa nghĩa/phối hợp liên ngữ cảnh), cần nạp trước `domain-driven-design` để cung cấp **ranh giới ngữ nghĩa ngữ cảnh giới hạn (bounded context)** (cùng một thuật ngữ ở các ngữ cảnh khác nhau có thể có mô hình khác nhau), bổ trợ cho ranh giới kỹ thuật — khi rà soát thì xét ngữ nghĩa trước, kỹ thuật sau. Dự án chủ yếu là CRUD sẽ bỏ qua ranh giới ngữ nghĩa để tránh thiết kế quá mức.

**Đầu ra rà soát**:

- Vẽ sơ đồ phụ thuộc module (dạng sơ đồ mũi tên văn bản là được)
- Các mục vi phạm gắn nhãn mức độ nghiêm trọng (chặn/cảnh báo/đề xuất) và hướng khắc phục
- Phụ thuộc vòng hoặc xung đột quyền sở hữu dữ liệu thuộc mức chặn, bắt buộc phải giải quyết trước khi bước vào phân rã Wave
- Kết quả rà soát ghi vào mục "Quyết định kiến trúc", được lưu vào bộ nhớ dự án cùng với Bước 8

**Chế độ tinh gọn** (áp dụng khi số module ≤ 3): Chỉ kiểm tra hai hạng mục là chiều phụ thuộc và khế ước giao diện, các mục còn lại bỏ qua.

### Bước 4: Kế hoạch triển khai và phân rã Wave

Gọi `task-decomposition-and-execution`, phân rã theo quan hệ phụ thuộc thành các Wave có thể xác minh:

| Wave | Nội dung | Xác minh |
| ------ | ---------------------------------- | --------------------- |
| Wave 1 | Môi trường, cấu hình, điểm vào, cấu trúc nền tảng | Chạy được điểm vào |
| Wave 2 | Mô hình dữ liệu, khế ước giao diện, dịch vụ cốt lõi | Đọc/ghi dữ liệu và kết quả trả về của giao diện chính xác |
| Wave 3 | Luồng nghiệp vụ, phân quyền, xử lý ngoại lệ | Luồng chính và luồng ngoại lệ đều đạt |
| Wave 4 | Kiểm thử, bảo mật, hiệu năng, tương thích | Danh sách kiểm tra đạt |
| Wave 5 | Tài liệu, triển khai, rollback, giám sát, kiểm tra định kỳ, bàn giao | Có thể bàn giao, có thể rollback, có thể quan sát |

**Kế thừa kiểm soát vòng lặp** (tham chiếu mục "Mẫu khởi động dự án" của tài liệu này và mục "Vòng lặp và hội tụ" của `delivery-assurance.md`):

- Các trường "Số vòng lặp" và "Số điểm thay đổi mỗi vòng" trong mẫu khởi động dự án đã điền ở Bước 1 sẽ được thực thi cụ thể khi phân rã Wave ở bước này
- Giới hạn số vòng và số điểm thay đổi mỗi vòng thực hiện theo mục "Vòng lặp và hội tụ" của `delivery-assurance.md`
- Khi kết thúc mỗi vòng, căn cứ theo mục "Vòng lặp và hội tụ" của `delivery-assurance.md` để phán đoán có kết thúc hay không (hoàn thành tính năng tối hậu/đạt số vòng mặc định/đạt số vòng tối đa an toàn/2 vòng liên tiếp chỉ tinh chỉnh mức P2)
- Vượt quá số vòng tối đa an toàn bắt buộc phải kết thúc cưỡng bức và xuất danh sách các hạng mục chưa hoàn thành, tuyệt đối không được lặp vô hạn

### Bước 5: Triển khai mã nguồn và tự kiểm tra

- Gọi `code-generation` để triển khai lát cắt tối thiểu có thể xác minh của từng Wave
- Tuân thủ `karpathy-coding-guidelines`: suy diễn trước, ít trừu tượng hóa, tránh phình to khuôn mẫu rập khuôn
- Khi liên quan đến SQL thì tuân thủ `mysql-database`
- Khi liên quan đến CMS thì tuân thủ `cms-development`
- Mỗi thay đổi đều phải đưa ra phương pháp xác minh

### Bước 6: Rà soát, kiểm thử và xác minh bảo mật

- Gọi `code-review` để kiểm tra bảo mật, hiệu năng, khả năng bảo trì, mức độ tuân thủ quy chuẩn
- Gọi `test-generation` để bao phủ luồng bình thường, luồng ngoại lệ, điều kiện biên và luồng hồi quy
- Kiểm tra các rủi ro như SQL injection, XSS, CSRF, vượt quyền (privilege bypass), tải tệp lên, giải tuần tự hóa (deserialization)
- Tác vụ chạy dài bắt buộc phải xác minh tạo mới Init, chia lô Step, truy vấn Poll, hủy Cancel, thử lại khi thất bại và phát hiện tác vụ treo (zombie detection)

**Định dạng bằng chứng (bắt buộc, đồng bộ với Step 4 của quy trình chính)**:

| Hạng mục xác minh | Loại bằng chứng | Trường tối thiểu |
| ------------- | --------- | ---------------------------------------------------------------------------------------------------------------------------------------------------- |
| Rà soát mã nguồn | Lệnh + đầu ra | Lệnh rà soát + danh sách phân cấp vấn đề (chặn/nghiêm trọng/trung bình/đề xuất) |
| Kiểm thử đơn vị/tích hợp | Báo cáo kiểm thử | Số lượng ca kiểm thử, số ca đạt, danh sách ca thất bại |
| Xác minh bảo mật | Lệnh + đầu ra | Lệnh quét + kết quả quét + danh sách vấn đề mức chặn |
| Xác minh tác vụ chạy dài | Phản hồi API | Phản hồi tạo Init + phản hồi tiến độ Step + trạng thái cuối Poll + phản hồi Cancel + phản hồi thử lại khi thất bại + kết quả quét phát hiện tác vụ treo (Poll phát hiện `running` vượt ngưỡng → gắn nhãn `failed`/`resume`) |

Xác minh không khai báo loại bằng chứng được coi là chưa hoàn thành.

### Bước 7: Phát hành, rollback, giám sát và bàn giao

- Làm rõ phương thức phát hành: ghi đè tệp, kích hoạt plugin, triển khai bằng lệnh, di trú cơ sở dữ liệu (migration), tác vụ lập lịch
- Xuất danh sách kiểm tra trước khi đưa lên production: cấu hình, phân quyền, phụ thuộc, bộ nhớ đệm, log, sao lưu
- Thay đổi cơ sở dữ liệu bắt buộc phải có bản sao lưu và SQL rollback
- Xuất phương án giám sát: tính khả dụng cốt lõi, tỷ lệ lỗi, truy vấn chậm, tồn đọng hàng đợi, số tác vụ thất bại, các chỉ số vận hành như ổ đĩa/bộ nhớ
- Xuất phương án cảnh báo: ngưỡng kích hoạt, kênh thông báo, người trực/người phụ trách, lộ trình leo thang xử lý (escalation), xử lý cảnh báo giả
- Xuất phương án kiểm tra định kỳ: hạng mục kiểm tra ngày/tuần, điểm kiểm tra log, kiểm tra tính nhất quán dữ liệu, kiểm tra khả năng khôi phục bản sao lưu
- Xuất tài liệu bàn giao: hướng dẫn sử dụng, hướng dẫn triển khai, hướng dẫn rollback, các giới hạn đã biết

### Bước 8: Lưu trữ tri thức dự án

Gọi `project-memory-management` để ghi lại:

- Loại dự án, điểm vào, môi trường vận hành và phương thức triển khai
- Quyết định kiến trúc, cấu trúc dữ liệu, khế ước giao diện và quy tắc phân quyền
- Bằng chứng xác minh, nhật ký phát hành, phương án rollback, giám sát cảnh báo, phương án kiểm tra định kỳ và các giới hạn đã biết
- Những lưu ý khi bảo trì về sau

## Đường ống xây dựng và phát hành (CI/CD)

> Mục này định nghĩa các điểm trọng yếu của đường ống xây dựng, phát hành và rollback mà dự án phần mềm phổ thông bắt buộc phải bao phủ, đóng vai trò hiện thực hóa kỹ thuật cho Bước 7.

### Các giai đoạn của đường ống

| Giai đoạn | Đầu vào | Đầu ra | Xác minh |
| -------- | -------------------------- | ------------------------------ | ----------------------------- |
| Xây dựng (Build) | Mã nguồn, tệp khóa phụ thuộc, cấu hình build | Tạo phẩm có thể triển khai (gói/image/tệp tĩnh) | Build thành công và kiểm tra xác thực tạo phẩm đạt |
| Kiểm thử (Test) | Tạo phẩm + bộ kiểm thử | Báo cáo kiểm thử (tỷ lệ đạt/độ bao phủ) | Kiểm thử đơn vị + tích hợp đạt, không có lỗi mức chặn |
| Kiểm tra tĩnh | Mã nguồn | Báo cáo lint/kiểm tra kiểu/quét bảo mật | Không có vấn đề mức chặn |
| Triển khai (Deploy) | Tạo phẩm + cấu hình môi trường | Phiên bản trên production | Kiểm tra sức khỏe (health check) đạt, phiên bản cũ có thể khôi phục |
| Xác minh | Môi trường production | Kết quả kiểm thử khói (smoke test) | Các luồng trọng yếu truy cập được, tỷ lệ lỗi thấp hơn ngưỡng |
| Rollback | Phiên bản ổn định trước đó | Khôi phục phiên bản trên production | Kiểm tra sức khỏe (health check) đạt |

### Yêu cầu bắt buộc

- **Khóa phụ thuộc**: Quá trình build bắt buộc phải dựa trên các tệp khóa như `composer.lock` / `package-lock.json` / `pnpm-lock.yaml`, cấm sử dụng `latest` / `*` / `dev-main`
- **Cô lập môi trường**: Cấu hình môi trường build, kiểm thử và production phải tách biệt; cấu hình nhạy cảm được truyền qua biến môi trường, không ghi vào kho mã nguồn
- **Khả năng truy vết tạo phẩm**: Mỗi lần build tạo phẩm phải liên kết với commit, thời gian build, số hiệu build, phiên bản phụ thuộc
- **Phát hành có thể rollback**: Mỗi lần phát hành phải giữ lại phiên bản ổn định trước đó và có thể khôi phục trong vòng 5 phút
- **Kiểm tra sức khỏe (health check)**: Sau khi triển khai bắt buộc phải chạy kiểm thử khói (smoke test), xác minh các giao diện và trang trọng yếu đều truy cập được
- **Khung giờ thay đổi**: Cấm phát hành trong giờ cao điểm nghiệp vụ, DDL/di trú cơ sở dữ liệu đi theo quy trình phê duyệt riêng

### Khôi phục khi thất bại

| Kịch bản thất bại | Hành động khôi phục |
| ------------------ | ---------------------------------------- |
| Build thất bại | Không chuyển sang kiểm thử; sửa phụ thuộc hoặc cấu hình build rồi thử lại |
| Kiểm thử thất bại | Không chuyển sang triển khai; gắn nhãn ca thất bại và sửa lỗi |
| Kiểm tra sức khỏe sau triển khai thất bại | Kích hoạt ngay rollback tự động về phiên bản ổn định trước đó |
| Sau rollback vẫn thất bại | Chuyển sang quy trình khẩn cấp, thông báo cho người phụ trách, giữ lại log hiện trường |

## Định dạng đầu ra

```markdown
## Phương án bàn giao dự án phần mềm

### 1. Khởi động dự án

- Loại dự án:
- Mục tiêu nghiệp vụ:
- Tiêu chuẩn thành công:
- In scope:
- Out of scope:

### 2. Khế ước hành vi

| Kịch bản | Đầu vào | Đầu ra | Ngoại lệ/Lỗi | Tiêu chuẩn nghiệm thu |
| -------- | ------- | ------ | ------------ | --------------------- |

### 3. Phương án kỹ thuật

| Tầng | Phương án | Giải thích |
| ---- | --------------------- | ------ |
| Điểm vào | [API/CLI/Plugin/Tác vụ] | [Giải thích] |
| Dữ liệu | [MySQL/Tệp tin/Dịch vụ ngoài] | [Giải thích] |
| Tích hợp | [Dịch vụ phụ thuộc] | [Giải thích] |

### 4. Kế hoạch thực thi Wave

| Wave | Tác vụ | Phụ thuộc | Xác minh |
| ---- | ------ | --------- | -------- |

### 5. Xác minh và phát hành

- Kiểm thử:
- Bảo mật:
- Hiệu năng:
- Phát hành:
- Rollback:
- Giám sát:
- Cảnh báo:
- Kiểm tra định kỳ:

### 6. Tài liệu bàn giao

- Hướng dẫn sử dụng:
- Hướng dẫn triển khai:
- Hướng dẫn rollback:
- Hướng dẫn vận hành:
- Giới hạn đã biết:
```

## Tiêu chuẩn chất lượng

- Bắt buộc phải định nghĩa trước loại dự án, điểm vào, mục tiêu nghiệp vụ và tiêu chuẩn thành công
- Bắt buộc phải làm rõ đầu vào, đầu ra, xử lý lỗi và tiêu chuẩn nghiệm thu
- Bắt buộc phải nêu rõ ranh giới kiến trúc, phương án dữ liệu/API/tích hợp
- Khi liên quan đến cơ sở dữ liệu bắt buộc phải gọi `mysql-database`
- Khi liên quan đến phát triển mở rộng CMS/PHP bắt buộc phải gọi `cms-development`
- Khi liên quan đến tác vụ chạy dài bắt buộc phải áp dụng Init → Step → Poll
- Mỗi Wave đều phải có phương pháp xác minh
- Trước khi phát hành bắt buộc phải có phương án sao lưu, rollback, giám sát cảnh báo, kiểm tra định kỳ và danh sách giới hạn đã biết
- Khi phát hành và bàn giao bắt buộc phải nêu rõ vị trí log, chỉ số trọng yếu, ngưỡng cảnh báo, tần suất kiểm tra định kỳ và người phụ trách
- Không có bằng chứng xác minh thì không được đánh dấu là hoàn thành

## Cơ chế khôi phục khi thất bại

| Bước | Điều kiện thất bại | Mục tiêu khôi phục | Lộ trình leo thang khi không thể khôi phục |
| ------------------------------ | -------------------------------- | ------------------------------ | ------------------------------ |
| Bước 1: Khởi động dự án và xác nhận ranh giới | Loại dự án hoặc ranh giới chưa rõ | Xuất danh sách cần làm rõ và các giả định mặc định | Chờ người dùng xác nhận |
| Bước 2: Đặc tả yêu cầu và khế ước hành vi | Đầu vào, đầu ra chưa đầy đủ | Tạo bản nháp khế ước hành vi tối thiểu | Gắn nhãn các trường chờ xác nhận |
| Bước 3: Kiến trúc và phương án kỹ thuật | Tech stack chưa xác định | Gọi lựa chọn công nghệ để xuất ma trận ứng viên | Để người dùng quyết định |
| Bước 4: Kế hoạch triển khai và phân rã Wave | Phụ thuộc phức tạp hoặc tác vụ quá lớn | Phân tách lại theo module/điểm vào/miền dữ liệu | Xuất sơ đồ phụ thuộc |
| Bước 5: Triển khai mã nguồn và tự kiểm tra | Xác minh thất bại | Thu hẹp về lát cắt tối thiểu có thể tái hiện để sửa | Gắn nhãn bị chặn |
| Bước 6: Rà soát, kiểm thử và xác minh bảo mật | Môi trường không khả dụng | Xuất danh sách kiểm tra xác minh thủ công | Gắn nhãn hạng mục chưa kiểm thử thực tế |
| Bước 7: Phát hành, rollback, giám sát và bàn giao | Không có quyền phát hành, thông tin môi trường hoặc người nhận giám sát | Xuất gói triển khai, các bước rollback và danh sách vận hành | Do người có thẩm quyền thực hiện và xác nhận giám sát cảnh báo |
| Bước 8: Lưu trữ tri thức dự án | Bộ nhớ dự án không khả dụng | Xuất bản ghi bàn giao cục bộ | Gắn nhãn chưa lưu trữ |


> Quy chuẩn số lần thử lại xem thống nhất tại mục "Chuẩn mực thử lại khi thất bại" trong `delivery-assurance.md`, bảng này chỉ liệt kê các hạng mục khác biệt (Mục tiêu khôi phục / Lộ trình leo thang).

## Mẫu khởi động dự án

Bắt buộc điền ở Bước 1 của điều phối tổng thể dự án phần mềm/website; khuyến nghị điền trước khi khởi động các tác vụ phức tạp liên quan nhiều tệp khác:

```markdown
## Thông tin khởi động dự án

- **Tên dự án**:
- **Yêu cầu ban đầu**: (Mô tả yêu cầu gốc của người dùng)
- **Tech stack**:
- **Có tồn tại tính năng tối hậu không**: Có / Không
- **Định nghĩa tính năng tối hậu**: (Nếu có, một câu mô tả có thể xác minh được)
- **Ràng buộc kỹ thuật**: (Ví dụ: yêu cầu hiệu năng/tính tương thích/ràng buộc bảo mật)
- **Giới hạn số vòng lặp và điểm thay đổi**: Thực hiện theo mục "Vòng lặp và hội tụ" của `delivery-assurance.md`
- **Cấu hình vai trò**: Một Agent đảm nhận điều phối chính/triển khai/xác minh; khi thực sự cần nhiều Agent phối hợp thì phân tách theo mục "Bản tóm tắt ủy quyền" của `task-decomposition-and-execution.md`
```

---

## Tài liệu reference liên quan

- **website-project** (Điều phối tổng thể dự án website) — Nếu dự án thuộc website, trang CMS, trang web doanh nghiệp hoặc trang tiếp thị, chuyển sang điều phối tổng thể website
- **spec-driven-development** (Phát triển hướng Spec) — Tạo đặc tả yêu cầu, khế ước hành vi và tiêu chuẩn nghiệm thu
- **task-decomposition-and-execution** (Phân rã và thực thi tác vụ) — Phân rã các giai đoạn dự án thành các Wave và xác minh từng bước
- **tech-selection** (Lựa chọn công nghệ) — Lựa chọn tech stack, framework, cơ sở dữ liệu, hàng đợi, bộ nhớ đệm và phương án triển khai
- **api-design** (Thiết kế API) — HTTP API, mã lỗi, xác thực, phân trang và khế ước giao diện
- **mysql-database** (Cơ sở dữ liệu MySQL) — Cấu trúc bảng, chỉ mục, bảo mật SQL, giao dịch (transaction), truy vấn chậm và di trú/rollback
- **cms-development** (Phát triển mở rộng CMS) — Plugin PHP/CMS, giao diện mẫu (template), module trang quản trị và tầng truy cập dữ liệu
- **frontend-design** (Thiết kế frontend) — Trang quản trị, trạng thái tương tác, thiết kế đáp ứng (responsive) và xác minh trên trình duyệt
- **code-generation** (Sinh mã nguồn) — Sinh mã điểm vào, dịch vụ, giao diện, script và mã nghiệp vụ
- **code-review** (Rà soát mã nguồn) — Rà soát bảo mật, hiệu năng, khả năng bảo trì và mức độ tuân thủ quy chuẩn
- **test-generation** (Sinh ca kiểm thử) — Sinh kiểm thử đơn vị, tích hợp, hồi quy và kiểm thử biên
- **doc-generation** (Sinh tài liệu) — Sinh README, hướng dẫn triển khai, hướng dẫn sử dụng, hướng dẫn rollback và tài liệu vận hành kiểm tra định kỳ
- **project-memory-management** (Quản lý bộ nhớ dự án) — Lưu trữ cấu hình dự án, quyết định kiến trúc, nhật ký phát hành và quy chuẩn bảo trì
