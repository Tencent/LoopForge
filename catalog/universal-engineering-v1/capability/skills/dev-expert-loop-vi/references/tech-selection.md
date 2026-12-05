# Lựa chọn công nghệ -- Lựa chọn công nghệ thông minh

## Yêu cầu đầu vào

1. **Yêu cầu dự án** (bắt buộc): loại dự án, tính năng cốt lõi, người dùng mục tiêu
2. **Tình hình đội ngũ** (bắt buộc): quy mô đội ngũ, nền tảng kỹ thuật, mức độ kinh nghiệm
3. **Điều kiện ràng buộc** (tùy chọn): ngân sách, thời gian, yêu cầu hiệu năng, yêu cầu tuân thủ
4. **Tech stack hiện có** (tùy chọn): nếu đã lựa chọn sẵn một phần công nghệ
5. **Tùy chọn loại trừ** (tùy chọn): các công nghệ chắc chắn không sử dụng

## Quy trình thực hiện

### Bước 1: Phân tích yêu cầu

- Xác định loại dự án (ứng dụng Web, ứng dụng di động, nền tảng dữ liệu, thư viện công cụ cùng các loại khác)
- Làm rõ các yêu cầu chức năng cốt lõi và yêu cầu phi chức năng
- Xác định các ràng buộc then chốt (hiệu năng, bảo mật, khả năng mở rộng)

### Bước 2: Đề xuất theo phân loại công nghệ

| Phân loại | Yếu tố cân nhắc | Chiều đề xuất |
| ------------ | ------------------------------ | ------------------------------ |
| **Framework Frontend** | Độ phức tạp tương tác, yêu cầu SEO, kinh nghiệm đội ngũ | React/Vue/Angular/Svelte |
| **Framework Backend** | Lượng đồng thời, tính thời gian thực, độ trưởng thành hệ sinh thái | Spring/FastAPI/Express/Django |
| **Cơ sở dữ liệu** | Mô hình dữ liệu, tỷ lệ đọc/ghi, yêu cầu nhất quán | PostgreSQL/MySQL/MongoDB/Redis |
| **Triển khai & Vận hành** | Quy mô, ngân sách, năng lực vận hành của đội ngũ | Docker/K8S/Serverless/VPS |
| **Cache & Hàng đợi thông điệp** | Yêu cầu hiệu năng, nhu cầu tách ghép | Redis/RabbitMQ/Kafka |

### Bước 3: So sánh phương án

Đối với từng công nghệ ứng viên:

- **Ưu điểm**: điểm mạnh cốt lõi, độ trưởng thành của hệ sinh thái, mức độ sôi nổi của cộng đồng
- **Nhược điểm**: vấn đề đã biết, đường cong học tập, hạn chế
- **Kịch bản phù hợp**: bối cảnh sử dụng tối ưu
- **Kịch bản không phù hợp**: các trường hợp chắc chắn không thích hợp

### Bước 4: Đưa ra đề xuất

- Phương án ưu tiên + phương án dự phòng
- Lý do lựa chọn (dựa trên mức độ phù hợp với yêu cầu)
- **Lập luận phản chọn (bắt buộc)**: giải thích rõ ràng "tại sao không chọn phương án dự phòng" — liệt kê từng điểm một lý do vì sao các đánh đổi (trade-off) của phương án dự phòng là không thể chấp nhận được dưới các ràng buộc của dự án này, chứ không chỉ liệt kê ưu nhược điểm
- **Cái giá phải trả**: nợ kỹ thuật và giới hạn đã biết của phương án ưu tiên trong bối cảnh dự án này
- Đánh giá rủi ro và biện pháp giảm thiểu
- Ước tính chi phí chuyển đổi/học tập

> ⚠️ Trọng tâm: Việc lựa chọn công nghệ bắt buộc phải xuất ra "Lập luận phản chọn", chỉ đưa ra "Phương án ưu tiên + lý do" bị coi là chưa hoàn chỉnh; lập luận phản chọn phải giải thích "tại sao không chọn B", chứ không chỉ liệt kê "tại sao chọn A".

#### Xác minh lựa chọn (bắt buộc)

Sau khi xác định phương án đề xuất, bắt buộc phải hoàn thành các bước xác minh sau mới được đưa vào bản ghi quyết định:

- [ ] **Xác minh tính khả thi**: phương án ưu tiên có thể chạy thông suốt nguyên mẫu tối thiểu trên môi trường mục tiêu hay không
- [ ] **Xác minh tính tương thích**: tương thích với tech stack hiện có (phiên bản PHP/CMS/framework/cơ sở dữ liệu), không có xung đột đã biết
- [ ] **Xác minh phụ thuộc**: gói phụ thuộc có tồn tại hay không, còn đang được bảo trì hay không, có rủi ro thay đổi phiên bản lớn hay không
- [ ] **Xác minh hiệu năng**: hiệu năng dự kiến có đáp ứng yêu cầu hay không (nếu đã có dữ liệu benchmark thì trích dẫn, nếu không thì ghi chú "Chờ đo thực tế")
- [ ] **Xác minh bảo mật**: có CVE đã biết hay không, có cần thêm quyền hạn hay không, có phát sinh bề mặt tấn công mới hay không

Nếu một hạng mục nào đó không thể xác minh, bắt buộc phải ghi chú "Hạng mục chưa xác minh" và đánh giá rủi ro trong phần đề xuất, tuyệt đối không được bỏ qua.

### Bước 5: Ghi nhận quyết định

Sau khi hoàn tất lựa chọn công nghệ, ghi lại quyết định vào bộ nhớ dự án:

```markdown
## Decision Record: [技术选型名称]

**日期**: [YYYY-MM-DD]
**问题**: [需要解决的技术问题]

### 选项分析

| 选项    | 优势 | 劣势 | 适用场景 |
| ------- | ---- | ---- | -------- |
| [选项A] | ...  | ...  | ...      |
| [选项B] | ...  | ...  | ...      |

### 决策

**选择**: [最终选项]
**理由**: [核心原因]
**Trade-offs**: [接受的代价]

### 影响范围

- [影响的模块/项目]
- [需要学习的成本]

### 撤销条件

[什么情况下重新评估]
```

**Nhắc người dùng**: Sử dụng `project-memory-management` để ghi nhận quyết định này vào bộ nhớ dự án.

## Định dạng đầu ra

```
## 技术选型报告

**项目类型**：[类型]
**团队规模**：[规模]
**核心需求**：[需求摘要]

## 推荐方案

### 首选方案

| 层级 | 推荐技术 | 选型理由 |
|------|---------|---------|
| 前端 | [技术] | [理由] |
| 后端 | [技术] | [理由] |
| 数据库 | [技术] | [理由] |
| 部署 | [技术] | [理由] |

### 备选方案

[简要说明备选方案及适用情况]

## 详细对比

### [技术A] vs [技术B]

| 维度 | [技术A] | [技术B] |
|------|---------|---------|
| 学习成本 | [高/中/低] | [高/中/低] |
| 社区活跃度 | [高/中/低] | [高/中/低] |
| 性能 | [优/良/一般] | [优/良/一般] |
| 招聘难度 | [易/中/难] | [易/中/难] |

## 风险评估

| 风险 | 概率 | 影响 | 缓解措施 |
|------|------|------|---------|
| [风险1] | [高/中/低] | [高/中/低] | [措施] |

## 实施建议

1. [阶段1：MVP技术栈]
2. [阶段2：扩展和优化]
3. [阶段3：长期演进]
```

## Tiêu chuẩn chất lượng

- Đề xuất phải dựa trên yêu cầu cụ thể, không được đưa ra câu trả lời chung chung
- Bắt buộc phải đưa ra so sánh ít nhất 2 phương án ứng viên, không được chỉ đề xuất một phương án
- Đánh giá rủi ro phải cụ thể
- Bắt buộc phải cân nhắc tech stack hiện có và chi phí học tập của đội ngũ
- Không được đề xuất công nghệ đã ngừng bảo trì hoặc có mức độ sôi nổi cộng đồng thấp
- So sánh hiệu năng phải có căn cứ định lượng

## Cơ chế quay lui khi thất bại

| Bước | Điều kiện thất bại | Mục tiêu quay lui | Lộ trình leo thang khi không thể khôi phục |
| -------------------- | ------------------------------------- | -------------------------------------- | ------------------------------------------------ |
| Bước 1: Phân tích yêu cầu | Yêu cầu dự án quá rộng, không thể xác định ràng buộc then chốt | Liệt kê danh sách ràng buộc thường gặp, yêu cầu người dùng tích chọn | Xuất "Bảng câu hỏi làm rõ yêu cầu", chờ người dùng bổ sung |
| Bước 2: Đề xuất theo phân loại công nghệ | Nền tảng kỹ thuật của đội ngũ lệch nghiêm trọng so với hướng đề xuất | Ưu tiên đề xuất tech stack mà đội ngũ quen thuộc, ghi chú chi phí học tập | Xuất ra hai bộ phương án (đội ngũ quen thuộc vs công nghệ tiên tiến) để người dùng cân nhắc |
| Bước 3: So sánh phương án | Công nghệ ứng viên thiếu dữ liệu định lượng | Ghi chú "Dữ liệu chờ xác minh", cung cấp so sánh định tính | Đề xuất bổ sung dữ liệu định lượng sau khi xác minh POC |
| Bước 4: Đưa ra đề xuất | Trade-off giữa phương án ưu tiên và phương án dự phòng gần tương đương, khó quyết định | Xuất ma trận quyết định để người dùng quyết định cuối cùng | Đề xuất xác minh POC phạm vi nhỏ trước khi ra quyết định |
| Bước 5: Ghi nhận quyết định | Hệ thống bộ nhớ dự án không khả dụng | Xuất Decision Record ra tệp cục bộ | Ghi chú "Quyết định chưa được lưu trữ lâu dài", nhắc người dùng lưu thủ công |


> Quy chuẩn số lần thử lại xem thống nhất tại mục "Đường cơ sở thử lại khi thất bại" trong `delivery-assurance.md`; bảng này chỉ liệt kê các điểm khác biệt (Mục tiêu quay lui / Lộ trình leo thang).

### Ma trận đề xuất phiên bản PHP cho CMS

Khi dự án liên quan đến CMS PHP+MySQL, ma trận dưới đây là căn cứ bắt buộc phải tra cứu:

| CMS | Phiên bản tối thiểu | Phiên bản đề xuất | Lưu ý không tương thích |
| ------------- | -------- | -------- | --------------------- |
| EmpireCMS 7.5 | 7.4 | 8.2 | Cần bản vá tương thích PHP 8 |
| WordPress 6.x | 7.4 | 8.2 | Một số plugin cũ không tương thích 8.3+ |
| ThinkPHP 6 | 7.4 | 8.2 | |
| ThinkPHP 8 | 8.0 | 8.2 | |
| Laravel 9 | 8.0 | 8.1 | |
| Laravel 10 | 8.1 | 8.2 | |
| Laravel 11 | 8.2 | 8.3 | |
| CodeIgniter 4 | 7.4 | 8.2 | |
| DedeCMS v5.7 | 5.6 | 7.4 | Không hỗ trợ PHP 8 |
| Hyperf | 8.0 | 8.2 | Theo phiên bản Swoole |

**Nguyên tắc lựa chọn**: Yêu cầu của CMS ưu tiên hàng đầu → Người dùng chỉ định → Mặc định 8.2. Xem chi tiết tại `cms-development.md`.

## Đường cơ sở Runtime và chiến lược phiên bản

Lựa chọn công nghệ xác định "dùng công nghệ nào", còn mục này xác định "ít nhất dùng phiên bản nào" — tránh tình trạng sau khi lên production mới phát hiện môi trường mục tiêu thấp hơn yêu cầu tối thiểu.

### Bảng đường cơ sở (hạng mục bắt buộc trong đầu ra lựa chọn công nghệ)

| Runtime | Hỗ trợ tối thiểu | Đề xuất | Theo dõi EOL | Phương tiện kiểm tra |
| --- | --- | --- | --- | --- |
| PHP | Phiên bản vẫn còn trong thời hạn hỗ trợ bảo mật chính thức | Bản ổn định kế mới nhất | Trang Supported Versions chính thức | `php -v` + quét `php8_compat` |
| Node.js | Phiên bản LTS hiện tại hoặc còn trong thời hạn bảo trì | LTS mới nhất | Bảng Release chính thức của Node | `node -v` |
| JDK | LTS vẫn còn được bảo trì | LTS mới nhất | Lộ trình hỗ trợ của nhà cung cấp | `java -version` + `java_compat` |
| Python | Phiên bản vẫn còn trong thời hạn hỗ trợ bảo mật chính thức | Bản ổn định kế mới nhất | Trang trạng thái phiên bản chính thức của Python | `python -V` |
| MySQL / MariaDB | Còn trong thời hạn hỗ trợ chính thức | GA mới nhất | Trang vòng đời chính thức | `SELECT VERSION()` + `mysql-database.md` |
| Trình duyệt (dự án Frontend) | Phiên bản tối thiểu bao phủ ≥95% người dùng mục tiêu | Đường cơ sở phổ biến | Tỷ lệ sử dụng caniuse | Cấu hình `browserslist` |

### Ba chiến lược

1. **Cấm dùng phiên bản EOL** — Khi chọn trúng phiên bản đã ngừng bảo trì bảo mật (như PHP 7.4, Node 16), phải liệt kê thành hạng mục rủi ro và đưa ra cửa sổ thời gian chuyển đổi; không được lấy lý do "môi trường thực tế đang chạy" để âm thầm chấp nhận.
2. **Đường cơ sở phải được tuyên bố thành văn bản** — Ghi vào mục Conventions trong bộ nhớ dự án hoặc chương Runtime của README dự án; thỏa thuận miệng không cấu thành đường cơ sở (không có tuyên bố thì không có căn cứ kiểm tra).
3. **Dò tìm ≠ Tuân thủ đường cơ sở** — Cơ chế dò tìm đa phiên bản của `lint_on_write.py` / `java_compat.py` chỉ trả lời "trên máy có gì", không trả lời "có đáp ứng đường cơ sở hay không"; trước khi phát hành phải đối chiếu từng hạng mục giữa đường cơ sở và phiên bản đo thực tế.

> Phiên bản PHP trong kịch bản CMS lấy giá trị từ "Ma trận đề xuất phiên bản PHP cho CMS"; ma trận đưa ra ngưỡng dưới, mục này đưa ra chiến lược, cả hai được áp dụng đồng thời trong dự án CMS.

## Reference liên quan

- **software-project** (Điều phối tổng thể dự án phần mềm) — Kết quả lựa chọn công nghệ cần liên kết ngược về quy trình điều phối tổng thể `software-project.md`, làm một phần của bản ghi quyết định kiến trúc và sản phẩm bàn giao
- **frontend-design** (Thiết kế Frontend) — Sau khi chọn framework/thư viện component/hệ thống thiết kế Frontend, có thể dùng `frontend-design` để xuất quy chuẩn triển khai trang và component
- **api-design** (Thiết kế API) — Sau khi xác định tech stack, có thể dùng `api-design` để thiết kế quy chuẩn giao diện API
- **cms-development** (Phát triển tùy biến CMS) — Kịch bản CMS PHP+MySQL tham khảo đề xuất phiên bản PHP và dò tìm CMS trong `cms-development.md`
- **mysql-database** (Cơ sở dữ liệu MySQL) — Khi chọn MySQL hoặc liên quan đến SQL/index/transaction/migration, tham khảo `mysql-database.md`
- **code-generation** (Sinh mã nguồn) — Sau khi xác định framework, có thể dùng `code-generation` để sinh khung sườn dự án
- **doc-generation** (Sinh tài liệu) — Sau khi hoàn tất lựa chọn công nghệ, có thể dùng `doc-generation` để sinh tài liệu quyết định kỹ thuật
- **project-memory-management** (Quản lý bộ nhớ dự án) — Ghi nhận quyết định lựa chọn công nghệ (Decision Record) và ma trận đề xuất phiên bản CMS
