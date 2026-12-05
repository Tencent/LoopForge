# Tổng quản lý dự án website -- Quy trình bàn giao xây dựng website từ nhu cầu đến khi vận hành (Go-live)

Cung cấp quy trình tổng quản lý cấp dự án hoàn chỉnh từ khởi động dự án, đặc tả yêu cầu, lập kế hoạch trang web, thiết kế triển khai đến vận hành và bảo trì (O&M), áp dụng cho các trang web chính thức của doanh nghiệp, trang đích tiếp thị (landing page), trang web CMS, trang quản trị backend, cổng thông tin nội dung và ứng dụng Web vừa và nhỏ.

> Skill này không thay thế `task-decomposition-and-execution`, mà xác định các giai đoạn và hạng mục nghiệm thu mà dự án website bắt buộc phải bao phủ trước khi tiến hành chia nhỏ; sau đó gọi `task-decomposition-and-execution` để chuyển đổi các giai đoạn thành tác vụ Wave.
>
> **Tệp này chỉ viết nội dung đặc thù của website**; **quy trình dự án chung** (mẫu khởi động dự án, kiểm soát vòng lặp, đường ống xây dựng và phát hành) **xem tại `software-project.md`** — tệp này cung cấp liên kết tại các bước tương ứng, không lặp lại nội dung.

## Yêu cầu đầu vào

1. **Loại website** (Bắt buộc): Trang web doanh nghiệp / Trang tiếp thị / Trang CMS / Quản trị backend / Cổng thông tin / Thương mại điện tử / Trang công cụ
2. **Mục tiêu kinh doanh** (Bắt buộc): Trưng bày thương hiệu, chuyển đổi khách hàng, xuất bản nội dung, dịch vụ thành viên, quản lý dữ liệu, v.v.
3. **Người dùng mục tiêu** (Bắt buộc): Khách truy cập, khách hàng, nhà vận hành, quản trị viên, nhân viên bán hàng, biên tập viên, v.v.
4. **Ràng buộc kỹ thuật** (Tùy chọn): CMS / Phiên bản PHP / Khung frontend / Máy chủ / Cơ sở dữ liệu / Dịch vụ bên thứ ba
5. **Yêu cầu phát hành** (Tùy chọn): Tên miền, hồ sơ ICP, SSL, thời gian phát hành, phạm vi di chuyển, yêu cầu hoàn tác (rollback)

## Quy trình thực hiện

### Bước 1: Khởi động dự án và xác nhận phạm vi

- **Điền mẫu khởi động dự án**: Mẫu xem tại `software-project.md` Bước 1, điền thông tin **đặc thù của website** vào đây (loại website, mục tiêu kinh doanh, tiêu chuẩn thành công, yêu cầu phát hành), làm cơ sở cho việc phân rã Wave và kiểm soát vòng lặp tiếp theo
- Làm rõ mục tiêu website, tiêu chuẩn thành công, thời gian phát hành và ranh giới bàn giao
- Đánh giá xem đây là phát triển thứ cấp CMS, trang tĩnh, kiến trúc tách biệt frontend-backend hay hệ thống quản trị backend
- Xác định phân công vai trò: Phía doanh nghiệp, Thiết kế, Frontend, Backend, Kiểm thử (QA), Vận hành (Ops), Người nghiệm thu
- Làm rõ những việc không làm (Out of scope), tránh lan rộng phạm vi (scope creep)

```
✓ Thông tin khởi động dự án:
- Loại website: [Loại]
- Mục tiêu kinh doanh: [Mục tiêu]
- Tiêu chuẩn thành công: [Tiêu chuẩn có thể kiểm chứng]
- In scope: [Phạm vi]
- Out of scope: [Nội dung không làm]
```

### Bước 2: Đặc tả yêu cầu và lập kế hoạch trang web

Gọi `spec-driven-development` để xuất bản hợp đồng hành vi, đồng thời bổ sung kế hoạch đặc thù của website:

- Sơ đồ trang web (Sitemap): Danh mục, loại trang, phân cấp, cấu trúc URL
- Danh sách trang: Trang chủ, trang danh sách, trang chi tiết, trang biểu mẫu, trang tìm kiếm, trang đăng nhập, trang quản trị
- Luồng người dùng: Điểm truy cập, luồng chuyển đổi cốt lõi, luồng ngoại lệ
- Mô hình nội dung: Danh mục, bài viết, sản phẩm, trường hợp (case study), tải xuống, biểu mẫu, mục cấu hình
- Mô hình phân quyền: Khách vãng lai, thành viên, biên tập viên, quản trị viên, quản trị viên cấp cao

### Bước 3: Chiến lược nội dung và SEO

- Xác định TDK (Title / Description / Keywords) cho từng loại trang
- Lập kế hoạch `sitemap.xml`, `robots.txt`, canonical, breadcrumb (đường dẫn điều hướng)
- Đặt tên hình ảnh, thẻ alt, tỷ lệ kích thước, chiến lược nén
- Dữ liệu cấu trúc (Structured data): Organization / Article / Product / Breadcrumb, v.v.
- Nghiệm thu nội dung: Bản thảo, hình ảnh, dữ liệu danh mục, dữ liệu kiểm thử, dữ liệu chính thức

### Bước 4: Thiết kế frontend và phương án tương tác

Gọi `frontend-design` để hoàn thành:

- Kiến trúc thông tin và các khối trang
- Token trực quan, quy chuẩn thành phần (components), điểm ngắt responsive (breakpoint)
- Các trạng thái Loading / Empty / Error / Disabled, v.v.
- Xác thực biểu mẫu (form validation), chống gửi lặp, xác nhận hai lần
- Danh sách kiểm tra trình duyệt

### Bước 5: Phương án kỹ thuật và thiết kế dữ liệu/API

Gọi các sub-skill tương ứng theo loại dự án:

- Dự án CMS: Gọi `cms-development`, xác nhận CMS, phiên bản PHP, tiền tố bảng, biến template và quy chuẩn plugin
- Dự án giao diện (API): Gọi `api-design`, định nghĩa xác thực (auth), API, mã lỗi, phân trang và quyền hạn
- Thay đổi cơ sở dữ liệu: Gọi `mysql-database`, làm rõ cấu trúc bảng, chỉ mục (index), migration, sao lưu và hoàn tác
- Phối hợp frontend-backend: Xác định trường API, giá trị null, trạng thái lỗi và trạng thái quyền
- Nhận diện tác vụ dài (Long-running tasks): Nhập/xuất hàng loạt, tạo trang tĩnh, xây dựng lại chỉ mục, thu thập đồng bộ, nén ảnh, v.v. bắt buộc phải áp dụng kiến trúc chống đơ (AJAX progressive) dạng `Init → Step → Poll`

### Bước 6: Phân rã tác vụ và thực thi Wave

Gọi `task-decomposition-and-execution`, phân rã thành các Wave có thể kiểm chứng theo các giai đoạn sau:

| Wave | Nội dung | Kiểm chứng |
| - | - | - |
| Wave 1 | Cấu trúc dự án, môi trường, cấu hình cơ bản | Khởi động được / Truy cập được |
| Wave 2 | Mô hình dữ liệu, trường CMS / API giao diện | Đọc ghi dữ liệu chính xác |
| Wave 3 | Mẫu trang / Thành phần frontend | Render trang chính xác |
| Wave 4 | Tương tác, biểu mẫu, phân quyền, backend | Luồng nghiệp vụ hoạt động suôn sẻ |
| Wave 5 | SEO, hiệu năng, bảo mật, tương thích, chống đơ tác vụ dài | Vượt qua danh sách kiểm tra |
| Wave 6 | Triển khai, nghiệm thu, bàn giao | Phát hành có thể hoàn tác |

**Tiếp quản kiểm soát vòng lặp**: Vòng lặp mặc định, vòng lặp tối đa an toàn và tiêu chí kết thúc **xem tại `software-project.md` trong phần "Bước 4: Kế hoạch thực hiện và phân rã Wave" (phần tiếp quản kiểm soát vòng lặp)** (định nghĩa của nó xem tại `software-project.md` "Mẫu khởi động dự án" và `delivery-assurance.md` "Vòng lặp và hội tụ"), ở đây không lặp lại.

### Bước 7: Kiểm thử, bảo mật và xác thực tương thích

- Kiểm thử chức năng: Luồng cốt lõi, luồng ngoại lệ, luồng phân quyền
- Kiểm thử trình duyệt: Di động / Máy tính bảng / Máy tính để bàn, các trình duyệt phổ biến
- Kiểm tra bảo mật: SQL injection, XSS, CSRF, tải lên tệp, vượt qua phân quyền (privilege escalation)
- Kiểm tra CMS: Bộ nhớ đệm template, đường dẫn tài nguyên tĩnh, trường backend, sao lưu dữ liệu
- Kiểm tra PHP/CMS: Lint phiên bản PHP mục tiêu, nhật ký lỗi không có lỗi chí mạng mới phát sinh
- Kiểm tra tác vụ dài: Init tạo tác vụ, Step xử lý theo lô, Poll thăm dò trạng thái, xác minh tiến độ, lỗi, thử lại/hủy và chống gửi lặp

### Bước 8: Tối ưu hiệu năng và chuẩn bị phát hành

- Nén hình ảnh, lazy loading, chiến lược WebP/AVIF
- Nén CSS/JS, chiến lược cache, CDN, số phiên bản tài nguyên tĩnh
- Core Web Vitals: Đường cơ sở LCP / CLS / INP
- Truy vấn chậm cơ sở dữ liệu, chỉ mục, phân trang, cache
- Danh sách kiểm tra trước phát hành: Tên miền, SSL, hồ sơ ICP, biến môi trường, tác vụ định kỳ (cron), quyền tệp
- Phương án hoàn tác: Hoàn tác mã nguồn, sao lưu cơ sở dữ liệu, sao lưu cấu hình

### Bước 8.5: Đường ống xây dựng và phát hành (CI/CD)

> Các giai đoạn đường ống, yêu cầu bắt buộc và quy trình dự phòng khi thất bại **được tổng hợp tại `software-project.md` trong phần "Đường ống xây dựng và phát hành (CI/CD)"**, không ghi lại ở đây; **các điểm chú ý khi phát hành đặc thù của website** (số phiên bản tài nguyên tĩnh và CDN, danh sách kiểm tra phát hành cùng sao lưu hoàn tác, luồng kiểm tra khói - smoke test) đã được liệt kê ở Bước 8 và Bước 9.

### Bước 9: Triển khai phát hành và nghiệm thu bàn giao

- Triển khai đến môi trường mục tiêu, ghi lại phiên bản phát hành và các tệp thay đổi
- Thực hiện kiểm tra khói (smoke test) sau phát hành: Truy cập, đăng nhập, biểu mẫu, tìm kiếm, backend, các trang cốt lõi
- Kết nối thống kê và giám sát: PV/UV, chuyển đổi biểu mẫu, nhật ký lỗi, nhật ký truy cập
- Tài liệu bàn giao: Tài khoản backend, hướng dẫn vận hành, hướng dẫn triển khai, hướng dẫn hoàn tác, đường dẫn mã nguồn
- Nghiệm thu người dùng: Người nghiệm thu, thời gian nghiệm thu, kết luận nghiệm thu, các vấn đề tồn đọng

### Bước 10: Tích lũy O&M và bộ nhớ dự án

Gọi `project-memory-management` để ghi lại:

- Ngăn xếp công nghệ, phiên bản CMS, phiên bản PHP, máy chủ, cơ sở dữ liệu, đường dẫn triển khai
- Sơ đồ trang web, mô hình nội dung, biến template, quy chuẩn thành phần
- Ghi chép phát hành, phương án hoàn tác, bàn giao tài khoản, chiến lược sao lưu
- Hạn chế đã biết, tối ưu hóa tiếp theo, danh sách kiểm tra tuần tra O&M

## Định dạng đầu ra

```markdown
## Phương án bàn giao dự án website

### 1. Khởi động dự án

- **Loại website**: [Loại]
- **Mục tiêu kinh doanh**: [Mục tiêu]
- **Tiêu chuẩn thành công**: [Tiêu chuẩn]
- **Yêu cầu phát hành**: [Thời gian / Tên miền / Môi trường]

### 2. Sơ đồ trang web (Sitemap)

| Trang / Danh mục | URL | Mô hình nội dung | Quyền hạn | Yêu cầu SEO |
| ---------------- | --- | ---------------- | --------- | ----------- |
| Trang chủ | / | Cục cấu hình / Nội dung đề xuất | Công khai | TDK / Dữ liệu cấu trúc |

### 3. Danh sách trang và chức năng

| Mô-đun | Trang / Chức năng | Ưu tiên | Tiêu chuẩn nghiệm thu |
| ------ | ----------------- | ------- | --------------------- |
| [Mô-đun] | [Chức năng] | P0 / P1 / P2 | [Tiêu chuẩn có thể kiểm chứng] |

### 4. Phương án kỹ thuật

| Tầng | Phương án | Giải thích |
| ---- | --------- | ---------- |
| Frontend | [Công nghệ / Template] | [Giải thích] |
| CMS / Backend | [Công nghệ] | [Giải thích] |
| Cơ sở dữ liệu | [Tech] | [Giải thích] |
| Triển khai | [Môi trường] | [Giải thích] |

### 5. Kế hoạch thực thi Wave

| Wave | Tác vụ | Phụ thuộc | Kiểm chứng |
| ---- | ------ | --------- | ---------- |
| Wave 1 | [Tác vụ] | Không | [Lệnh / Mục kiểm tra] |

### 6. Kiểm tra phát hành

| Mục kiểm tra | Trạng thái | Bằng chứng |
| ------------ | ---------- | ---------- |
| Tên miền / SSL | Đạt / Chưa đạt | [Bằng chứng] |
| SEO cơ bản | Đạt / Chưa đạt | [Bằng chứng] |
| Hiệu năng | Đạt / Chưa đạt | [Bằng chứng] |
| Chống đơ tác vụ dài | Đạt / Chưa đạt | [Bằng chứng xác thực Init/Step/Poll] |
| Bảo mật | Đạt / Chưa đạt | [Bằng chứng] |
| Sao lưu / Hoàn tác | Đạt / Chưa đạt | [Bằng chứng] |

### 7. Tài liệu bàn giao

- Tài khoản backend:
- Hướng dẫn vận hành:
- Hướng dẫn triển khai:
- Hướng dẫn hoàn tác:
- Hạn chế đã biết:
```

## Tiêu chuẩn chất lượng

- Phải định nghĩa loại website, mục tiêu kinh doanh và tiêu chuẩn thành công trước khi phân rã tác vụ
- Phải bao gồm sơ đồ trang web, danh sách trang, mô hình nội dung và mô hình phân quyền
- Phải bao gồm thiết kế frontend, phương án CMS/API/dữ liệu, kiểm thử, bảo mật, SEO, hiệu năng, triển khai, nghiệm thu, O&M
- Khi liên quan đến các tác vụ dài như xử lý hàng loạt, tạo tĩnh, thu thập đồng bộ, nhập/xuất, bắt buộc phải bao gồm thiết kế chống đơ `Init → Step → Poll`
- Mỗi Wave phải có phương pháp kiểm chứng, không được chỉ viết "Hoàn thành phát triển"
- Phải có phương án sao lưu và hoàn tác trước khi phát hành
- Bàn giao phải bao gồm tài khoản backend, hướng dẫn vận hành, hướng dẫn triển khai và hạn chế đã biết
- Không được đánh dấu là hoàn thành nếu không có bằng chứng kiểm chứng

## Cơ chế dự phòng khi thất bại (Fallback)

| Bước | Điều kiện thất bại | Mục tiêu hoàn tác | Đường dẫn nâng cấp khi không thể phục hồi |
| - | - | - | - |
| Bước 1: Khởi động dự án và xác nhận phạm vi | Mục tiêu hoặc phạm vi không rõ ràng | Xuất bản danh sách làm rõ phạm vi | Chờ phía doanh nghiệp xác nhận |
| Bước 2: Đặc tả yêu cầu và lập kế hoạch trang web | Trang / danh mục không hoàn chỉnh | Tạo bản thảo sơ đồ trang web tối thiểu | Yêu cầu người dùng bổ sung danh mục và trang |
| Bước 3: Chiến lược nội dung và SEO | Thiếu tài liệu văn bản | Dùng danh sách giữ chỗ nội dung thay thế nội dung chính thức | Đánh dấu tắc nghẽn tài liệu |
| Bước 4: Thiết kế frontend và phương án tương tác | Không có quy chuẩn thương hiệu | Sử dụng token thiết kế trung tính | Yêu cầu cung cấp trang tham khảo / màu thương hiệu |
| Bước 5: Phương án kỹ thuật và thiết kế dữ liệu/API | CMS / Ngăn xếp công nghệ không chắc chắn | Vào giai đoạn lựa chọn công nghệ hoặc dò quét CMS | Xuất bản ma trận lựa chọn để người dùng quyết định |
| Bước 6: Phân rã tác vụ và thực thi Wave | Phụ thuộc tác vụ phức tạp | Gọi phân rã tác vụ để nhóm lại Wave theo mô-đun | Xuất biểu đồ phụ thuộc và tách giai đoạn |
| Bước 7: Kiểm thử, bảo mật và xác thực tương thích | Môi trường không khả dụng | Xuất bản danh sách kiểm tra thủ công | Đánh dấu các hạng mục chưa thực kiểm tra |
| Bước 8: Tối ưu hiệu năng và chuẩn bị phát hành | Thiếu thông tin môi trường sản xuất | Xuất bản danh sách điều kiện tiên quyết phát hành | Chờ O&M / người dùng bổ sung |
| Bước 9: Triển khai phát hành và nghiệm thu bàn giao | Không có quyền phát hành | Xuất bản gói triển khai và các bước triển khai | Thực hiện bởi nhân sự có thẩm quyền |
| Bước 10: Tích lũy O&M và bộ nhớ dự án | Bộ nhớ dự án không khả dụng | Xuất bản ghi chép bàn giao vào tệp cục bộ | Đánh dấu chưa tích lũy |

> Khẩu kính số lần thử lại được thống nhất tại `delivery-assurance.md` "Đường cơ sở thử lại khi thất bại", bảng này chỉ liệt kê các mục khác biệt (Mục tiêu hoàn tác / Đường dẫn nâng cấp).

## Tài liệu tham khảo liên quan (Reference)

- **software-project** (Tổng quản lý dự án phần mềm) — Nếu dự án không thuộc phạm vi website / CMS / trang tiếp thị (ví dụ: dịch vụ API, công cụ CLI, module backend, tập lệnh dữ liệu), hãy chuyển sang `software-project.md` để tổng quản lý
- **spec-driven-development** (Phát triển hướng đặc tả) — Tạo đặc tả yêu cầu, Scenario và tiêu chuẩn nghiệm thu
- **task-decomposition-and-execution** (Phân rã và thực thi tác vụ) — Phân rã các giai đoạn website thành Wave và xác thực từng bước
- **frontend-design** (Thiết kế frontend) — Xuất bản UI/UX, responsive, trạng thái tương tác và phương án kiểm tra trình duyệt
- **cms-development** (Phát triển thứ cấp CMS) — Xử lý CMS PHP+MySQL, template, plugin, cơ sở dữ liệu và quy chuẩn bảo mật
- **mysql-database** (Cơ sở dữ liệu MySQL) — Xử lý cấu trúc bảng, chỉ mục, bảo mật SQL, truy vấn chậm, migration hoàn tác và bảo mật dữ liệu
- **api-design** (Thiết kế API) — Thiết kế giao diện, xác thực, mã lỗi và quy chuẩn phân trang
- **code-generation** (Sinh mã nguồn) — Tạo trang, thành phần, giao diện và mã nghiệp vụ
- **code-review** (Đánh giá mã nguồn) — Đánh giá bảo mật, hiệu năng, tính bảo trì và độ tuân thủ quy chuẩn
- **test-generation** (Sinh ca kiểm thử) — Tạo kiểm thử đơn vị, tích hợp, đầu cuối (E2E) và hồi quy
- **doc-generation** (Sinh tài liệu) — Tạo README, hướng dẫn triển khai, hướng dẫn vận hành và tài liệu bàn giao
- **project-memory-management** (Quản lý bộ nhớ dự án) — Tích lũy cấu hình trang web, đường dẫn triển khai, O&M và thông tin bàn giao
