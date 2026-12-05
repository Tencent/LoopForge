# Câu hỏi thường gặp (FAQ)

Các thắc mắc thường gặp, vùng cấm thực thi, xử lý khi xác minh thất bại và các yêu cầu ngoài phạm vi trong quá trình sử dụng dev-expert. Nguồn quy tắc chi tiết được chú thích theo tên chương/mục để tiện tra cứu lại SKILL.md hoặc reference tương ứng.

> Phiên bản: 2.3.3 (đồng bộ từ frontmatter của `SKILL.md`; xem thay đổi tại `CHANGELOG.md`)

> 📌 **TL;DR**
>
> - Không biết chọn kỹ năng nào? **Hãy mô tả trực tiếp mục tiêu**, hệ thống sẽ tự động định tuyến + kết hợp, nếu chọn nhầm sẽ nhắc xác nhận, không làm bừa.
> - Sợ vướng lỗi? Hãy lướt qua "Tổng quan nhanh giới hạn năng lực"; các lằn ranh đỏ (ghép chuỗi SQL trực tiếp / ghi DB mù quáng / bỏ qua xác minh) chắc chắn sẽ bị chặn.
> - Tác vụ dài / đổi máy tính? Dựa vào điểm kiểm tra `.ai-memory/handoff.md` để làm tiếp, không mất tiến độ.
> - Sửa nhầm? Bản sao lưu tự động `.bak` sẽ hỗ trợ khôi phục, sao chép đè lại tệp gốc để hoàn tác (**đừng xóa thủ công `.bak`**).
> - Không hiểu thông báo lỗi? Hãy yêu cầu "phiên bản dễ hiểu cho người thường", hệ thống bắt buộc phải nêu rõ "Chuyện gì đã xảy ra / Nguyên nhân / Hướng xử lý".

### Tra cứu nhanh chủ đề FAQ

> 🚀 **Lần đầu sử dụng? Chỉ cần xem đoạn này**: Hãy nói thẳng yêu cầu, hệ thống tự động định tuyến + kết hợp; chỉ khi "gặp lỗi / không chắc có làm được không / muốn điều chỉnh" mới cần cuộn xuống xem tiếp.

<details>
<summary>Tìm theo chủ đề (nhấn để mở)</summary>

| Bạn muốn tìm hiểu | Xem mục nào |
| ---------------------------------------------------------- | -------------------------------------------------------- |
| Cách chọn / kích hoạt kỹ năng nào, từ khóa không khớp | 1. Định tuyến và lựa chọn kỹ năng con |
| Những việc nào không được làm | 2. Danh sách vùng cấm thực thi / 6. Yêu cầu ngoài phạm vi / "Tổng quan nhanh giới hạn năng lực" ở đầu trang |
| Không hiểu thông báo lỗi, xử lý thế nào khi xác minh thất bại | 3. Xử lý khi xác minh thất bại / 4. Xử lý ngoại lệ và độ ổn định |
| Các phản mẫu và lỗi thường gặp | 5. Các phản mẫu và lỗi thường gặp |
| Gọi tường minh bằng `@` và định tuyến tự động | 7. Gọi tường minh và định tuyến tự động |
| Sub-agent có thể sửa mã nguồn không | 8. Giới hạn của Sub-agent |
| Tiếp tục tác vụ dài / điểm kiểm tra / bàn giao đáng tin cậy / mở quyền | 9. Thực thi tác vụ dài và sản phẩm đầu ra đáng tin cậy |
| An toàn cơ sở dữ liệu / migration / truy vấn chậm | 10. An toàn cơ sở dữ liệu và migration |
| Giới hạn chuyên biệt cho CMS / Laravel / Java | 11. Giới hạn chuyên biệt cho lĩnh vực và framework |
| Bộ nhớ dự án / tiếp tục làm trên máy khác | 12. Khôi phục phiên mới và bộ nhớ dự án |
| Tài liệu / Spec / lựa chọn công nghệ | 13. Tác vụ tài liệu và đặc tả |
| Chuyên đề JS / Node.js | 14. Chuyên đề JavaScript |
| Bật / kiểm tra / xử lý sự cố / tắt Hooks | 15. Cơ chế bảo vệ tự động Hooks |
| Làm rõ yêu cầu / Wayfinder / ranh giới module | 16. Làm rõ yêu cầu và ranh giới module |
| Bảo đảm bàn giao / báo cáo kết thúc / sổ lỗi thường gặp | 17. Bảo đảm bàn giao và quản lý sổ lỗi thường gặp |
| Kết hợp đa kỹ năng và kích hoạt nâng cao | 18. Kết hợp kỹ năng con và kích hoạt nâng cao |
| Ví dụ mã nguồn có thể sao chép dùng ngay | 19. Ví dụ mã nguồn thực tế của các kỹ năng phổ biến |
| Chỉnh sửa / hoàn tác / tiếng Trung / tiết kiệm token / bước đầu tiên | 20. Giải đáp bổ sung cho người mới |
| Gỡ lỗi nguyên nhân gốc / điều hướng giai đoạn / hậu kiểm sự cố / mô hình hóa mối đe dọa / sẵn sàng production | 21. Chuyên đề lớp kỷ luật kỹ thuật |

</details>

## Xem phần này trước: Phiên bản dễ hiểu cho người thường

| Bạn gặp tình huống | Làm gì trước | Không nên làm gì |
| -------------------------- | -------------------------------------------- | ------------------------------------ |
| Không biết nên dùng kỹ năng nào | Mô tả trực tiếp mục tiêu, ví dụ "Giúp tôi sửa lỗi này" | Không cần phải học thuộc hết toàn bộ từ khóa kích hoạt |
| Không hiểu thông báo lỗi | Yêu cầu xuất ra "Chuyện gì đã xảy ra / Nguyên nhân có thể / Hướng khắc phục" | Không tự ý sửa cấu hình chỉ dựa theo thuật ngữ chuyên môn |
| Mạng bị treo hoặc tải xuống thất bại | Cho phép thử lại an toàn tối đa 2 lần và ghi lại lỗi cuối cùng | Không tự động thử lại đối với các thao tác ghi, trừ tiền hoặc phát hành |
| Liên quan đến cơ sở dữ liệu, phân quyền, cấu hình production | Xem trước phương án, phạm vi ảnh hưởng, lộ trình hoàn tác và xác minh | Không đi thẳng vào luồng xử lý nhanh |
| Quá nhiều tài liệu, không biết xem tệp nào | Xem README để biết điểm vào, xem FAQ để tránh lỗi, xem references để biết chi tiết | Không đọc toàn bộ các tệp reference cùng một lúc |

### Tổng quan nhanh giới hạn năng lực: Những việc kỹ năng này dứt khoát không làm

Danh sách đầy đủ xem tại mục 2. Danh sách vùng cấm thực thi và mục 6. Yêu cầu ngoài phạm vi; điểm qua trước ở đây để tránh làm giữa chừng mới phát hiện không thực hiện được.

**① Các lĩnh vực không bao phủ (chỉ giải thích ranh giới, không thay thế quy trình chuyên biệt)**
Nghiên cứu người dùng · Lập lịch công số · Điều phối container chuyên sâu · Cấu hình IDE · Quy trình theo dõi lỗi · Quét bảo mật chuyên sâu. (`technical-strategy` / `tech-influence` / `engineering-metrics` **chỉ bao phủ ở tầng tiêu chí đánh giá, phương tiện truyền đạt và chuẩn đo lường**, các quyết định và thúc đẩy ở cấp độ tổ chức không nằm trong phạm vi.)

**② Các cách làm bị cấm (vi phạm sẽ bị cổng an toàn chặn / kết quả bàn giao không hợp lệ)**
Ghép chuỗi SQL trực tiếp · Dùng Shell ghi tệp tiếng Trung/UTF-8 · Sửa đổi lan rộng xuyên module · Mã hóa cứng khóa bí mật · Bỏ qua xác minh để bàn giao thẳng · Thử lại khi lỗi thuộc nhóm bảo mật/dữ liệu · Tự đoán để bổ sung quy tắc nghiệp vụ · Thực thi ghi cơ sở dữ liệu qua luồng nhanh · Đưa sửa đổi xuyên module (≥2) / thay thế hàng loạt (>10 chỗ) vào luồng nhanh.

**③ Các giới hạn kỹ thuật dễ bị bỏ qua nhất**

- **Tải tối đa 3 tệp reference mỗi lần**: gắn quá nhiều kỹ năng con trong một câu sẽ kích hoạt cơ chế hoàn tác "định tuyến quá mức", chỉ giữ lại lựa chọn ưu tiên hàng đầu + các tệp phối hợp cần thiết (xem mục 1, Q4).
- **Sub-agent bị cấm viết/sửa mã nguồn (L0)**: chỉ thực hiện tra cứu và thu thập thông tin, việc sửa mã phải do Agent chính tự viết hoặc rà soát lại trước khi thực thi (xem mục 8).
- **Rà soát mã nguồn chỉ ở chế độ chỉ đọc**: `@code-review` chỉ xuất danh sách vấn đề theo cấp độ, **không mặc định viết lại phần triển khai**; nếu muốn sửa phải đi theo nhánh tái cấu trúc/sinh mã và xác nhận trước (xem mục 18).
- **25 tệp reference chuyên biệt không hỗ trợ gọi tường minh bằng `@`** (Laravel / Java / JS / execution-safety / delivery-assurance / error-ledger / style-alignment / architecture-decision / DDD / distributed-systems / root-cause-debugging / design-critique / dev-navigation / incident-review / threat-modeling / production-readiness / ai-coding-governance / code-readability-for-agents / llm-application-security / technical-strategy / tech-influence / engineering-metrics / design-audit / laravel-testing / java-testing): chỉ đóng vai trò tài liệu phối hợp theo lĩnh vực, kích hoạt bằng từ khóa là được (xem mục 7). Chỉ có 19 kỹ năng con cốt lõi hỗ trợ `@` (bao gồm `@project-knowledge-graph`).
- **Luồng nhanh có ngưỡng điều kiện**: chỉ kích hoạt khi rủi ro thấp, có thể hoàn tác cục bộ và mục tiêu rõ ràng; nếu liên quan đến ghi DB / phân quyền / cấu hình production thì phải thoát khỏi luồng nhanh, đưa ra phương án và lộ trình hoàn tác trước (xem mục 4).
- **hooks là rào chắn chứ không thay thế việc xác minh**: chỉ bảo vệ các mục mang tính máy móc, việc chạy thực tế và E2E vẫn phải do Agent xuất ra bằng chứng tường minh (xem mục 15).

> Không nhớ hết cả bảng cũng không sao: **"Viết mã / Tìm Bug / Viết tài liệu / Đánh giá chất lượng" đều làm được; còn hỏi nghiên cứu hay lập lịch, xác nhận trước khi đụng cấu hình production, và không để Agent tự ý ghi DB mù quáng — đó chính là ranh giới.**

## 1. Định tuyến và lựa chọn kỹ năng con

**Q1: Câu nói của tôi không khớp với bất kỳ từ khóa nào thì phải làm sao?**
A: Ưu tiên dùng `@<định danh tiếng Anh>` để chỉ định tường minh (xem SKILL.md Step 1.2), hoặc mô tả mục tiêu tác vụ thay vì dùng từ khóa ("thêm một API đăng nhập" → `api-design`). Nếu vẫn không khớp, hệ thống sẽ hỏi bạn theo quy tắc "xác nhận ý định với người dùng khi không thể xác định duy nhất".

**Q2: Sau khi chỉ định tường minh, nếu phát hiện tác vụ không nên dùng kỹ năng con đó thì hệ thống có tự động chuyển không?**
A: Không tự động chuyển đổi. Khi phát hiện xung đột mạnh, hệ thống sẽ xuất thông báo nhắc bạn xác nhận trước (xem SKILL.md Step 1.2 "Nhắc nhở không khớp giữa tác vụ và kỹ năng"); chỉ cần trả lời "thực thi theo chỉ định ban đầu" thì hệ thống sẽ chạy đúng theo lựa chọn của bạn và không hỏi thêm.

**Q3: Khi nhiều kỹ năng con khớp cùng lúc thì quyết định thế nào?**
A: Kết hợp định tuyến theo "Ma trận độ ưu tiên kỹ năng con" trong SKILL.md; nếu không thể kết hợp thì chọn kỹ năng có độ khớp cao nhất; nếu không thể xác định duy nhất thì hỏi lại bạn.

**Q4: Tác vụ trải rộng nhiều lĩnh vực (như CMS + cơ sở dữ liệu + frontend) thì xử lý thế nào?**
A: Tải theo thứ tự phối hợp trong "Bảng định tuyến lĩnh vực", thực thi tệp reference ưu tiên trước, sau đó tải các tệp reference phối hợp theo nhu cầu. Tối đa 3 tệp mỗi lần, vượt quá sẽ kích hoạt hoàn tác "định tuyến quá mức" (xem SKILL.md "Giới hạn bất thường trong luồng hội thoại").

## 2. Danh sách vùng cấm thực thi

Các cách làm dưới đây bị nghiêm cấm rõ ràng; vi phạm sẽ khiến kết quả bàn giao không hợp lệ hoặc bị cổng an toàn chặn lại:

| Vùng cấm | Lý do | Cách làm đúng | Nguồn quy tắc |
| ----------------------------------------- | ---------------------- | ------------------------------------------- | ------------------------------------- |
| Ghép chuỗi SQL trực tiếp | Nguy cơ SQL injection | Dùng PDO prepared statement / ràng buộc tham số | `mysql-database` |
| Dùng Shell ghi tệp tiếng Trung/UTF-8 | Hỏng bảng mã, lỗi font chữ | Dùng công cụ Edit / Write, hoặc đọc/ghi dạng nhị phân | Giao thức an toàn thao tác tệp không qua Git trong SKILL.md |
| Sửa đổi lan rộng xuyên module | Phá vỡ giao thức tải trễ ngữ cảnh | Mỗi lần chỉ sửa tệp mục tiêu hiện tại + các tệp tham chiếu trực tiếp | Giao thức tải trễ ngữ cảnh trong SKILL.md |
| Mã hóa cứng khóa bí mật/Token/mật khẩu | Bị cổng an toàn chặn | Đọc từ biến môi trường, không đưa khóa bí mật vào mã nguồn | Cổng an toàn SKILL.md / `cms-development` |
| Bỏ qua xác minh để bàn giao thẳng | Vi phạm điều kiện tiên quyết cứng tại Step 4 | Bắt buộc thu thập ít nhất một trong các bằng chứng: đầu ra lệnh/báo cáo kiểm thử/ảnh chụp màn hình/phản hồi API | Kết quả xác minh Step 4 trong SKILL.md |
| Thử lại khi lỗi thuộc nhóm bảo mật/dữ liệu | Mức cơ sở thử lại khi thất bại = 0 | Leo thang xử lý ngay lập tức, không thử lại | `delivery-assurance.md` "Mức cơ sở thử lại khi thất bại" |
| Tự đoán để điền quy tắc nghiệp vụ | Cấm thực hiện khi quy tắc nghiệp vụ chưa rõ | Mức độ làm rõ cao, yêu cầu người dùng cung cấp đầu vào | Phân cấp chiến lược làm rõ trong references/execution-safety.md |
| Thực thi ghi cơ sở dữ liệu qua luồng nhanh | Điều kiện thoát khỏi luồng nhanh | Chuyển sang chế độ "đề xuất phương án trước, thực thi sau" | "Phân ba nhóm ý định" + "Giới hạn bất thường trong luồng hội thoại" trong SKILL.md |
| Đưa sửa đổi xuyên module (≥2) / thay thế hàng loạt (>10 chỗ) vào luồng nhanh | Nhận định sai luồng nhanh | Thoát khỏi luồng nhanh ngay lập tức | Giới hạn bất thường trong luồng hội thoại trong SKILL.md |
| Sửa bài kiểm thử / nới lỏng assertion để kiểm thử vượt qua | Tài sản chấm điểm thuộc quyền sửa đổi môi trường | Dừng lại giải thích rủi ro, chờ cổng xác nhận của người dùng | `ai-coding-governance.md` |

**Đối chiếu thực tế (mỗi vùng cấm một tình huống thực)**

- **Ghép chuỗi SQL**: ❌ `mysql_query("SELECT * FROM user WHERE id=".$_GET['id'])` (truyền `1; DROP TABLE user` là lộ sạch dữ liệu bảng); ✅ PDO `WHERE id = ?` + `bindParam`.
- **Dùng Shell ghi tiếng Trung**: ❌ PowerShell `Set-Content -Value "中文配置" x.txt` mặc định dùng GBK / có BOM, đọc đa nền tảng sẽ thành ký tự lỗi; ✅ Dùng công cụ Edit/Write hoặc Python `open(f, encoding='utf-8')`.
- **Sửa lan rộng xuyên module**: ❌ Sửa một hàm tiện ích rồi tiện tay sửa luôn 8 chỗ gọi "trông giống giống"; ✅ Chỉ sửa tệp mục tiêu + tệp import trực tiếp, phần còn lại đưa vào `*_plan.md` chờ bạn xác nhận.
- **Mã hóa cứng khóa bí mật**: ❌ Viết `api_key = "sk-live-xxxx"` thẳng vào mã nguồn; ✅ `os.getenv("API_KEY")`.
- **Bỏ qua xác minh**: ❌ "Sửa xong rồi, chắc không sao đâu"; ✅ Ít nhất phải đính kèm một loại bằng chứng (đầu ra lệnh / báo cáo kiểm thử / ảnh chụp màn hình / phản hồi API).
- **Thử lại lỗi nhóm bảo mật**: ❌ API trừ tiền trả về 500 rồi tự động gửi lại lần nữa; ✅ Leo thang báo ngay cho bạn, tuyệt đối không tự động thử lại.
- **Tự đoán để bổ sung quy tắc**: ❌ Thấy trường dữ liệu trống liền đoán "mặc định đi qua kênh A" rồi viết cứng vào mã; ✅ Hỏi trước "kênh mặc định có phải là A không" rồi mới làm.
- **Ghi DB qua luồng nhanh**: ❌ "Tiện tay UPDATE bỏ dòng dữ liệu bẩn này luôn"; ✅ Xác minh bằng SELECT → đưa ra số dòng bị ảnh hưởng → chuẩn bị SQL hoàn tác → bạn xác nhận.
- **Thay thế hàng loạt qua luồng nhanh**: ❌ Thay thế 15 vị trí chuỗi cùng lúc ngay trong luồng nhanh; ✅ Thoát khỏi luồng nhanh, thực hiện theo "7 tuyến phòng thủ sửa đổi hàng loạt".

## 3. Xử lý khi xác minh thất bại

| Loại thất bại | Cách xử lý | Nguồn quy tắc |
| ---------------------- | ------------------------------------ | ------------------------------------------ |
| Bảo mật/dữ liệu | Leo thang ngay lập tức, không thử lại | `delivery-assurance.md` "Mức cơ sở thử lại khi thất bại" |
| Lint/cú pháp | Thử sửa nhiều lần | `delivery-assurance.md` "Mức cơ sở thử lại khi thất bại" |
| Thất bại xác minh | Mặc định leo thang sau 2 lần | `delivery-assurance.md` "Mức cơ sở thử lại khi thất bại" |
| Thất bại môi trường | Thử lại 1 lần rồi leo thang | `delivery-assurance.md` "Mức cơ sở thử lại khi thất bại" |
| Quy tắc nghiệp vụ chưa rõ | Yêu cầu người dùng cung cấp đầu vào ngay lập tức | `delivery-assurance.md` "Mức cơ sở thử lại khi thất bại" |
| Cùng một Bug không sửa được sau 2 vòng | Đánh dấu giới hạn đã biết, không lặp tiếp | `delivery-assurance.md` Số vòng và hội tụ → Ngắt mạch thất bại |
| 2 vòng liên tiếp chỉ tinh chỉnh P2 | Đề xuất kết thúc sớm | `delivery-assurance.md` Số vòng và hội tụ → Phát hiện lợi ích thấp |
| Số tệp reference được tải > 3 | Quay lại phân ba nhóm ý định, chỉ giữ lại lựa chọn ưu tiên | `execution-safety.md` Giới hạn bất thường luồng hội thoại → Định tuyến quá mức |
| Phát hiện xuyên module (≥2) trong luồng nhanh | Thoát khỏi luồng nhanh, xuất phương án và lộ trình xác minh | `execution-safety.md` Giới hạn bất thường luồng hội thoại → Nhận định sai luồng nhanh |
| Đầu ra chứa Token/mật khẩu/khóa bí mật | Quay lại cổng an toàn, cách ly đầu vào không đáng tin cậy | `execution-safety.md` Giới hạn bất thường luồng hội thoại → Cổng an toàn mất hiệu lực |

## 4. Xử lý ngoại lệ và độ ổn định

**Q: Khi phát sinh Bug, hệ thống sẽ báo cho tôi như thế nào?**
A: Bắt buộc phải nêu rõ "Chuyện gì đã xảy ra, nguyên nhân có thể, hướng khắc phục, phương pháp xác minh". Khi bằng chứng nguyên nhân gốc rễ chưa đủ, chỉ được nói "nguyên nhân có khả năng cao nhất" và "hành động cần xác minh", tuyệt đối không được viết suy đoán thành kết luận.

**Q: Không hiểu thông báo lỗi chuyên môn thì làm sao?**
A: Yêu cầu xuất phiên bản dễ hiểu cho người thường:

```text
Chuyện gì đã xảy ra: [Giải thích bằng một câu]
Nguyên nhân có thể: [1-3 nguyên nhân ứng viên, ghi chú đã xác nhận/chờ xác minh]
Hướng khắc phục: [Hành động nhỏ nhất tiếp theo]
Cần bạn cung cấp: [Thiếu gì ghi nấy, không có thì ghi "Không"]
```

**Q: Những thao tác nào bắt buộc phải xác nhận trước khi làm?**
A: Cấu hình production, ghi cơ sở dữ liệu, phân quyền, thông tin xác thực, quyền riêng tư, thao tác không thể hoàn tác, phát hành lên production, thay thế hàng loạt, xóa tệp, thao tác trừ tiền hoặc gửi tin nhắn — tất cả đều bắt buộc phải giải thích phạm vi ảnh hưởng cùng lộ trình xác minh/hoàn tác trước, rồi mới thực thi sau khi bạn xác nhận.

**Q: Mạng chập chờn có tự động thử lại không?**
A: Chỉ thử lại trong các kịch bản an toàn. Tải gói phụ thuộc, yêu cầu chỉ đọc, timeout tạm thời, lỗi 5xx từ xa tối đa 2 lần; thao tác ghi, trừ tiền, gửi email, phát hành, xóa, lỗi phân quyền, sai tham số, lỗi 4xx không tự động thử lại.

**Q: Trong những trường hợp nào hệ thống sẽ dừng lại hỏi tôi thay vì làm tiếp ngay?**
A: Có ba nhóm bắt buộc phải hỏi: ① Liên quan đến cấu hình production / ghi cơ sở dữ liệu / phân quyền / thông tin xác thực / quyền riêng tư / thao tác không thể hoàn tác → kích hoạt cổng an toàn, thoát khỏi luồng nhanh để đưa ra phương án và lộ trình xác minh trước; ② Quy tắc nghiệp vụ hoặc tiêu chí nghiệm thu chưa rõ → phân cấp theo chiến lược làm rõ, cấp độ cao sẽ hỏi các câu hỏi then chốt trước; ③ Mức độ tự chủ tự động hạ xuống một cấp khi xác minh thất bại, phạm vi mở rộng hoặc phát sinh rủi ro mới. Các tác vụ rủi ro thấp, có thể hoàn tác cục bộ và mục tiêu rõ ràng sẽ đi thẳng vào luồng nhanh, đồng thời nêu rõ giả định và bằng chứng trong phần bàn giao (xem "Phân ba nhóm ý định" trong SKILL.md và "Phân cấp chiến lược làm rõ" trong `references/execution-safety.md`).

## 5. Các phản mẫu và lỗi thường gặp

| Phản mẫu / Lỗi thường gặp | Biểu hiện điển hình | Cách làm đúng |
| ---------------------- | ------------------------------------------ | ------------------------------------------------------------------------ |
| Chỉ xem README mà không xem FAQ | Lần đầu chạy được, đến khi gặp lỗi lại không biết xử lý thế nào | Xem README để nắm điểm vào, tra FAQ để tránh lỗi và biết ranh giới |
| Tải quá nhiều tệp reference một lúc | Tài liệu càng xem càng rối, ranh giới tác vụ phình to | Mỗi tác vụ tối đa dùng 1 tệp ưu tiên + các tệp reference phối hợp cần thiết |
| Chưa xác minh đã báo hoàn thành | Không có bằng chứng từ lệnh chạy, bài kiểm thử, ảnh chụp màn hình hoặc phản hồi API | Xuất ra ít nhất một loại bằng chứng xác minh theo Step 4 |
| Biến tối ưu hóa thành luồng chính | Chức năng chính chưa được nghiệm thu đã bắt đầu đi dọn tên biến/chú thích | Mức độ hoàn thành luồng chính chỉ tính theo sản phẩm bàn giao cốt lõi của người dùng |
| Lỗi mạng cứ thử lại liên tục | Tải xuống/gọi API thất bại xong lặp vô hạn | Thử lại an toàn tối đa 2 lần, sau đó báo trạng thái bị chặn |
| Đưa thao tác ghi DB vào luồng nhanh | Chưa xác nhận số dòng ảnh hưởng và lộ trình hoàn tác | Đề xuất phương án trước rồi mới thực thi, khi cần thiết phải kiểm chứng bằng SELECT/EXPLAIN |
| Thông báo lỗi chỉ toàn thuật ngữ chuyên môn | Người dùng chỉ thấy stack trace và mã lỗi | Đồng thời cung cấp giải thích dễ hiểu cho người thường và hành động tiếp theo |
| Đổi máy tính chỉ dựa vào phiên IDE | Máy mới không biết lần trước làm đến đâu | Ghi vào `.ai-memory/handoff.md` và đồng bộ cùng mã nguồn |
| Sửa tệp cache để vá lỗi | Lần sau cache được tạo lại thì lỗi tái phát | Điều tra logic sinh dữ liệu ở thượng nguồn, không sửa trực tiếp vào cache |
| Dùng Shell để sửa tệp tiếng Trung | UTF-8/GBK bị hỏng dẫn đến lỗi font chữ | Dùng phương thức chỉnh sửa an toàn, tránh dùng `Set-Content` / `Out-File` |
| Tác vụ dài không lưu điểm kiểm tra | Sau khi nén hội thoại/tắt IDE thì mất toàn bộ tiến độ | Ghi `handoff.md` sau mỗi Wave / mỗi 5 tác vụ nguyên tử |
| Coi "đã trả về" là "đã hoàn thành" | Thất bại một phần nhưng báo xanh toàn bộ, giấu đi các mục chưa xác minh | Công khai đầy đủ 4 yếu tố của sản phẩm bàn giao đáng tin cậy |
| Tối ưu hiệu năng nhưng tuyên bố cải thiện không có baseline | Chỉ nói "nhanh hơn rồi" mà không có số liệu đối chiếu từ profiler/benchmark | Chạy baseline trước rồi mới chạy đối chiếu, định lượng chênh lệch trước và sau (`performance-benchmark`) |
| Yêu cầu rà soát mã nhưng lại sửa thẳng phần triển khai | Người dùng muốn review nhưng lại viết lại mã nguồn luôn | Rà soát tập trung vào phát hiện vấn đề, xác nhận xong mới sửa (quy tắc loại trừ lẫn nhau của `code-review`) |
| Giậm chân tại chỗ (lặp lại cùng một lỗi) | Lỗi cùng một gốc nhưng chỉ đổi tham số / đổi cách diễn đạt rồi thử lại | Đổi chiến lược **khác nhau về bản chất** theo 3 nhóm mô hình thất bại (`execution-safety.md`) |
| Sửa bài kiểm thử để kiểm thử vượt qua | Nới lỏng assertion, comment bỏ test case, sửa bộ chấm điểm | Tài sản kiểm thử thuộc quyền sửa đổi môi trường, dừng lại chờ cổng xác nhận của người dùng (`ai-coding-governance.md`) |

### Đối chiếu cụ thể (❌ Câu nói sai / ✅ Cách diễn đạt đúng)

| Tình huống | ❌ Cách nói sai | ✅ Cách nói đúng |
|---|---|---|
| Không làm được | "Cái này không làm được." | "Hiện tại chưa hỗ trợ X; có ba hướng: ① Dùng Y thay thế (chi phí …) ② Hạ cấp xuống Z (giới hạn …) ③ Bạn xác nhận A/B, tôi sẽ thực thi theo phương án được chọn." |
| Bắt tay vào làm ngay | "Tôi sửa thẳng luôn rồi." | "Chạy lại lệnh lỗi một lần để lấy bằng chứng đỏ (`…`) trước, rồi mới sửa một chỗ nhỏ nhất." |
| Bàn giao không có bằng chứng | "Đã sửa xong, chắc không có vấn đề gì." | "Trước khi sửa: `…` thất bại; Sau khi sửa: `8 passed` (đầu ra gốc); chỉ thay đổi đúng 1 tệp." |
| Áp đặt máy móc cho lĩnh vực chưa được bao phủ | "Mini program cũng làm được, cứ viết theo kiểu Web là xong." | "Lĩnh vực này chưa có tiêu chí đánh giá chuyên biệt, đã gắn nhãn `[DOMAIN-GAP]`; bạn muốn tôi thu thập bằng chứng để tạo tiêu chí trước, hay tiếp tục theo tiêu chí chung (có thể không đúng quy chuẩn)?" |
| Ngoài phạm vi | "Không hỗ trợ cái này." | "Việc này thuộc ngoài phạm vi (lý do …); đề xuất đi theo …; kỹ năng này có thể làm trước phần … này." |

## 6. Yêu cầu ngoài phạm vi

Kỹ năng này không bao phủ: nghiên cứu người dùng, lập lịch công số, điều phối container chuyên sâu, cấu hình IDE, quy trình theo dõi lỗi, quét bảo mật chuyên sâu. `technical-strategy` / `tech-influence` / `engineering-metrics` chỉ bao phủ ở tầng tiêu chí đánh giá, phương tiện truyền đạt và chuẩn đo lường (các quyết định và thúc đẩy cấp tổ chức không nằm trong phạm vi). Khi gặp các yêu cầu này chỉ giải thích ranh giới, không tuyên bố đã bao phủ, không dùng phương án chung chung để thay thế quy trình chuyên biệt.

**Không từ chối trơ trọi khi ngoài phạm vi**: trong cùng một phản hồi giải thích ranh giới, bắt buộc phải đưa ra lối đi tiếp — ① lộ trình thay thế (dùng công cụ nào / quy trình chuyên môn nào) hoặc ② phương án hạ cấp (phần kỹ năng này làm được + giới hạn rõ ràng); nghiêm cấm chỉ trả lời "Không hỗ trợ".

## 7. Gọi tường minh và định tuyến tự động

**Q: Gọi tường minh có ảnh hưởng đến nhận diện tự động, tệp reference phối hợp hay cổng an toàn không?**
A: Không. Đây là cơ chế **rẽ nhánh sớm**: chỉ khi đầu vào bắt đầu bằng `@<định danh tiếng Anh hợp lệ>` thì mới bỏ qua định tuyến từ khóa, nếu không sẽ đi hoàn toàn theo bảng định tuyến + ma trận độ ưu tiên + phân ba nhóm ý định (lỗi chính tả, email, @mention tự động quay về khớp từ khóa). Nó chỉ quyết định "dùng kỹ năng con nào", chứ không quyết định "thực thi thế nào" — phân ba nhóm ý định, cổng an toàn, chiến lược làm rõ, vòng lặp xác minh, tổng kết rút kinh nghiệm đều chạy bình thường, các tệp reference phối hợp vẫn được tải theo nhu cầu (ví dụ `@api-design` vẫn sẽ kéo theo `frontend-design`, `cms-development`). Khi có xung đột mạnh giữa tác vụ và kỹ năng, hệ thống nhắc tối đa 1 lần, sau khi xác nhận sẽ thực thi ngay (xem chi tiết tại "Giới hạn bất thường trong luồng hội thoại" trong SKILL.md).

**Q: Tại sao `@laravel-development` / `@java-development` không có tác dụng?**
A: 25 tệp reference chuyên biệt (như Laravel / Java / JS) chỉ đóng vai trò tài liệu phối hợp theo lĩnh vực được tải theo nhu cầu, **không đưa vào chỉ mục gọi tường minh `@` và cũng không tính vào 19 kỹ năng con**. Để sử dụng chúng, chỉ cần dùng **từ khóa** kích hoạt định tuyến lĩnh vực là hệ thống sẽ tự động bổ sung quy ước framework ("viết mã Laravel/Eloquent" → sinh mã + `laravel-development`; "viết mã Java/Spring Boot" → + `java-development`). Xem chi tiết tại "Ánh xạ reference chuyên biệt" trong `references/routing.md`.

**Q: Đồ thị tri thức dự án (`@project-knowledge-graph`) dùng như thế nào? Có tốn token không?**
A: **Không tốn LLM token nào** (đây là tính năng nâng cao, không dùng được ngay mà không cấu hình: phải điều chỉnh cho phù hợp môi trường của bạn và xây dựng đồ thị trước; nếu script hoặc Python không khả dụng thì hạ cấp xuống kiểm tra lại bằng grep). Việc xây dựng chạy qua `scripts/build_graph.py` bằng trích xuất tĩnh thuần regex (không dùng AST/tree-sitter; LSP chỉ dò tính khả dụng và ghi `meta.json.lsp_available`, không tham gia trích xuất), không đưa vào ngữ cảnh LLM; truy vấn chỉ trả về JSON đồ thị con (giới hạn cứng số nút `MAX_NODES=80`), không đọc lại mã nguồn.

- Xây dựng: `python scripts/build_graph.py --root {PROJECT_ROOT} --rebuild`
- Tra cứu bao đóng phụ thuộc (trước khi sửa đổi/tái cấu trúc xuyên module): `--query a.php,b.php,c.php --direction both --depth 3` (nhiều điểm vào phân tách bằng dấu phẩy sẽ tự động gộp đồ thị con)
- Tra cứu bên phụ thuộc thượng nguồn: `--query <tên_module> --direction up --depth 2`
- Đồ thị không tồn tại/bị xóa nhầm: tự động kích hoạt `[GRAPH-STALE]` để xây dựng lại tại chỗ, không bị sập; khi không khớp ký hiệu sẽ trả về đồ thị con rỗng
- Loại cạnh: `include` (bao gồm nhóm `require`) / `use` / `autoload` / `extends` / `template` / `tpimport` / `import` / `cssimport` / `asset` / `calls`. `require` đã được gộp vào `include`; `implements` là thuộc tính lớp, không phải cạnh độc lập. Xem mức độ tiết kiệm tại "Phụ lục A" trong README.

## 8. Giới hạn của Sub-agent

**Q: Sub-agent (như code-explorer) có thể giúp tôi sửa mã nguồn trực tiếp không?**
A: Không. Bất kể là loại Sub-agent nào, đều bị nghiêm cấm tuyệt đối việc ghi hoặc sửa tệp mã nguồn của dự án (ràng buộc cứng L0); việc viết mã/sửa mã phải do Agent chính tự viết hoặc thực thi sau khi được cấp quyền tường minh và rà soát lại ranh giới. Loại tra cứu thu thập chỉ trả về `tệp:số_dòng + nguyên_văn`, cấm suy luận tổng hợp; loại rà soát chỉ xuất danh sách vấn đề; Sub-agent không kế thừa các quy tắc sắt về phiên bản/môi trường, nên các kết luận do nó sinh ra bắt buộc phải được Agent chính rà soát lại. Trước khi ủy quyền, Agent chính phải đưa ra mục tiêu/ranh giới/tiêu chí nghiệm thu trước, nếu không sẽ kích hoạt mô hình thất bại "ủy quyền hiểu sai" và thu hồi tác vụ.

**Q: "Đề xuất khắc phục" do Sub-agent trả về có dùng thẳng được không?**
A: Không. Loại tra cứu chỉ đưa nguyên văn, loại rà soát đưa danh sách vấn đề; bất kỳ phương án chỉnh sửa nào được sinh ra đều phải qua Agent chính rà soát ranh giới và chạy xác minh rồi mới được áp dụng (tương ứng với cổng an toàn và lằn ranh đỏ số 6).

**Q: Trong trường hợp nào mới được ủy quyền cho Sub-agent?**
A: Agent chính hoàn thành phân tích yêu cầu và làm rõ ý định trước, xuất ra mục tiêu/ranh giới/tiêu chí nghiệm thu rồi mới ủy quyền các tác vụ con dạng thực thi (xem Bước 4 "Tóm tắt ủy quyền" trong `task-decomposition-and-execution.md`).
## IX. Thực thi tác vụ dài và đầu ra đáng tin cậy

**Q: Tác vụ dài có bị buộc dừng giữa chừng do "giới hạn số vòng" khiến toàn bộ công việc đã làm trước đó bị bỏ phí không?**
A: Không. "Số vòng tối đa an toàn = 6" chỉ ràng buộc vòng lặp hội tụ **trong một Wave đơn lẻ**, không cộng dồn qua các Wave. Tác vụ lớn được thực hiện bằng cách tách Wave + làm tiếp liên phiên qua `handoff.md`; đầu ra của các Wave đã hoàn thành (tệp đã thay đổi + bằng chứng xác minh) được giữ nguyên, không bị rollback về 0. Khi chạm giới hạn, hệ thống sẽ xuất danh sách hạng mục chưa hoàn thành của Wave đó và bàn giao để làm tiếp.

**Q: Nếu tác vụ dài đang chạy dở mà hội thoại bị nén hoặc tôi đóng IDE, tiến độ có bị mất không?**
A: Không mất. Mỗi khi hoàn thành một Wave hoặc tích lũy đủ 5 tác vụ nguyên tử, hệ thống sẽ ghi checkpoint 5 trường vào `.ai-memory/handoff.md`: "Hạng mục đã hoàn thành (kèm bằng chứng xác minh) + Tệp liên quan + Hạng mục chưa hoàn thành + Điểm nghẽn + Căn chỉnh mục tiêu"; khi làm tiếp tần suất cao ở cấp Wave có thể dùng bản rút gọn 4 trường (lược bỏ phần căn chỉnh mục tiêu). Khi chuyển phiên/đổi máy thì dùng bản đầy đủ 9 trường. Phiên mới hoặc máy mới chỉ cần đọc tệp này là có thể làm tiếp không mất dữ liệu, không chạy lại phần đã xác minh (xem `SKILL.md` → Độ tin cậy thực thi tác vụ dài và `project-memory-management.md`).

**Q: Nếu một số batch của tác vụ dài bị lỗi, liệu hệ thống có báo là "hoàn thành toàn bộ" không?**
A: Không. Sản phẩm bàn giao đáng tin cậy bắt buộc phải có 4 yếu tố: ① Danh sách đã hoàn thành (mỗi mục đều có bằng chứng xác minh) ② Hạng mục chưa xác minh/hạn chế đã biết (liệt kê tường minh, cấm che giấu) ③ Chi tiết lỗi một phần (những batch nào thành công/thất bại, có thể `resume` hay không, nguyên nhân lỗi) ④ Bước tiếp theo (hành động làm tiếp). "Đã trả về kết quả" không đồng nghĩa với "đã xác minh hoàn thành"; phần xác minh không được khai báo sẽ bị coi là chưa hoàn thành.

**Q: Giao diện tác vụ dài được thiết kế (`Init-Step-Poll`) và tác vụ dài do chính Agent chạy có phải là một việc không?**
A: Không, đó là hai lớp khác nhau. Cái trước là tác vụ dài chạy nền **trong sản phẩm của bạn** (nhập/xuất hàng loạt/tạo trang tĩnh) bắt buộc áp dụng kiến trúc chống treo `Init → Step → Poll` (định nghĩa chuẩn và bảng bằng chứng "Xác minh tác vụ dài" xem Bước 6 trong `software-project.md`); cái sau là quá trình thực thi chuỗi dài của **chính Agent**, bắt buộc phải ghi checkpoint và công bố rõ các hạng mục chưa xác minh. Đối tượng ràng buộc khác nhau (phía sản phẩm xem thêm Bước 6 trong `cms-development.md`, `api-design.md`, `task-decomposition-and-execution.md`).

**Q: Tác vụ dài thế nào mới được tính là "nghiệm thu đạt"?**
A: Ngoài tiêu chuẩn nghiệm thu chung (xem `SKILL.md` Step 5), còn phải đáp ứng chiều "Tác vụ dài đáng tin cậy": có checkpoint của tệp `handoff`/trạng thái; bàn giao có kèm hạng mục chưa xác minh cùng chi tiết lỗi một phần và không che giấu; các cơ chế tầng hệ thống được thiết kế gồm `Init`/`Step`/`Poll`/`Cancel`/thử lại khi lỗi/phát hiện tác vụ zombie đều có bằng chứng xác minh riêng (xem Bước 6 trong `software-project.md`).

**Q: Tác vụ dài cần "tự động thực thi + tự động kiểm thử", tại sao vẫn phải mở quyền runtime?**
A: Để các hook thu thập (như `capture_learning.py`) và vòng khép kín của tác vụ dài tự chủ chạy thông suốt chuỗi "Thực thi lệnh → Chạy kiểm thử (`php -l` / `phpunit` / `node --check`) → Ghi nhận kết quả", hệ thống phụ thuộc vào **quyền thực thi không cần xác nhận** mà runtime cấp cho `Bash` / `execute_command`. Mặc định hệ thống yêu cầu xác nhận đối với các thao tác nguy hiểm (xóa tệp, ghi vào thư mục được bảo vệ, cấu hình production); nếu chưa mở quyền thì mỗi bước đều bật hộp thoại xác nhận gây nghẽn. Cần mở ở hai lớp: ① Phía skill đã khai báo `allowed-tools` trong `SKILL.md`; ② Phía runtime phải cho phép `auto-approve` các công cụ này. Khi chưa mở quyền, hệ thống phải hạ cấp sang chế độ "yêu cầu xác nhận ở từng bước".

## X. Cơ sở dữ liệu và an toàn migration

**Q: Trước khi viết SQL / thực hiện migration cơ sở dữ liệu cần lưu ý gì?**
A: Tuân thủ `mysql-database`: ① Mọi đầu vào từ bên ngoài phải bind tham số (cấm nối chuỗi trực tiếp `$id`/`$kw`, dùng `?` / `IN(?,?,?)` / ánh xạ whitelist cho `ORDER BY` / ép kiểu `int` cho `LIMIT`); ② Mọi lệnh `UPDATE`/`DELETE` bắt buộc phải có `WHERE` và phải `SELECT` trước để xác minh số dòng bị ảnh hưởng; ③ Tạo bảng thống nhất dùng `utf8mb4`, `InnoDB`, khóa chính `BIGINT UNSIGNED`, trường tiền tệ dùng `DECIMAL` cấm dùng `float`; ④ Index phải tương ứng với đường dẫn truy vấn cụ thể và dùng `EXPLAIN` xác minh `key`/`type`/`rows`/`Extra`, cấm thêm index vô cớ; ⑤ DDL/sửa dữ liệu bắt buộc phải đưa ra phương án sao lưu + câu lệnh SQL thực thi + ước tính số dòng ảnh hưởng + SQL rollback + khung giờ thực thi, `ALTER` bảng lớn phải dùng online DDL.

**Q: Chẩn đoán truy vấn chậm như thế nào, có thể gắn thẳng cache ngay không?**
A: Thu thập bằng chứng trước rồi mới tối ưu: SQL gốc + mẫu tham số + số dòng của bảng + `EXPLAIN` + các index liên quan. Xem `type` (cảnh giác với `ALL`/`index`), `rows` (lớn hơn nhiều so với số dòng trả về), `key` (không trúng index kỳ vọng), `Extra` (`Using filesort`/`temporary`). Thứ tự tối ưu: sửa điều kiện truy vấn → tinh chỉnh index → sửa phân trang/thống kê → tách bảng/dùng cache; **không được gắn cache trước để che giấu vấn đề của SQL**.

**Q: Tại sao nhập/xuất/sửa dữ liệu hàng loạt lớn phải dùng `Init-Step-Poll`?**
A: Khi số dòng bị ảnh hưởng trong một transaction vượt quá 10000 bắt buộc phải chia lô; các tác vụ hàng loạt lớn phải áp dụng kiến trúc lũy tiến chống treo `Init → Step → Poll` (`Init` khởi tạo, `Step` xử lý theo lô, `Poll` kiểm tra tiến độ, hỗ trợ `Cancel`/thử lại khi lỗi/phát hiện tác vụ zombie), nhằm tránh transaction dài gây khóa bảng, tràn bộ nhớ hoặc timeout ở frontend (xem `api-design` và Bước 6 trong `mysql-database`).

## XI. Lĩnh vực chuyên biệt và ranh giới framework

**Q: Khi phát triển mở rộng CMS (EmpireCMS/WordPress/PHP8) cần lưu ý gì?**
A: Tuân thủ `cms-development`: xác nhận loại CMS trước rồi mới sinh mã đặc thù cho framework (cấm sinh mã khi chưa xác nhận); tương thích PHP8 (dấu nháy của key mảng, short tag, `each`/`create_function`, độ ưu tiên của `??`, guard kiểm tra `fetch1` trả về `false`); giữ vững lằn ranh đỏ bảo mật (SQL injection/XSS/CSRF/upload/deserialization/path traversal/`eval`/`Include`); plugin đi theo extension point chính thức, không hardcode đường dẫn trang quản trị; tác vụ cơ sở dữ liệu liên kết với tiền tố bảng và tầng truy cập dữ liệu chính thức trong `mysql-database`.

**Q: Dự án của tôi là Laravel/Java, có thể gọi tường minh bằng `@laravel-development` không?**
A: Không thể. Laravel/Java (cùng `laravel-testing`) thuộc nhóm "ánh xạ reference chuyên biệt", chỉ đóng vai trò tài liệu phối hợp theo lĩnh vực, không đưa vào chỉ mục `@` và không tính vào 19 sub-skill (xem mục VII). Chỉ cần kích hoạt bằng từ khóa; tuy nhiên **khi chưa xác nhận là dự án Laravel/Java, không được áp dụng các quy tắc này vào các dự án phi framework như CMS**.

## XII. Khôi phục phiên mới và bộ nhớ dự án

**Q: Phiên mới hoặc khi đổi máy tính thì làm tiếp phần lần trước như thế nào?**
A: Trước khi phản hồi lần đầu ở phiên mới, hệ thống thực thi Step 1.1 "Khôi phục bộ nhớ lịch sử": dò tìm `{PROJECT_ROOT}/.ai-memory/`, nạp theo chiến lược 3 tầng (`Metadata` → `Body` → `References`, ngân sách token ≈ 1000); khi bạn nói "tiếp tục/bước tiếp theo", hệ thống nạp mục tiêu chính lần trước, vị trí thực thi và trạng thái điểm nghẽn trước khi bắt tay vào làm, không chạy lại phần đã xác minh. Khi làm tiếp tác vụ dài thì đọc `.ai-memory/handoff.md` (xem mục IX). Khi không có bộ nhớ lịch sử thì đi thẳng vào nhận diện ý định như bình thường, không gây chặn.

**Q: Bộ nhớ dự án được lưu ở đâu, có làm bẩn kho mã nguồn không?**
A: Chỉ ghi vào `.ai-memory/` (tóm tắt phiên, bản ghi quyết định, quy chuẩn thu thập được, danh sách vấn đề đã biết), lịch sử nghiệp vụ ghi vào `project_memory.md`; **không ghi vào kho mã nguồn, không làm bẩn hệ thống quản lý phiên bản**. Việc khôi phục liên phiên, khả năng hoàn tác quyết định và tái sử dụng quy chuẩn đều dựa vào thư mục này.

**Q: `daily.md` và `session_memory` khác nhau ở điểm nào? Cơ chế ghi ngay sau khi viết được kích hoạt khi nào?**
A: `daily.md` là nhật ký thao tác từng dòng trong ngày (`append-only`, cấp độ thao tác); `session_memory` là bản tổng kết đầy đủ sau khi kết thúc phiên (cấp độ phiên), cả hai bổ trợ cho nhau. Cơ chế ghi ngay sau khi viết tự động kích hoạt không cần hỏi xác nhận sau khi hoàn thành 7 loại thao tác thực chất: sửa bug, hiện thực tính năng/sinh mã, rà soát mã/tái cấu trúc, chốt lựa chọn công nghệ, thay đổi cấu hình/migration cơ sở dữ liệu, tạo tài liệu/đúc kết quy chuẩn, phát hiện mới về quy ước dự án/sở thích người dùng. Tra cứu thông tin thuần túy, kiểm tra chỉ đọc, kiểm thử tạm thời sẽ không kích hoạt (chi tiết xem `SKILL.md` Step 0).

**Q: Nhật ký cũ được dọn dẹp như thế nào?**
A: Các thư mục nhật ký `{YYYYMMDD}/` quá 30 ngày sẽ được chưng cất ở bước tổng kết Step 6: các quyết định then chốt/mẫu bug/quy ước dự án được tinh lọc đưa vào `project_memory.md`, phần nhật ký thuần túy bị loại bỏ, sau đó xóa thư mục ngày đó. Nếu `daily.md` trong ngày vượt quá 8000 ký tự sẽ nhắc rút gọn, vượt quá 12000 ký tự sẽ bắt buộc chưng cất (chi tiết xem `project-memory-management`).

## XIII. Tác vụ tài liệu và quy chuẩn (`doc-generation`)

**Q: Khi tôi yêu cầu viết tài liệu API / README / sổ tay triển khai, có phải chỉ viết xong là được không?**
A: Không. Tài liệu, chú thích và quy chuẩn thuộc phạm trù "phần mở rộng khả năng đọc hiểu của mã nguồn", **không được thay thế cho việc xác minh mã nguồn**. Trước khi viết tài liệu phải xác nhận mã nguồn tương ứng đã được hiện thực và chạy thông (tối thiểu `lint` + tự kiểm thử luồng chính); chữ ký giao diện, tham số và giá trị trả về trong tài liệu phải nhất quán với mã nguồn thực tế, cấm viết bù tài liệu dựa trên suy đoán. Khi phát hành phải kèm phương án rollback và các bước vận hành.

**Q: Viết Spec trước rồi mới viết code, bản thân Spec có cần xác minh không?**
A: Có. Phát triển theo Spec đi theo `spec-driven-development` (Ý định → Ca biên → `Requirements` → `Design` → `Tasks`), trước khi viết code bắt buộc phải qua "Bước 6: Xác minh Spec trước khi lập trình": đối chiếu từng `Requirements`/`Scenario` với mã nguồn/giao diện thực tế theo vết (`trace`), xác nhận có thể hiện thực và không mơ hồ mới được bước vào lập trình.

**Q: Lựa chọn công nghệ (nên dùng framework/thư viện nào) có thể chốt thẳng luôn không?**
A: Không thể. Bắt buộc đi theo `tech-selection`: liệt kê các phương án ứng viên và các chiều ra quyết định (đội ngũ/hệ sinh thái/bảo trì dài hạn/chi phí chuyển đổi), đưa ra khuyến nghị có thể hoàn tác kèm giải thích các giả định thay vì kết luận theo cảm tính; kết luận được ghi vào `Decision Record` trong bộ nhớ dự án để tiện rollback.

## XIV. Chuyên đề JavaScript / Node.js (`javascript-development`)

**Q: Dự án JS/Node.js có thể gọi tường minh bằng `@javascript-development` không?**
A: Không thể. Nó cùng với Laravel và Java thuộc nhóm "ánh xạ reference chuyên biệt", chỉ đóng vai trò tài liệu phối hợp theo lĩnh vực và được nạp theo nhu cầu, không đưa vào chỉ mục `@` và không tính vào 19 sub-skill (xem mục VII). Tự động nạp khi khớp các từ khóa như JavaScript/Node.js/ES6/kiểm tra mã JS/quy chuẩn phong cách JS/JS nhúng trong PHP.

**Q: Kiểm tra chất lượng mã của dự án JS như thế nào?**
A: Đi theo 4 bước của "Quy trình kiểm tra chất lượng mã" trong `javascript-development`: ① Xác nhận runtime Node.js (cần >= 15, khuyến nghị 18+) → ② Kiểm tra cú pháp bằng `node --check` (trình phân tích tích hợp sẵn, không thực thi mã) → ③ Sửa ký tự full-width (ESLint `--fix` hoặc thay thế thủ công theo bảng ánh xạ) → ④ Xác minh khả năng thực thi bằng `node -e`. Sau đó có thể dùng `code-review` để nạp 47 quy tắc phong cách JS của nó (độ ưu tiên `CRITICAL > HIGH > MEDIUM > LOW`) nhằm rà soát tĩnh; các ràng buộc cốt lõi: ưu tiên `const`, ưu tiên ES module, ưu tiên `class`, so sánh bằng nghiêm ngặt, dấu chấm phẩy tường minh, không sửa prototype dựng sẵn, không dùng `eval`.

⚠️ Nếu JS được viết **nhúng trực tiếp trong tệp PHP** (trộn lẫn `<?php ?>` với HTML, `onclick="..."`, `window.open`), lệnh `php -l` hoàn toàn không nhận biết được JS, bắt buộc phải đi thêm 3 bước kiểm tra bắt buộc của "CMS / JS nhúng trong PHP": khớp cặp dấu nháy của thuộc tính sự kiện HTML, chuỗi `features` của `window.open` kết thúc không rỗng, và sau khi cải tạo hàng loạt phải kiểm tra từng mục trên toàn kho bằng Node.

**Q: Khi mã JS có ký tự full-width / dấu câu tiếng Trung thì sửa như thế nào?**
A: Đi theo bước 3 nêu trên: tự động sửa bằng ESLint `--fix`, hoặc thay thế thủ công (`，` → `,`, `。` → `;`, `！` → `!`, `？` → `?`, `：` → `:`, `「`/`」` → `"`, `（`/`）` → `(`/`)`). Lỗi này thường phát sinh do nội dung nguồn chứa dấu câu tiếng Trung hoặc bất thường mã hóa khi sao chép dán; sau khi sửa bắt buộc phải chạy lại `node --check` để xác minh cú pháp.

## XV. Hooks tự động bảo vệ (tùy chọn, nâng cao, cần tùy biến)

> **Không dùng ngay được khi mở hộp**: phải tùy biến theo runtime của chính bạn mới có hiệu lực. Tổng cộng gồm 28 rào chắn tùy chọn (bao gồm tự kiểm tra cú pháp Java/Python, quét bảo mật Java và chặn rò rỉ dữ liệu ra ngoài); hooks **không thể thay thế xác minh của Agent** (tính đúng đắn động/nghiệp vụ vẫn bắt buộc phải có bằng chứng tường minh).

**Q: Các hooks đi kèm skill là gì và bật lên như thế nào?**
A: Skill này khai báo trong `hooks.json` một bộ hook bảo vệ **mẫu dùng chung** (**tổng cộng 28 hook**: `PreToolUse` 9 + `PostToolUse` 18 + `PreCompact` 1), bao phủ 3 thời điểm trước khi ghi/sau khi ghi/trước khi nén, dùng chung cho toàn bộ các sub-skill và chuyên đề JS. Có hai cách kích hoạt: **① Khởi tạo một chạm (khuyến nghị)** — chạy thử bằng `python scripts/init_deploy.py`, sau khi xác nhận thì thêm `--apply` để áp dụng thực tế (tự động dò môi trường và gộp ghi vào cấu hình runtime); **② Tích hợp thủ công** — gắn `hooks.json` vào runtime, đồng thời thiết lập hai biến môi trường `PYTHON_BIN` (đường dẫn trình thông dịch) và `HOOKS_DIR` (thư mục chứa script hook), chuỗi lệnh `{{PYTHON_BIN}} "{{HOOKS_DIR}}/xxx.py"` sẽ được runtime thay thế. Trình tự thực hiện theo Step 0–3 trong mục "Triển khai khởi tạo một chạm" của README (chạy thử → áp dụng thực tế → xác minh), làm xong đối chiếu lại "Danh sách tự kiểm tra tích hợp"; cấu trúc nội bộ và ma trận năng lực xem mục "Hooks tự động bảo vệ" trong cùng chương.

**Q: Các hook bảo vệ cụ thể thực hiện những kiểm tra nào?**
A: Chia làm ba nhóm:

- **`PreToolUse` (trước khi ghi, 9 hook)**: `backup_on_write` (tự động tạo `.bak` trước khi ghi/sửa mã nguồn đã tồn tại, giữ lại 10 phiên bản gần nhất), `guard_dirs` (từ chối ghi vào thư mục được bảo vệ), `plan_guard` (trước khi sửa đổi thư mục lõi bắt buộc phải có `*_plan.md` đang tiến hành), `precheck_on_write` (kiểm tra tổng hợp trước khi ghi: cú pháp PHP / tàn dư gỡ lỗi / tổ hợp hàm nguy hiểm với đầu vào người dùng / tương thích PHP8 / `SELECT *` / thông tin xác thực hardcode / BOM / SQL injection / XSS phản xạ, khớp là từ chối ghi và trả về lý do), `egress_scan` (tổ hợp lời gọi gửi ra ngoài + nguồn dữ liệu nhạy cảm, từ chối ghi), `plan_quality_guard` (bảo vệ chất lượng kế hoạch: khi ghi `Plan/*_plan.md` sẽ kiểm tra đủ 3 mục `## 目标` / `## 步骤` / `## 验证方式` **và nội dung đạt chuẩn**; khi `## 状态` ghi `"已完成"` (đã hoàn thành) thì các bước không được còn mục chưa tích chọn và phương thức xác minh phải có dấu vết đo kiểm thực tế; một dòng độc lập `hook-allow` có thể cho qua), `cmd_hygiene_guard` (chặn các cách viết lệnh chắc chắn lỗi hoặc làm bẩn đầu ra: payload Python nội tuyến có ký tự xuống dòng/gạch chéo ngược, hoặc lệnh có chứa `py_compile`), `err_entry_guard` (chặn cứng phía ghi sổ mẫu lỗi: kiểm tra 5 khóa front-matter của từng mục ERR + `year_month`/tập giá trị liệt kê `type`/miền giá trị `category` + chú thích ngoặc cho loại dự phòng/định dạng ngày nội dòng không phải placeholder/từ khóa kích hoạt là từ nguyên văn/trùng chiếm số hiệu, vi phạm là `exit 2`; cấm sửa tay tệp chỉ mục), `success_entry_guard` (chặn cứng phía ghi sổ mẫu thành công: kiểm tra 5 khóa front-matter của từng mục SUC/3 giá trị `type`/nội dung chính bắt buộc chứa `Revisit if`/tập giá trị liệt kê `utility`/trùng chiếm số hiệu; cấm sửa tay tệp chỉ mục).
- **`PostToolUse` (sau khi ghi, 18 hook)**: `lint_on_write` (tự kiểm tra cú pháp PHP/Java/Python), `php8_compat`, `java_compat`, `security_scan`, `secret_scan`, `utf8_check`, `debug_residue`, `select_star`, `dep_scan`, `sql_injection_check`, `cms_risk_check` (37 quy tắc / 17 hệ sinh thái), `capture_learning` (thu thập tín hiệu lỗi và nhắc ghi vào sổ lỗi, không chặn luồng, không tự động ghi tệp; mẫu câu sửa lỗi cần gắn thêm `--mode correction` ở `UserPromptSubmit`, xem `scripts/hooks.capture-draft.json`, mặc định chưa bật), `errors_recall_guard` (nhắc nhở gợi nhớ vết xe đổ + **tự động ghi nhận lượt trúng**: tăng và làm mới `hit_count`/`last_hit_at` trong front-matter của từng mục, nếu chỉ trúng từ ngắn chung chung thì ghi `low_quality_hit_count`, ghi sổ thất bại sẽ lưu vết theo số hiệu mục), `errors_dup_guard` (kiểm tra trùng lặp vết xe đổ), `graph_impact` (đính kèm tóm tắt phụ thuộc 2 bước nhảy phía thượng nguồn sau khi viết mã, thiếu bộ ba tệp đồ thị sẽ im lặng bỏ qua và không kích hoạt dựng lại), `memory_prune` (lưu trữ nhật ký quá hạn, chỉ di chuyển chứ không xóa), `step_ref_guard` (chạy kiểm tra nhất quán số thứ tự bước sau khi sửa tài liệu skill; chỉ hiển thị phản hồi khi có tham chiếu treo hoặc bản thân trình kiểm tra gặp lỗi), `measure_advisor` (gợi ý chuẩn hóa phép đo: `Get-Content` chưa chỉ định mã hóa + đếm, `-Filter` mơ hồ + đếm, Python `open(`+`len(` thiếu `encoding=`, chỉ nhắc nhở chứ không chặn).
- **Cơ giới hóa sổ thuận-nghịch (một nguồn tiêu chí dùng chung)**: `hooks/ledger_common.py` (phân giải gốc bộ nhớ/hợp nhất số hiệu/phân tích chỉ mục/tiêu chí từ khóa kích hoạt/phân tích ngày tháng/kiểm chứng trích dẫn/phân tích miền giá trị, dùng chung cho hooks và scripts; nguồn chân lý miền giá trị = bảng §2.6/§3.2 trong `references/error-ledger.md`, phân tích trực tiếp trong cây skill, sau khi triển khai hook thì ghi đè qua `ERR_CATEGORY_RULES` hoặc hạ cấp lưu vết — **cấm đặt thêm tệp cấu hình miền giá trị riêng khi triển khai**, hai nguồn chân lý chắc chắn sẽ lệch nhau); các script (`scripts/`, chạy thủ công): `err_next_id.py` (lấy số tiếp theo, chỉ mục ∪ đĩa), `err_index_gen.py`/`success_index_gen.py` (sinh chỉ mục hai sổ, 3 cột + khu vực đang hoạt động/đã lưu trữ), `err_id_dup_check.py` (kiểm tra tính duy nhất của số hiệu + lực lượng + đường dẫn + trùng lặp nội dung), `err_fields_check.py`/`success_fields_check.py` (kiểm tra trường dữ liệu tồn đọng của hai sổ, mã thoát đồng nhất với verdict).
- **`PreCompact` (trước khi nén, 1 hook)**: `handoff_snapshot` (tạo ảnh chụp checkpoint trước khi nén/bàn giao, bảo đảm tác vụ dài có thể khôi phục).

**Q: Bộ hook này mạnh ở điểm nào?**
A: Xét theo từng chiều năng lực (điểm trọng tâm thiết kế và căn cứ số dòng từng mục xem mục "Hooks tự động bảo vệ" trong README):

| Chiều năng lực | Quy mô bao phủ |
| - | - |
| Chặn trước khi ghi | 4 loại kiểm tra, khớp là `exit 2` từ chối ghi và **trả lý do về cho Agent** (stdout của `PostToolUse` không được trả về, nên toàn bộ các kiểm tra "phải biết trước khi ghi" đều nằm ở đây) |
| Mạng lưới rollback | Tự động tạo `.bak` trước khi sửa, giữ lại **10** phiên bản gần nhất, nội dung giống nhau thì bỏ qua, tệp mới không sao lưu |
| Bảo vệ ranh giới | Từ chối ghi vào 4 thư mục được bảo vệ; trước khi sửa đổi thư mục lõi bắt buộc phải có `*_plan.md` đang tiến hành |
| Cú pháp · Tương thích | Tự kiểm tra cú pháp 3 ngôn ngữ; 3 loại cho PHP 8.x; 10 tính năng theo phiên bản Java (xác định theo phiên bản mục tiêu) |
| Bảo mật | 5 quy tắc PHP + 7 quy tắc Java; SQL injection 7 mẫu × 14 phần mở rộng × 5 ngôn ngữ; CMS/framework 37 quy tắc × 17 hệ sinh thái; khử nhạy cảm 2 loại |
| Chất lượng · Vệ sinh mã | Tàn dư gỡ lỗi 4 họ ngôn ngữ; `SELECT *` trần; tính hợp lệ UTF-8 |
| Phụ thuộc | Thay đổi phụ thuộc ở 7 hệ sinh thái sẽ nhắc lệnh `audit` tương ứng |
| Vòng khép kín học hỏi | Thu thập → gợi nhớ hai sổ (`ERR` / `SUC` mỗi sổ ngân sách 3 mục) → đề xuất thăng cấp theo tái phát ở sổ nghịch và theo tái sử dụng ở sổ thuận (không chặn luồng) |
| Đồ thị · Bộ nhớ | Đính kèm tóm tắt 2 bước nhảy phía thượng nguồn sau khi ghi; ảnh chụp trước khi nén; lưu trữ nhật ký quá hạn; kiểm tra nhất quán số thứ tự bước |

**Q: Các hooks có chặn nhầm tôi không? Nếu bị chặn nhầm thì xử lý thế nào?**
A: Thiết kế lấy nguyên tắc **không chặn nhầm** làm ưu tiên hàng đầu với 6 lớp giảm nhiễu: ① Mẫu tổ hợp (hạng mục bảo mật yêu cầu "hàm nguy hiểm **và** nguồn đầu vào người dùng" cùng xuất hiện); ② Bỏ qua cùng dòng nếu có hàm an toàn (13 hàm như `htmlspecialchars` / `intval` / `esc_html`); ③ Java chỉ nhận lỗi cú pháp trong whitelist (các lỗi dạng thiếu dependency đều bỏ qua); ④ Sao lưu lũy đẳng (nếu `.bak` giống nội dung hiện tại thì bỏ qua); ⑤ Cho qua khi lỗi hệ thống (mọi ngoại lệ / thiếu dependency / trình thông dịch không khả dụng đều trả về `exit 0`); ⑥ Van thoát hiểm (nội dung chứa `hook-allow` sẽ được miễn trừ chặn trước khi ghi).

Nếu bị chặn thật: lý do từ chối sẽ được **trả về kèm theo vị trí**, chỉ cần sửa theo lý do đó; nếu xác nhận là báo nhầm, hãy gỡ hook đó khỏi cấu hình runtime hoặc xóa tệp `.py` tương ứng.

**Q: Các hooks có thay thế được việc tự xác minh của Agent không?**
A: Không thể. Hooks là **rào chắn bắt buộc**, chỉ bọc lót các hạng mục mang tính cơ học; tính đúng đắn động/nghiệp vụ (chạy thực tế, đầu-cuối) vẫn bắt buộc Agent phải tạo ra chuỗi bằng chứng tường minh. Bị chặn đồng nghĩa tuyến phòng thủ đó chưa đạt, cấm vượt rào; khi runtime không tích hợp hooks thì phải quay về thực thi thủ công theo nội dung quy trình.

**Q: Đường dẫn script báo "không tìm thấy tệp" thì làm thế nào?**
A: Trước tiên hãy xác nhận thư mục mà `HOOKS_DIR` trỏ tới thực sự có tệp `.py` tương ứng (đi kèm skill nằm trong `dev-expert/hooks/`, hoặc bản bạn sao chép vào dự án tại `.codebuddy/hooks/`). Mặc định `hooks.json` dùng placeholder, nếu chưa thiết lập `HOOKS_DIR` hoặc trỏ sai thư mục đều sẽ không tìm thấy script — đây không phải lỗi của skill mà do chưa cấu hình biến triển khai. Khi runtime không hỗ trợ thay thế placeholder, hãy dùng `python hooks/install_hooks.py` để sinh `hooks.installed.json` rồi mới tích hợp (chi tiết xem mục "Triển khai khởi tạo một chạm" trong README).

**Q: Không muốn dùng hooks nữa thì vô hiệu hóa / gỡ bỏ thế nào?**
A: ① Phía runtime: chỉ cần gỡ bỏ tham chiếu tới `hooks.json` / `hooks.installed.json` trong cấu hình hooks của IDE, giữ nguyên script để lần sau muốn dùng có thể gắn lại; ② Phía script: xóa hoặc di chuyển tệp `.py` tương ứng trong `HOOKS_DIR` (chỉ muốn tắt một mục thì xóa đúng một tệp đó). Hooks là **phần tăng cường tùy chọn**, không gắn cũng không ảnh hưởng việc chạy các sub-skill, chỉ là thiếu đi rào chắn cơ học; sau khi tắt phải tự bổ sung xác minh bằng `php -l`, rà soát thủ công hoặc các biện pháp khác. Cài lại: chạy lại trình cài đặt hoặc gắn lại cấu hình vào runtime.

**Q: Tôi chưa cài Python (hoặc bị báo `'python' không phải là lệnh nội bộ hoặc bên ngoài`) thì sao?**
A: Skill sẽ **kiểm tra trước** rồi mới làm: dò thực thi thực tế theo thứ tự `py -3` → `python` → `python3` (`-c "import sys;print(sys.executable)"` để nhận diện alias giả của Windows Store), tìm thấy sẽ chọn làm `PYTHON_BIN` (yêu cầu ≥ 3.8). **Khi không tìm thấy sẽ thông báo cho bạn trước, sau khi bạn đồng ý mới cài đặt theo từng nền tảng** (không cài âm thầm): Windows `winget install -e --id Python.Python.3.12 --scope user` / macOS `brew install python@3.12` / Debian·Ubuntu `sudo apt-get install -y python3` / RHEL·Fedora `sudo dnf install -y python3` / Alpine `sudo apk add python3`; cài xong sẽ tự động kiểm tra lại. Nếu cài đặt thất bại hoặc bạn không muốn cài → bỏ qua việc triển khai hooks và đồ thị, **phần lõi của skill không bị ảnh hưởng**; bạn cũng có thể tự cài Python 3.8+ rồi chạy lại `python scripts/init_deploy.py`.

**Q: `--apply` có ghi đè lên cấu hình hook hiện có của tôi không?**
A: Không. Chiến lược gộp là **chỉ thêm vào chứ không xóa**: các mục hiện có được giữ nguyên vẹn; khử trùng lặp theo `matcher + command`, các mục đã đăng ký sẽ được bỏ qua; khi cùng một `matcher` có script trùng tên được đăng ký từ đường dẫn khác nhau thì mặc định bỏ qua (muốn thay thế phải truyền tường minh `--allow-overwrite`); trước khi ghi cấu hình luôn tạo tệp `cfg.bak`. Ngoài ra còn có 2 lớp tự động từ chối: thư mục gốc dự án bị nghi là thư mục cài đặt skill, hoặc cấu hình đích trùng tệp với mẫu `hooks.json` của skill. Nhiều công cụ / nhiều vị trí ghi được phát hiện sẽ được ghi lũy đẳng lần lượt từng nơi, **một vị trí ghi thất bại không ảnh hưởng đến các vị trí khác** (có thể dùng `--tools` để giới hạn công cụ).

## XVI. Làm rõ yêu cầu và ranh giới mô-đun

**Q: Cổng làm rõ yêu cầu được kích hoạt khi nào? Có hỏi nhiều câu hỏi không?**
A: Bắt buộc đi vào cổng này khi phép phân ba ý định xác định là "Tác vụ phức tạp" và khớp tín hiệu kích hoạt (xem `SKILL.md` Step 1.5); tác vụ tra cứu thông tin và tác vụ đơn giản được bỏ qua. Hỏi tối đa 3 câu — chỉ hỏi những khoảng trống then chốt ảnh hưởng đến tiêu chuẩn nghiệm thu; những giả định có thể suy luận hợp lý sẽ dùng giá trị mặc định và đánh dấu rõ để bạn chỉnh sửa chứ không hỏi lại từ đầu.

**Q: Tác vụ lớn và mơ hồ (như "giúp tôi tối ưu hệ thống") xử lý như thế nào?**
A: Khởi chạy `Wayfinder`: ảnh chụp hiện trạng → triển khai cây vấn đề → sắp xếp thứ tự các hướng đi ứng viên → hành động thăm dò tối thiểu → hội tụ thành tác vụ rõ ràng. Không dùng trực tiếp các từ ngữ mơ hồ để bước vào hiện thực. **Càng cụ thể càng đỡ tốn công, càng mơ hồ càng phải thống nhất trước.**

**Q: Rà soát ranh giới mô-đun được thực hiện vào lúc nào?**
A: Nằm giữa Bước 3 (Phương án kiến trúc) và Bước 4 (Tách Wave) trong `software-project`. Kiểm tra chiều phụ thuộc / hợp đồng giao diện / quyền sở hữu dữ liệu / bán kính thay đổi / tính nhất quán thuật ngữ; phụ thuộc vòng hoặc xung đột quyền sở hữu dữ liệu là lỗi mức chặn, bắt buộc phải giải quyết trước khi tách việc.

**Q: Sinh mã sẽ liên kết với kiểm thử và rà soát như thế nào?**
A: Với tác vụ phức tạp (đa mô-đun / lưu trữ bền vững dữ liệu / nhạy cảm về bảo mật), ở Bước 0 của quá trình sinh mã sẽ tự động quyết định có liên kết với `test-generation` và `code-review` hay không; tác vụ đơn giản trên một tệp sẽ không liên kết để tránh rườm rà quy trình.

**Q: Nguyên mẫu nhanh có cần vẽ thiết kế không?**
A: Không cần bản thiết kế độ trung thực cao. `frontend-design` dùng wireframe ASCII để nhanh chóng thống nhất khung trang và luồng tương tác, sau khi bạn xác nhận cấu trúc mới tiến hành thiết kế giao diện hoàn chỉnh, tránh phải làm lại sai hướng.

**Q: Những "vùng mơ hồ" nào sẽ khiến hệ thống dừng lại để hỏi tôi?**
A: Tiêu chuẩn nghiệm thu chưa rõ ràng ("làm tốt hơn chút/nhanh hơn chút/an toàn hơn chút" → chuyển thành tiêu chuẩn có thể nghiệm thu trước) | Rẽ nhánh nhiều phương án (phân trang dùng cursor hay offset) | Giá trị mặc định có hệ quả nghiệp vụ (kênh/trạng thái mặc định, chọn sai sẽ ghi sai dữ liệu) | Ranh giới phạm vi ("tái cấu trúc đoạn này" có cần sửa luôn bên gọi hay không). Ngược lại, các tác vụ tra cứu thông tin thuần túy, sửa một dòng, có thể hoàn tác cục bộ và có mục tiêu rõ ràng sẽ không hỏi mà đi thẳng vào luồng nhanh.

**Q: Tôi không muốn bị hỏi quá nhiều, làm thế nào để cung cấp đủ thông tin một lần?**
A: Dùng mẫu 3 phần "Mục tiêu + Ràng buộc + Nghiệm thu": Mục tiêu = làm gì; Ràng buộc = các giới hạn cứng như phạm vi/định dạng/quyền hạn/hiệu năng; Nghiệm thu = thế nào được tính là làm đúng. Ba yếu tố càng đầy đủ thì càng hỏi ít; thiếu phần nào chỉ hỏi bổ sung đúng phần đó (tối đa 3 câu hỏi).
## 17. Đảm bảo bàn giao và quản lý vấp lỗi

> Điểm chính của mục này: **SELF-AUDIT 27 điều** (gồm chốt tính toàn vẹn bao phủ / xác minh tính năng người thật / tính toàn vẹn di trú / chống gian lận / cổng kiểm soát độ tin cậy / quy chuẩn báo cáo / vệ sinh tạo phẩm và đầu dò / hai trạng thái quyền hoàn thành / phân loại tác vụ / bốn trạng thái tiến độ), báo cáo kết thúc 5 trường, chống hợp lý hóa, đếm số lần thất bại và leo thang xử lý, Graceful Abort, sổ lỗi ERR-XXX, vòng khép kín 3 tầng thu thập bài học.

**Q: Tự kiểm tra tỷ lệ thực thi SELF-AUDIT là gì? Khi nào được kích hoạt?**
A: Bắt buộc thực thi trước khi bàn giao (chốt ở Step 5), gồm **27 điều ràng buộc cứng của SELF-AUDIT** (mục E2E / tiêu chí nghiệm thu / bảo mật / chất lượng / hiệu năng / GATE-CHECK / số vòng / bản dựng / checkpoint / hoàn tác / lập kế hoạch / cổng phụ thuộc G1/G2'/G3 / tự kiểm tra kiến trúc / tính toàn vẹn bao phủ / bác bỏ giả thuyết / xác minh tính năng người thật / tính toàn vẹn di trú / chống gian lận / quyền hoàn thành / phân loại tác vụ / bốn trạng thái / cổng kiểm soát độ tin cậy / ngoại hiện hóa suy luận / quy chuẩn báo cáo / vệ sinh tạo phẩm và đầu dò). Bất kỳ mục nào ❌ đều quay lại giai đoạn tương ứng để sửa → chạy lại Step 4 → kiểm tra lại, tối đa 3 vòng; nếu vượt quá thì liệt kê các mục chưa sửa + nguyên nhân + phương án lựa chọn, không chặn bàn giao. Xem chi tiết tại `delivery-assurance.md` mục "Tự kiểm tra tỷ lệ thực thi".

**Q: Nếu AI cứ thử đi thử lại cùng một cách, hoặc nói "đề xuất bạn tự xử lý thủ công" thì sao?**
A: Hệ thống sẽ leo thang phân cấp theo **số lần thất bại đã xác nhận** (chỉ tính là một lần thất bại khi một phương án thực tế cho cùng một mục tiêu con không đạt tiêu chí nghiệm thu đã định trước khi bắt tay làm; mã thoát xanh/đỏ của lệnh không được tính) — 2 lần → đổi sang phương án **khác về bản chất**; 3 lần → tìm kiếm + đọc ngữ cảnh gốc tại vị trí lỗi + liệt kê 3 giả thuyết; 4 lần → hoàn thành bảng kiểm 7 mục; 5 lần trở lên → vét cạn giới hạn tối đa và xuất báo cáo thất bại có cấu trúc. Đồng thời phán đoán có nên đổi phương pháp hay không theo **ba phân loại mô hình thất bại**: giậm chân tại chỗ (cùng một lỗi lặp lại) thì cấm thử lại cùng phương pháp; đang hội tụ (mỗi lần một lỗi khác nhau) thì giữ nguyên hướng; khi dao động qua lại thì chọn hướng có bằng chứng mới nhất. Các câu như "đề xuất xử lý thủ công", "vượt quá phạm vi năng lực", "có thể là vấn đề môi trường" đều thuộc nhóm lý do ngụy biện kích hoạt leo thang (xem tiêu chí phán đoán tại `delivery-assurance.md` mục "Chống hợp lý hóa"); sau khi vét cạn sẽ xuất báo cáo thất bại có cấu trúc (sự thật đã xác minh / khả năng đã loại trừ / thu hẹp phạm vi / bước tiếp theo khuyến nghị / thông tin bàn giao). Xem chi tiết tại `execution-safety.md` mục "Đếm số lần thất bại và leo thang".

**Q: Báo cáo kết thúc trông như thế nào?**
A: Cố định 5 trường (cấm viết tự do): `Tác vụ` / `Tình hình hoàn thành` (mức độ hoàn thành % + bốn trạng thái + chuỗi định lượng) / `Quyết định then chốt` / `Bằng chứng xác minh` / `Việc cần làm`. Cuối câu trả lời bắt buộc phải có chuỗi định lượng `(số luồng chính đã xác minh / tổng số luồng chính) × 100%` — chỉ tính các mục luồng chính đã có bằng chứng ở Step 4 vào mục đã xác minh; tác vụ không có luồng chính (truy vấn / nghiên cứu / trình diễn / kiểm toán) xuất `Luồng chính: N/A (meta-task)`; luồng phụ gắn nhãn `[Tối ưu]`/`[Quản trị]`/`[Mở rộng]` không tính vào chuỗi định lượng; tác vụ dài / thất bại một phần cần bổ sung chi tiết phần thất bại vào mục "Việc cần làm". Xem chi tiết tại `delivery-assurance.md` mục "Mẫu báo cáo kết thúc".

**Q: Nếu giữa chừng tôi muốn dừng tác vụ thì làm thế nào?**
A: Đi theo quy trình Graceful Abort: xuất tuyên bố dừng → giữ lại `.bak` và các bản sao lưu lịch sử (tối đa 10 phiên bản) → đánh dấu điểm ngắt trong `_plan.md` → dọn dẹp các script tạm thời (không xóa `.bak`) → kết thúc rút gọn. Khi khôi phục, tiếp tục từ điểm ngắt trong `handoff.md` hoặc `_plan.md`; khi hoàn tác thì khôi phục ngược thứ tự `.bak` (`.bak` là mới nhất, số càng lớn càng cũ). Xem chi tiết tại `delivery-assurance.md` mục "Graceful Abort".

**Q: Quá thời gian chờ xác nhận sẽ được xử lý ra sao?**
A: Xác nhận thông thường không có phản hồi sau 5 phút → tự động tiến hành theo phương án bảo thủ/an toàn nhất; thao tác mang tính phá hủy (DDL / xóa / ghi đè / ghi hàng loạt) → mặc định hủy; xác nhận kế hoạch → mặc định tiến hành; các mục liên quan đến bảo mật → nhất loạt chờ phản hồi rõ ràng. Xem chi tiết tại `delivery-assurance.md` mục "Quy tắc mặc định khi quá thời gian chờ xác nhận".

**Q: Sổ lỗi vấp phải (ERR-XXX) dùng như thế nào?**
A: **Vòng khép kín hai sổ** — sổ phản mẫu `error_index.md` + `errors/ERR-XXX.md` (phòng tái diễn), sổ mẫu chuẩn `success_index.md` + `success/SUC-XXX.md` (tích lũy cách làm đã xác minh, có thể nâng cấp). Khi chẩn đoán / rà soát / tái cấu trúc, trước tiên dùng **tìm kiếm theo từ đơn** đối chiếu từ kích hoạt trong chỉ mục (0 kết quả ≠ không có lỗi này); nếu trúng thì chỉ đọc mục đơn tương ứng và rà soát lại xem "Cách làm đúng" có còn hiệu lực hay không. Lỗi mới vượt qua **ngưỡng thành quả** (gây làm lại / ≥ 40 phút / ≥ 4 vòng tương tác — đạt bất kỳ điều kiện nào; tác vụ bị hủy hoặc chưa xác minh nhất loạt không ghi) → lấy số (duyệt số lớn nhất +1) → viết mục đơn + đăng ký. Sổ mẫu chuẩn tích lũy ngược các cách làm hiệu quả dạng "sửa đúng sau khi thử-sai", hai sổ bổ trợ lẫn nhau. Xem chi tiết tại `error-ledger.md`.

**Q: "Thu thập bài học" giúp kỹ năng tự cải thiện như thế nào?**
A: Vòng khép kín 3 tầng, nhưng **không tự động viết lại quy tắc của chính mình**: ① **Thu thập** (`capture_learning.py`, PostToolUse): lắng nghe tín hiệu lỗi trong đầu ra của công cụ (Parse error / PHP Fatal / khẳng định thất bại / GATE-CHECK không đủ, v.v.); khi trúng tín hiệu sẽ hiển thị ngay "đề xuất ghi vào error-ledger" — không chặn luồng, `exit 0`, không tự động ghi tệp (mẫu câu sửa sai do người dùng nhập cần gắn thêm `--mode correction` ở `UserPromptSubmit`, xem `scripts/hooks.capture-draft.json`); ② **Tích lũy** (`error-ledger.md`): bạn ghi lại lỗi theo nhắc nhở thành `errors/ERR-XXX.md` (gồm các trường `Recurrence-Count` / `Tasks`); ③ **Nâng cấp** (`scripts/recurrence_promote.py`, CLI thủ công; tổng hợp ứng viên cũng có thể xem ở đoạn R1/R1-SUC của `scripts/metrics_report.py`): khi một lỗi xuất hiện lặp đi lặp lại với `Recurrence-Count≥3` và `Tasks≥2` trong cửa sổ 30 ngày, hệ thống xuất nhắc nhở "đề xuất nâng thành quy tắc", để Agent đọc từng mục rồi **tự đánh giá phán quyết** (nâng / không nâng / chờ rà soát lại, ghi vào đoạn xử lý có thể hoàn tác); khi thực sự cần ghi vào tệp quy tắc dự án thì thuộc diện thay đổi tài sản phải được người dùng xác nhận (`--target` chỉ định vị trí ghi). Nói ngắn gọn: thu thập nhắc nhở → ghi nhận và tích lũy → các mục tần suất cao hội tụ qua phán quyết và đầu ra xử lý, không tạo nhiễu trùng lặp. Tương tự, sổ mẫu chuẩn thông qua `--success-index` (hoặc tự động phát hiện `success_index.md`) đưa ra đề xuất nâng cấp theo tiêu chuẩn **tái sử dụng** (`hit_count≥3` và `Tasks≥2`); ngưỡng của hai sổ không được áp lẫn cho nhau (việc phân tích `Tasks` dạng danh sách / dạng ngày đã tích hợp sẵn bản sửa chống xanh giả). **Hình thái vật chứa**: ứng viên nâng cấp chỉ do `scripts/recurrence_promote.py` **quét thủ công** tạo ra — dạng nâng cấp nhắc tự động (tự động đẩy ứng viên sau thao tác ghi) thuộc **hình thái đã loại bỏ** (đo thực tế cho thấy chi phí nhiễu cao hơn lợi ích); tiêu chuẩn phán đoán và xử lý không đổi (Agent tự đánh giá phán quyết + đoạn xử lý có thể hoàn tác).

**Q: Khi sửa hàng loạt nhiều tệp thì có bảo đảm an toàn gì?**
A: Kích hoạt "7 tuyến phòng thủ sửa đổi hàng loạt" (≥ 3 tệp hoặc ≥ 10 điểm sửa): kiểm tra trước lint → thử điểm 3–5 tệp → sao lưu `.bak` → thực thi từng tệp + ghi nhật ký → kiểm tra sau lint → đối chiếu MD5 → đọc lại xác nhận; nếu ROLLBACK > 20% thì hoàn tác toàn bộ lô (khi sửa ≤ 5 tệp mà ROLLBACK ≥ 2 thì dừng ngay). Xem chi tiết tại `execution-safety.md` mục "7 tuyến phòng thủ sửa đổi hàng loạt".

## 18. Kết hợp kỹ năng con và kích hoạt nâng cao

> **Việc kết hợp diễn ra tự động, bạn không cần tự điều phối thủ công.** Chỉ cần nêu rõ mục tiêu đầy đủ, hệ thống sẽ tự động xâu chuỗi theo bảng định tuyến lĩnh vực + ma trận độ ưu tiên. Nội dung dưới đây dành cho trường hợp bạn muốn tìm hiểu cách phối hợp bên trong hoặc tinh chỉnh thủ công khi kết quả tự động chưa đúng kỳ vọng.

**Q: Tôi muốn làm "rà soát mã + tái cấu trúc" cùng lúc, có được không?**
A: Có thể kết hợp, nhưng cách làm đúng là "rà soát trước, tái cấu trúc sau", không sửa đồng thời trên cùng một đoạn mã (điều này thường được hệ thống tự động xâu chuỗi theo "giai đoạn quản trị", hoặc cũng có thể chỉ định tường minh `@code-review` + `@refactoring` để kiểm soát chính xác):

- Rà soát mã theo nguyên tắc "tách biệt kiểm toán và sửa lỗi" là **chỉ đọc**: chỉ xuất danh sách vấn đề phân cấp (Bug / Bảo mật / Hiệu năng / Mùi mã xấu) và đề xuất sửa, **mặc định không viết lại phần triển khai** (xem `references/execution-safety.md` mục "Tách biệt kiểm toán và sửa lỗi", `references/routing.md`).
- Đề xuất tái cấu trúc chịu trách nhiệm hiện thực hóa các phát hiện từ rà soát thành các bước cụ thể, đồng thời yêu cầu "chưa thiết lập đường dẫn xác minh thì không được mở rộng phạm vi tái cấu trúc".
- Chuỗi khuyến nghị: `@code-review` xuất báo cáo → bạn xác nhận sửa mục nào → `@refactoring` (hoặc sinh mã) sửa từng mục → có thể chạy lại `@code-review` một lần nữa để nghiệm thu.
- Nhắc nhở loại trừ lẫn nhau: nếu bạn gọi `@code-review` nhưng lại nói "viết lại giúp tôi", hệ thống sẽ nhắc "Tác vụ giống sinh mã hơn, có chuyển không?" — rà soát ≠ viết lại.

**Q: Khi kết hợp có bị vượt giới hạn nạp reference không?**
A: Có chịu ràng buộc "mỗi lần nạp tối đa 3 reference" (biên bất thường luồng hội thoại của SKILL.md → định tuyến quá mức). Khi một câu gắn quá nhiều kỹ năng con, hệ thống quay về phép chia ba ý định, chỉ giữ lại lựa chọn ưu tiên + phối hợp cần thiết, các phần còn lại nhắc bạn thực hiện theo từng giai đoạn.

**Q: Muốn dùng một năng lực nào đó nhưng không biết tên gọi của nó thì nói thế nào?**
A: Trực tiếp **mô tả mục tiêu / hành động** (bảng định tuyến khớp đồng thời cả "tên kỹ năng con" và "từ ngữ cảnh trong phần mô tả tính năng"):

| Điều bạn nói (cách diễn đạt mơ hồ) | Khớp thực tế | Ghi chú |
| --------------------------------------- | ------------------------- | -------------------------------- |
| "Xem giúp tôi đoạn mã này có vấn đề gì / có an toàn không" | Rà soát mã | Không cần biết `@code-review` |
| "Logic đoạn này rối quá, sắp xếp lại cấu trúc giúp" | Đề xuất tái cấu trúc | |
| "Viết một API chạy được, tốt nhất có kiểm tra tham số" | Sinh mã | |
| "Sửa giúp tôi lỗi báo này" | Chẩn đoán Bug | |
| "Viết giúp tôi một bản tài liệu API / README" | doc-generation | Chữ ký tài liệu phải khớp với mã thực tế |
| "Làm cho tôi một trang web / landing page" | frontend-design | |
| "Truy vấn chậm trong cơ sở dữ liệu tối ưu thế nào" | mysql-database | Thường phối hợp với kiểm thử chuẩn hiệu năng |
| "Phát triển tùy biến CMS (EmpireCMS/WordPress/PHP8)" | cms-development | Xác nhận loại CMS trước rồi mới sinh mã |
| "Chọn công nghệ dùng framework/thư viện nào" | tech-selection | Không quyết đoán theo sở thích |
| "Tác vụ dài / API nhập xuất thiết kế thế nào" | api-design | Init→Step→Poll chống treo |
| "Quản lý giúp tôi bộ nhớ dự án / bàn giao" | project-memory | |

**Q: Muốn dùng cùng lúc hai tính năng thì diễn đạt trong một câu thế nào để không lệch hướng?**
A: Có hai cách diễn đạt chắc chắn: ① **Kiểu tiện thể** — "Làm A, và / tiện thể / làm thêm giúp tôi B"; ② **Kiểu gọi tên tường minh** — nhiều thẻ `@`. Phản ví dụ: chỉ nói "tối ưu giúp tôi" sẽ kích hoạt khám phá Wayfinder chứ không bắt tay làm ngay; khi hai tính năng xung đột rõ rệt, hệ thống sẽ hỏi xác nhận theo "Nhắc nhở không khớp tác vụ-kỹ năng", không tự ý chọn một trong hai.

**Q: Bảng đối chiếu kích hoạt bằng một câu (tra cứu nhanh cách dùng chuyên sâu)**

| Việc bạn muốn làm | Nói một câu như thế nào | Chuỗi kích hoạt |
| ----------------- | ------------------------------------------------ | --------------------------------- |
| Viết tính năng + tiện thể kiểm thử | "Triển khai API đăng nhập và tạo unit test" | Sinh mã + Sinh ca kiểm thử |
| Sửa lỗi + tiện thể rà soát | "Định vị lỗi báo này, tiện thể xem xung quanh có nguy cơ bảo mật nào không" | Chẩn đoán Bug + Rà soát mã |
| Định vị nút thắt trước rồi tái cấu trúc | "Danh sách này rất chậm, hãy định vị nút thắt giúp tôi trước rồi mới tái cấu trúc" | Kiểm thử chuẩn hiệu năng + Đề xuất tái cấu trúc (lấy mốc cơ sở trước) |
| Rà soát xong mới tái cấu trúc | "`@code-review` rà soát trước, `@refactoring` sửa theo vấn đề sau" | Rà soát mã (chỉ đọc) → Đề xuất tái cấu trúc |
| Viết tính năng + tiện thể làm tài liệu | "Thêm tính năng xuất dữ liệu, tiện thể sinh tài liệu API" | Sinh mã + doc-generation |

**Q: Sợ nói nhầm dẫn đến chọn sai kỹ năng thì sao?**
A: Ba điểm giúp bạn yên tâm: ① Bảng định tuyến nhận diện đồng thời cả "tên" và "từ ngữ cảnh", mô tả mục tiêu chắc chắn hơn học thuộc tên, không khớp sẽ hỏi lại bạn; ② Chỉ định tường minh sai cũng sẽ bị chặn lại (xung đột mạnh sẽ nhắc "Tác vụ-kỹ năng không khớp", chỉ cần trả lời "thực thi theo chỉ định ban đầu" là làm theo ngay); ③ Trường hợp kết hợp dùng mẫu câu "làm A, tiện thể B". Kết luận: **Hoặc khớp đúng, hoặc hỏi bạn một câu, hoặc nhắc xung đột — tuyệt đối không âm thầm dùng sai kỹ năng làm cho xong.**

## 19. Ví dụ mã thực tế của các kỹ năng thường gặp (có thể sao chép dùng ngay)

Các mục trên thiên về quy trình và biểu mẫu; phần này bổ sung vài đoạn mã **thực tế chạy được**, sao chép là áp dụng được ngay, mỗi đoạn đều neo vào nguồn quy tắc ở phần trước.

### A. Ghi cơ sở dữ liệu: PDO chuẩn bị trước câu lệnh (thay thế nối chuỗi SQL trực tiếp)

```php
// ❌ 直拼（注入风险，违反 二、执行禁区）
$id = $_GET['id'];
$sql = "SELECT * FROM user WHERE id = $id";

// ✅ 预处理（mysql-database 规范）
$stmt = $pdo->prepare("SELECT * FROM user WHERE id = ?");
$stmt->execute([$id]);
$row = $stmt->fetch(PDO::FETCH_ASSOC);
```

> Bổ sung: `IN` dùng trình giữ chỗ `IN (?,?,?)`; `ORDER BY` đi qua ánh xạ danh sách trắng (whitelist); `LIMIT` ép kiểu int; mọi lệnh UPDATE/DELETE bắt buộc phải có `WHERE` và chạy `SELECT` trước để xác minh số dòng bị ảnh hưởng (xem mục 10 Q1).

### B. Tương thích PHP8: Hai lỗi hay gặp khi sửa

```php
// ❌ 数组键无引号 + fetch1 返 false 未守卫（PHP8 告警/致命）
$row = $db->fetch1("SELECT * FROM news WHERE id=1");
echo $row[id];          // Undefined array key（PHP8 报 warning）
echo $row['title'];     // 若 $row 为 false → 致命错误

// ✅ 加引号 + false 守卫（php8-compat）
$row = $db->fetch1("SELECT * FROM news WHERE id=1") ?: [];
echo $row['id'];
echo $row['title'] ?? '';
```

> Các mục PHP8 còn lại: thẻ ngắn `<?`→`<?php`, thay thế `each()`/`create_function()`, thêm ngoặc cho độ ưu tiên toán tử `??`, tham số thứ hai của `class_exists()` (xem mục 11).

### C. Báo cáo chỉ đọc của rà soát mã (`@code-review`) trông như thế nào

```text
[代码审查报告] src/Order.php
- [Bug]     L42  未校验 $qty 上限，可传负数导致库存为负
- [安全]    L88  直拼 SQL，存在注入（见 mysql-database）
- [性能]    L120 循环内逐条 SELECT，建议批量 IN 查询
- [坏味道]  L15  函数 80 行，建议拆 init / calc / final
建议：先修 [安全][Bug]，再据报告走 @refactoring。
（本技能只出清单，不自动改写；确认后再改）
```

> Đây chính là nguyên tắc "tách biệt kiểm toán và sửa lỗi" nêu ở mục 18: rà soát là chỉ đọc, muốn sửa đổi phải đi qua nhánh tái cấu trúc/sinh mã và xác nhận trước.

### D. JS nội tuyến trong PHP: căn giữa cửa sổ bật lên window.open (kiểm tra bằng Node + cách viết đúng)

```html
<!-- ❌ features 以空串结尾 → 浏览器报 SyntaxError -->
<button
  onclick="window.open(u,'','width=600,height=400,left='+(screen.width-600)/2)"
>
  打开
</button>

<!-- ✅ 坐标用 Math.floor 包裹，末尾真实非空串 -->
<button
  onclick="window.open(u,'','width=600,height=400,left='+Math.floor((screen.width-600)/2)+',top='+Math.floor((screen.height-400)/2)+',scrollbars=auto,resizable=yes')"
>
  打开
</button>
```

> Kiểm tra hợp lệ: `node --check` có hiệu lực với JS thuần; **với JS nội tuyến trong tệp PHP, `php -l` hoàn toàn không nhận biết**, bắt buộc phải tách riêng đoạn JS này ra để chạy kiểm tra bằng Node (xem mục 14).

### E. Điểm kiểm tra tác vụ dài (nội dung thực tế của handoff.md)

```markdown
# 交接快照 handoff.md（五字段）

## 已完成项（带验证证据）

- 导出接口 POST /api/export ✅ php -l 通过 + curl 返回 200 + 1 万行 CSV

## 相关文件

- `e/api/export.php`（导出入口）、`e/class/export.php`（CSV 写出）

## 未完成项（下一步）

- 导出限频未加（待你确认阈值）→ 补限频 → 重跑 lint

## 阻塞项

- 无

## 目标对齐

- 对应 plan `## 目标` 第 1 条：导出接口 + 参数校验；本检查点一致，无偏离。
```

> Bản 5 trường là điểm kiểm tra chuẩn; khi tiếp tục tần suất cao ở cấp Wave có thể dùng bản rút gọn 4 trường (lược bỏ phần căn chỉnh mục tiêu). Cứ hoàn thành mỗi Wave hoặc tích lũy 5 tác vụ nguyên tử thì ghi xuống một lần; khi chuyển phiên làm việc/đổi máy chỉ cần đọc tệp này là tiếp tục được nguyên vẹn không mất dữ liệu (xem mục 9).

## 20. Giải đáp bổ sung các thắc mắc thường gặp của người mới

**Q: Có phải nó hiểu sai yêu cầu của tôi rồi không? Sửa lại thế nào?**
A: Chỉ cần nói thẳng "Không đúng, dòng thứ X phải là Y chứ không phải Z" — hệ thống sẽ làm lại theo chỉnh sửa của bạn và chạy lại bước xác minh, không biện minh. Nếu nội dung chỉnh sửa liên quan đến lỗi vấp lặp lại, hệ thống sẽ kích hoạt "Thu thập bài học" nhắc bạn ghi vào sổ lỗi (xem mục 17) để lần sau gặp vấn đề tương tự sẽ tái sử dụng cách làm đúng. Việc chỉnh sửa sẽ không bị coi là "từ chối hợp tác".

**Q: Nó sửa sai / tôi muốn hoàn tác một lần thay đổi, khôi phục thế nào?**
A: Trước khi sửa, hooks đã tự động sao lưu thành `.bak` (`backup_on_write`, giữ lại 10 phiên bản gần nhất). Hoàn tác = sao chép `.bak` đè lại tên tệp gốc; `.bak.1` là phiên bản cũ hơn (số càng lớn càng cũ). Nếu dừng tác vụ giữa chừng thì đi theo Graceful Abort: giữ lại `.bak`, đánh dấu điểm ngắt trong plan, khi khôi phục thì khôi phục từ `handoff.md` hoặc theo thứ tự ngược từ `.bak` (xem mục 17). **`.bak` là điểm hoàn tác duy nhất, đừng tự ý xóa thủ công.**

**Q: Có hỗ trợ tiếng Trung không?**
A: Có, nhập bằng tiếng Trung là được. Lằn ranh đỏ duy nhất về mã hóa ký tự: **không dùng Shell để ghi trực tiếp tệp tiếng Trung/UTF-8** (dễ lỗi font), hãy giao cho công cụ Edit/Write hoặc Python `open(encoding='utf-8')` (xem mục 2, 5).

**Q: Có tốn nhiều token / ngữ cảnh không? Tiết kiệm thế nào?**
A: Có 3 cơ chế kiểm soát chi phí: ① Nạp trễ ngữ cảnh (chỉ nạp các tệp cần cho tác vụ hiện tại); ② Mỗi lần nạp tối đa 3 reference; ③ Nhật ký trong ngày vượt 8000 ký tự sẽ nhắc tinh gọn, vượt 12000 ký tự sẽ bắt buộc chưng cất. Cách thực hành tiết kiệm token nhất: **nêu rõ yêu cầu ngay từ đầu trong một lần (mục tiêu + ràng buộc + nghiệm thu)**, bớt hỏi đi hỏi lại là tiết kiệm nhất.

**Q: Người mới bước đầu tiên nên làm gì?**
A: Không cần học quy tắc. ① Mở mục "Làm quen trong 3 phút" trong README và chép theo một câu yêu cầu; ② Nếu chưa chắc có làm được không, lướt nhanh mục "Lướt qua lằn ranh đỏ trước khi bắt đầu" trong README hoặc mục "Tổng quan ranh giới năng lực" trong tài liệu này; ③ Muốn tích hợp sao lưu tự động / tự kiểm tra cú pháp, làm theo 3 bước ở lộ trình 2 của mục "Bắt đầu từ đây" trong README, xong rồi đối chiếu với "Bảng kiểm tự rà soát tích hợp"; ④ Nếu gặp lỗi thực sự, vào "Bản dễ đọc cho người không chuyên" đối chiếu theo mục "Tình huống bạn đang gặp". Quy tắc là để Agent đọc, bạn chỉ cần nói rõ mục tiêu là được.

**Q: Những thứ nó tạo ra xem ở đâu?**
A: Có hai loại đầu ra. ① Loại mã nguồn/tệp tin: ghi trực tiếp vào đường dẫn tương ứng trong dự án của bạn (trước khi sửa đều có `.bak`); ② Loại báo cáo/danh sách: xuất ngay trong cuộc hội thoại (danh sách rà soát mã, kết luận kiểm toán, báo cáo kết thúc). Mỗi lần bàn giao đều gồm "Tóm tắt thay đổi + Bằng chứng xác minh + Báo cáo kết thúc"; dựa vào báo cáo kết thúc là có thể định vị chính xác những tệp nào đã được sửa (xem mục 17).

## 21. Các chuyên mục tầng kỷ luật kỹ thuật

Tầng kỷ luật kỹ thuật gồm tổng cộng 11 chuyên mục (bao gồm "Đánh giá thiết kế và tải nhận thức", "Quản trị lập trình AI", "Khả năng đọc hiểu mã hướng tới Agent", "Bảo mật ứng dụng LLM"): không thêm kỹ năng con mới, không thay đổi cấu trúc 19 kỹ năng con, đóng vai trò là các reference phối hợp trong bảng định tuyến lĩnh vực để nạp theo nhu cầu. Chúng bổ sung cho các kỹ năng con sẵn có: lớp này quản lý "làm thế nào để làm một việc cho đúng và trọn vẹn", còn lớp kia quản lý "kiến thức chuyên môn của lĩnh vực cụ thể".

**Vị trí tích hợp**: Step 2 "Dự đoán kỷ luật chuyên đề" dự đoán gắn kết theo định tuyến lĩnh vực và ghi vào kế hoạch thực thi; Step 3 kích hoạt vòng khép kín nguyên nhân gốc rễ, cổng kiểm soát đưa vào phụ thuộc và ranh giới quản trị lập trình AI; Step 4 bắt buộc có bằng chứng vòng khép kín nguyên nhân gốc rễ và xác nhận đường cơ sở hồi quy; Step 5 đi qua PRR / phát hành lũy tiến; Step 6 bắt buộc hậu kiểm sự cố và điều hướng giai đoạn. Khi khớp sẽ thực thi theo cổng kiểm soát của bước tương ứng, không còn chỉ là "tài liệu nạp theo nhu cầu".

**Q1: Vòng khép kín cứng gỡ lỗi nguyên nhân gốc rễ (root-cause-debugging) và Chẩn đoán Bug (bug-diagnosis) có quan hệ gì với nhau?**
A: `bug-diagnosis` là mẫu chính của kỹ năng con, phụ trách khoanh vùng và tìm lỗi; `root-cause-debugging` là cổng kỷ luật, bắt buộc "tái hiện lỗi thất bại trước → lập danh sách giả thuyết → chỉ sửa nguyên nhân gốc rễ → lưu bài kiểm thử hồi quy vào kho mã". Lộ trình phối hợp: Chẩn đoán Bug → Vòng khép kín cứng gỡ lỗi nguyên nhân gốc rễ. **Bản sửa nào không có bài kiểm thử tái hiện thất bại thì chưa khép kín; nghiêm cấm vá triệu chứng bề mặt.**

**Q2: Điều hướng giai đoạn (dev-navigation) có viết mã giúp tôi không?**
A: Không. Nó chỉ làm nhiệm vụ nhận diện giai đoạn và đề xuất bước tiếp theo (bao gồm lộ trình lùi lại khi thất bại), quy định rõ **không viết mã, không tạo artifact, không gọi các kỹ năng con khác** — nó là "biển chỉ đường" chứ không phải "tài xế".

**Q3: Nguyên tắc "không đổ lỗi" trong hậu kiểm sự cố (incident-review) cụ thể là gì?**
A: Báo cáo hậu kiểm chỉ ghi các sự thật khách quan và nguyên nhân gốc rễ ở cấp độ "hệ thống / quy trình / yếu tố con người", nghiêm cấm quy trách nhiệm kiểu "do ai đó bất cẩn"; mỗi nguyên nhân gốc rễ bắt buộc phải quy về **hạng mục hành động** có thể xác minh được (người phụ trách + thời hạn hoàn thành), **chưa chốt được hạng mục hành động thì coi như chưa hoàn thành**. SLO là quyết định nghiệp vụ chứ không phải chỉ số kỹ thuật — phía nghiệp vụ đặt mục tiêu, phía kỹ thuật cung cấp SLI và đề xuất quản trị ngân sách lỗi.

**Q4: Mô hình hóa mối đe dọa (threat-modeling) có phải là quét bảo mật không? Ranh giới ở đâu?**
A: Không phải. Đây là hoạt động bảo mật ở **giai đoạn thiết kế**: trước tiên vẽ DFD đánh dấu ranh giới tin cậy, sau đó nhận diện mối đe dọa theo từng loại trong STRIDE và thiết kế biện pháp giảm thiểu; biện pháp giảm thiểu bắt buộc phải hiện thực hóa vào mã nguồn/cấu hình, các mối đe dọa mức cao chưa được giảm thiểu phải công bố tường minh. Phần chuỗi cung ứng phụ trách "cổng rà soát trước khi đưa phụ thuộc vào" (tác giả / mức độ bảo trì / giấy phép / lỗ hổng đã biết / tệp khóa phiên bản) + audit thường xuyên + SBOM. Quét bảo mật chuyên sâu (kiểm thử xâm nhập / đội đỏ) nằm ngoài ranh giới (xem mục 6).

**Q5: Khi nào bắt buộc phải qua rà soát sẵn sàng cho môi trường thực tế (production-readiness)?**
A: Trước mọi đợt phát hành liên quan đến triển khai lên môi trường production hoặc staging. Bất kỳ **hạng mục chặn** nào trong 6 chiều kiểm tra (khả năng quan sát / độ tin cậy / dung lượng / bảo mật / dữ liệu / quy trình) **chưa được xử lý thì không được phát hành**; mặc định đi theo lộ trình lũy tiến (canary → triển khai theo tỷ lệ → toàn bộ), mỗi mốc tăng lưu lượng đều có cổng kiểm soát, **không có phương án hoàn tác thì không đưa lên mạng**. Bất thường trong giai đoạn theo dõi sau phát hành sẽ tự động đi vào quy trình hậu kiểm.

**Q6: Tôi có thể sao chép/sửa đổi kỹ năng này không? Có thể xóa dòng bản quyền đi không?**
A: Có thể sao chép và sửa đổi, nhưng bắt buộc phải thực hiện đầy đủ nghĩa vụ (xem toàn văn tại `README.md` mục "Giấy phép và nghĩa vụ"): ① giữ nguyên dòng `author`, tuyên bố bản quyền và mục nghĩa vụ giấy phép trong `SKILL.md`; ② khi sửa đổi phải ghi chú nội dung sửa và ngày tháng; ③ khi tái phân phối phải dùng cùng giấy phép (GPL-3.0-or-later) và cung cấp mã nguồn; ④ không được áp đặt thêm hạn chế bổ sung (thu phí / cấm thương mại, v.v.). **Xóa bản quyền và ghi công = vi phạm GPL §5 ⇒ mất quyền sử dụng được cấp phép**, mọi hành vi phân phối sau đó đều cấu thành vi phạm bản quyền. Mã nguồn dự án nghiệp vụ được phát triển bằng kỹ năng này không bị lây lan giấy phép (kỹ năng là công cụ, không phải thành phần cấu thành trong mã nguồn của bạn).

**Q6: Quản trị lập trình AI (ai-coding-governance) quản lý những gì?**
A: Đây là chuyên mục "đặt ra quy củ cho AI Coding Agent": hành động được phép / bị cấm, đường dẫn được bảo vệ, ranh giới dữ liệu nhạy cảm và khóa bí mật, các hạng mục xác minh bắt buộc, khả năng truy vết thay đổi. Nó đồng cấu với cách vận hành của chính dev-expert — Step 3 trước khi bắt tay làm phải khoanh vùng ranh giới hành vi và ranh giới dữ liệu của Agent, Step 4 nghiệm thu bắt buộc "diff nhỏ + bằng chứng xác minh tường minh + quy thuộc trách nhiệm".

**Q7: Khả năng đọc hiểu mã hướng tới Agent (code-readability-for-agents) và rà soát mã / tái cấu trúc có quan hệ gì?**
A: Rà soát mã đánh giá "đoạn mã này có đúng không, có tốt không"; `code-readability-for-agents` đánh giá "AI có thể **chỉ trong một lần gọi công cụ** định vị ngay tới phần triển khai chuẩn mực hay không" — sơ đồ ranh giới mô-đun, đặt tên dễ gây nhầm lẫn, ngân sách kích thước hàm/tệp, đặt kiểm thử và tài liệu ở vị trí liền kề. Lộ trình phối hợp: trước khi cải tạo cấu trúc thì rà soát khả năng đọc hiểu để xuất sơ đồ ranh giới → triển khai tái cấu trúc → rà soát mã để nghiệm thu.

## 22. Tự tiến hóa cho lĩnh vực chưa biết (DOMAIN-GAP)

**Q1: Tác vụ là mini-program / App / Unity mà trong kỹ năng chưa có kỹ năng con tương ứng thì làm thế nào?**
A: Phán đoán lỗ hổng trước, không giả vờ biết. `--detect` trả về ba trạng thái `COVERED / GAP / UNSURE` (ba luồng tín hiệu: tuyên bố "không áp dụng" của reference hiện có, từ kích hoạt định tuyến, và các thuật ngữ kỹ thuật lạ trong tác vụ). Khi phán đoán là `GAP`, hệ thống xuất `[DOMAIN-GAP: <domain>]`, sau đó chọn một trong hai cách:
- **A Chỉ tuyên bố**: thông báo rõ ràng "Lĩnh vực này chưa có tiêu chí phán đoán chuyên biệt, phần dưới đây dùng tiêu chí chung để thay thế, có thể không khớp với quy chuẩn của lĩnh vực", tác vụ vẫn tiến hành bình thường;
- **B Tiến hóa ngay trong cùng phiên làm việc**: `--scaffold` tạo bộ khung → điền tiêu chí theo tài liệu chính thức / mã thực tế của dự án (mỗi tiêu chí đều có neo tham chiếu) → `--validate` → `--register --apply` → `--check`.

**Q2: Hệ thống có tự bịa ra một bộ quy chuẩn lĩnh vực "nghe có vẻ giống thật" không?**
A: Không. `--validate` sẽ trả về exit 1 ngay lập tức đối với neo trống, ít hơn 5 tiêu chí, thiếu chương mục (Yêu cầu đầu vào / Tiêu chí phán đoán cốt lõi / Quy trình thực thi / Định dạng đầu ra / Cơ chế hoàn tác khi thất bại / Reference liên quan / Bảng kiểm xác minh), hoặc không gắn kết với `Step`; các tiêu chí phán đoán bắt buộc phải truy nguyên được về `URL#chương_mục` của tài liệu chính thức hoặc `tệp:số_dòng` trong dự án.

**Q3: Thứ được tiến hóa ra có được tính là năng lực chính thức không?**
A: Được tính là **reference chuyên biệt** (kích hoạt theo từ khóa, đi qua bảng định tuyến lĩnh vực). Phiên bản đầu được gắn nhãn `v0.1-provisional`, trước khi đủ 3 tác vụ thực tế thì không được dùng để bác bỏ phương án của bạn. Muốn nâng thành kỹ năng con có thể gọi bằng `@` thì cần thực hiện nâng cấp riêng — không tự động mở rộng phạm vi gọi.

**Q4: Tại sao không làm thành "tự động sửa kỹ năng hoàn toàn"?**
A: Gói kỹ năng được dùng chung cho mọi dự án nên khi ghi xuống đĩa bắt buộc phải có con người xác nhận (`--register` mặc định dry-run, `--apply` mới ghi, trước khi ghi sao lưu `.bak`); tiêu chí phán đoán bắt buộc phải truy nguyên được nguồn gốc, nếu không chẳng khác nào ghi trí nhớ của mô hình vào tệp chuẩn mực. `hooks/`, các khẳng định kiểm tra và đường cơ sở chấm điểm nhất loạt không được sửa đổi.

**Lệnh**: `python scripts/domain_evolve.py --detect "<任务>"` ／ `--scaffold <domain> --title <中文名>` ／ `--validate <domain>` ／ `--register <domain> [--apply]` ／ `--check` ／ `--selftest`

**Ranh giới**: Khi không có nguồn dẫn chứng xác thực thì chỉ tuyên bố lỗ hổng, không bịa đặt quy chuẩn; các lĩnh vực chưa có trong bảng từ vựng cũng vẫn sẽ được nhận diện (không lấy bảng từ vựng cố định làm rào cản).

**Q8: Bảo mật ứng dụng LLM (llm-application-security) và mô hình hóa mối đe dọa có quan hệ gì?**
A: `threat-modeling` quản lý hệ thống tổng quát (DFD + STRIDE); `llm-application-security` quản lý các ranh giới tin cậy đặc thù của LLM — prompt / nội dung truy xuất / đầu ra công cụ nhất loạt bị coi là đầu vào không đáng tin cậy, thực hiện lập sơ đồ ranh giới + đặc quyền tối thiểu + đánh giá đối kháng tiêm nhiễm prompt / vượt quyền công cụ / đầu ra không an toàn + kiểm toán và ngắt mạch khẩn cấp. Lộ trình phối hợp: khi thiết kế ứng dụng có chứa LLM, đi qua mô hình hóa mối đe dọa trước, sau đó các ranh giới liên quan đến LLM đi tiếp qua chuyên mục này.

**Q9: Ba nhóm cổng kiểm soát lập kế hoạch phân biệt thế nào? Những trường hợp nào không được đi luồng nhanh?**
A: Trước tiên phải phán đoán **cấp độ tác vụ** (Nhẹ / Thông thường / Phức tạp / Dự án lớn; xem tiêu chí tại `references/routing.md` mục "Cấp độ → Tập thực thi tối thiểu"). **Cấp độ Nhẹ** (≤ 1 tệp + ≤ 1 bước + không liên quan bảo mật + không chứa JS/HTML/CSS nội tuyến/biểu mẫu/bố cục/mẫu giao diện quản trị) được miễn cổng kiểm soát lập kế hoạch và miễn nạp mẫu kỹ năng con; **Cấp độ Thông thường** được miễn ba nhóm cổng, chỉ cần ánh xạ tối thiểu "Yêu cầu → Các bước" + xác nhận mã thực tế tại các điểm tham chiếu; **Cấp độ Phức tạp / Dự án lớn** mới đi qua cổng kiểm soát đầy đủ — Nhóm A gồm 10 hạng mục cốt lõi vô điều kiện (ánh xạ yêu cầu → các bước, danh sách tệp, phạm vi ảnh hưởng, kiểm tra bảo mật/phân quyền/dữ liệu, định nghĩa trước bằng chứng nghiệm thu, phương án dự phòng khi thất bại, v.v.) bắt buộc phải đạt; Nhóm B kích hoạt theo điều kiện (thay đổi chữ ký giao diện/cấu trúc dữ liệu/phụ thuộc/cấu hình/đa tệp/liên quan đến tiền bạc và quyền riêng tư, hễ khớp là bổ sung); Nhóm C kích hoạt theo quy mô (sửa đổi ≥ 10 tệp hoặc xuyên mô-đun → bổ sung khối ghi nhận quyết định kiến trúc và bao đóng phụ thuộc đồ thị); sau khi vượt qua còn có bước tự rà soát kế hoạch (quét trình giữ chỗ, tính nhất quán chữ ký kiểu dữ liệu, ánh xạ yêu cầu → các bước, truy vết mã thực tế tại điểm tham chiếu). Những gì được miễn ở từng cấp độ chỉ là **lớp nghi thức và cổng kiểm soát**; van an toàn, lằn ranh đỏ và bước xác nhận mã thực tế trước khi viết mã không miễn trừ cho bất kỳ cấp độ nào (xem `execution-safety.md` mục "Cổng kiểm soát lập kế hoạch" và SKILL.md Step 2).
**Q10: Cổng liệt kê tính đầy đủ bao phủ kích hoạt khi nào? Có quan hệ gì với SELF-AUDIT?**
A: Kích hoạt trước khi bàn giao bất kỳ mã nguồn nào được thêm mới/chỉnh sửa. Liệt kê bốn chiều: thao tác đối xứng (kiểm chứng hai chiều thêm↔xóa, đọc↔ghi, bật↔tắt, tải lên↔xóa), hình thái dữ liệu (rỗng/đơn bản ghi/hàng loạt/siêu dài/ký tự đặc biệt/giá trị biên), bên gọi (bên ngoài/nội bộ/nền/API kiểm chứng từng bên một lượt), bao phủ toàn bộ nhánh (happy-path đạt ≠ bao phủ toàn bộ). Cộng thêm quét tĩnh toàn lượng trước khi bàn giao. Kết quả gom về dòng "Tính đầy đủ bao phủ" trong SELF-AUDIT, bất kỳ mục nào không có bằng chứng thì coi như chưa hoàn thành, lùi về Step 3.

**Q11: Cơ chế chống hợp lý hóa kích hoạt khi nào? Sau khi kích hoạt thì xử lý ra sao?**
A: Chia làm hai nhóm. ① **Nhóm kết thúc**: hễ xuất hiện các cách diễn đạt ngụy trang sự lười kiểm chứng thành lý do hợp lý như "thay đổi rất nhỏ chắc không sao đâu", "người dùng không nhắc kiểm thử thì khỏi kiểm thử", "không ảnh hưởng luồng chính", "không đủ thời gian nên tạm bàn giao vậy", "tôi đã kiểm tra rồi (không có bằng chứng)" thì lập tức kích hoạt — xử lý như hạng mục chưa hoàn thành, ghi trung thực vào danh sách việc cần làm của báo cáo kết thúc và chú thích rõ nguyên nhân tắc nghẽn, không được âm thầm hạ cấp; khi có nhiều luồng chức năng chính thì mức độ hoàn thành bắt buộc phải có tử số và mẫu số (số luồng chính đã kiểm chứng/tổng số luồng chính). ② **Nhóm quá trình**: hễ xuất hiện "vượt quá phạm vi năng lực", "đã thử mọi phương pháp", "có thể là vấn đề môi trường", "cần thêm ngữ cảnh", "đề xuất người dùng xử lý thủ công", "tàm tạm là được", hoặc coi việc "gửi lại lệnh thêm một lần nữa" là đã đổi phương án thì lập tức kích hoạt — thực hiện hành động nâng cấp theo cấp độ kích hoạt tương ứng (tiêu chí xem mục "Chống hợp lý hóa" trong `delivery-assurance.md`, hành động xem mục "Đếm số lần thất bại và nâng cấp" trong `execution-safety.md`).

## XXIII. Tự kiểm tra và tính nhất quán

**Q: Hook đã âm thầm cho qua, làm sao biết mục nào không có hiệu lực?**
A: Chạy `python scripts/selfcheck.py`. Nó chỉ đọc, không gắn vào runtime, xuất kết quả theo từng phân đoạn (`docs` / `version` / `hooks` / `silent` / `probe` / `contract`):

| Phân đoạn | Ý nghĩa |
|---|---|
| `docs` | Đối chiếu số lượng hook / số lượng sub-skill / số lượng references với khai báo trong README |
| `version` | Phiên bản ở cả ba nơi `SKILL.md`, README, FAQ bằng nhau, đồng thời trong phần nội dung chính của README/FAQ/SKILL không còn sót chuỗi phiên bản cũ |
| `hooks` | 28 script đã đăng ký có tồn tại không, cú pháp có phân tích được không, các phần phụ thuộc (`ledger_common.py` / `step_ref_check.py`) có đầy đủ không |
| `silent` | Số lượng hook sẽ âm thầm cho qua khi thiếu phần phụ thuộc (nguyên tắc chống chặn nhầm, không phải lỗi) |
| `probe` | **Đầu dò chạy thật**: mẫu tổ hợp (dư thừa gỡ lỗi + `SELECT *` + mật khẩu mã hóa cứng) + khóa đoạn `Edit` + `edits[]` của `MultiEdit` + chặn phía lệnh, kiểm chứng hook tương ứng thực sự khớp trúng; payload rỗng và payload biến dạng bắt buộc phải exit 0 |

`probe` là tiêu chí trực tiếp cho tình trạng "đã cài nhưng không có hiệu lực" — số lần khớp `< 6` tức là có một hook nào đó đã bị âm thầm bỏ qua, cần đối chiếu từng cái một theo chi tiết của `--verbose`. Thêm `--verbose` còn có thể xem điểm cho qua `return 0` của từng script.

**Q: Con số ghi trong tài liệu không khớp với thực tế thì xử lý thế nào?**
A: Lấy ba nguồn chân lý làm chuẩn — số lượng hook lấy kết quả phân tích cú pháp từ `scripts/hooks.json` làm chuẩn, số lượng sub-skill lấy số dòng của bảng "Danh sách sub-skill" trong README làm chuẩn, số lượng references lấy số tệp `*.md` trong thư mục `references/` làm chuẩn; phiên bản lấy frontmatter của `SKILL.md` làm chuẩn. Chạy `python scripts/selfcheck.py` sẽ đưa ra trực tiếp chênh lệch `expected/got`, đồng thời còn quét toàn bộ chuỗi `x.y.z` trong README/FAQ/SKILL — ngoại trừ phiên bản công cụ (`tool_version`), phiên bản định dạng (`schema_version`) và `0.1-provisional` của tệp đơn lẻ, bất kỳ con số nào khác với phiên bản gói đều sẽ báo `version-drift` (kèm số dòng). Sửa xong tài liệu thì chạy lại một lần nữa, cho đến khi cả năm phân đoạn đều PASS mới phát hành. Nếu tác vụ lần đó có liên quan đến các con số này, bắt buộc phải sửa đồng bộ khai báo trong README và `CHANGELOG.md`; **trong nội dung chính không được sao chép số phiên bản**, chỉ cần ghi "lấy frontmatter làm chuẩn" là được, bản chụp sao chép ra chắc chắn sẽ bị lỗi thời.
