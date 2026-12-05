# Chuyên gia lập trình - dev-expert - Một chiêu dùng khắp thiên hạ

Trợ lý lập trình full-stack bao phủ toàn bộ vòng đời phát triển phần mềm: chỉ cần nói yêu cầu, hệ thống sẽ tự động chọn đúng công cụ và phối hợp thực thi, bạn không cần nhớ bất kỳ tên nào.

```
                    _ooOoo_
                   88" . "88
                   (| -_- |)
                   O\  =  /O
                ____/`---'\____
              .'  \\|     |//  `.
             /  \\|||  :  |||//  \
            /  _||||| -:- |||||-  \
            |   | \\\  -  /// |   |
            | \_|  ''\---/''  |   |
            \  .-\__  `-`  ___/-. /
          ___`. .'  /--.--\  `. . __
       ."" '<  `.___\_<|>_/___.'  >'"".
      | | :  `- \`.;`\ _ /`;.`/ - ` : | |
      \  \ `-.   \_ __\ /__ _/   .-` /  /
 =====`-.____`-.___\_____/___.-`____.-'=====
                    `=---='
 ^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^
          佛祖保佑       永无BUG
```
> 🚀 **Lần đầu sử dụng? Chỉ cần đọc đoạn này**: Nói thẳng mục tiêu của bạn (ví dụ: "Giúp tôi thêm nút xuất dữ liệu vào trang quản trị"), việc định tuyến, kết hợp và kiểm chứng hệ thống sẽ lo trọn gói; chỉ khi "gặp lỗi / không chắc có làm được không" mới cần tra cứu FAQ.

> 📌 **TL;DR**
>
> - **Là gì**: Trợ lý lập trình toàn chuỗi gồm 19 kỹ năng con; chỉ cần nói yêu cầu là tự động khớp + tự động kết hợp, không cần nhớ tên.
> - **Cách dùng**: Trò chuyện tự nhiên để nêu mục tiêu, kèm theo 「Mục tiêu + Ràng buộc + Nghiệm thu」 là tiết kiệm công sức nhất; tra cứu giới hạn và báo lỗi tại FAQ.
> - **Hàng rào bảo vệ**: hooks là phần mở rộng tùy chọn (sao lưu / lint / bảo mật); vi phạm lằn ranh đỏ (ghép chuỗi SQL trực tiếp, ghi DB mù quáng, bỏ qua kiểm chứng) sẽ bị chặn.
> - **Tìm hiểu sâu**: Chi tiết nằm trong `references/*.md`, tệp này chỉ cung cấp lối vào và điều hướng.
> - **Đồ thị tri thức**: `@project-knowledge-graph` dựng đồ thị phụ thuộc hoàn toàn bằng regex, truy vấn gần như tốn 0 token (xem Phụ lục A); tính năng nâng cao chuyên sâu, cần tùy biến theo môi trường thực tế của bạn.

> Phiên bản: 2.3.3 (đồng nguồn với frontmatter của `SKILL.md`; xem thay đổi tại `CHANGELOG.md`)
> Một câu lệnh để xác minh tài liệu và mã triển khai có nhất quán hay không: `python scripts/selfcheck.py`

## Bắt đầu từ đây (chọn 1 trong 3, quyết định trong 30 giây)

| Trạng thái hiện tại của bạn | Lộ trình | Cần làm gì | Cách xác nhận sau khi xong |
|---|---|---|---|
| Chỉ muốn dùng thử trước, không cài bất cứ thứ gì | **Lộ trình 1 Chỉ dùng đọc** | Nói thẳng yêu cầu, xem mục 「Làm quen trong 3 phút」 bên dưới | Trả lời bình thường là thành công |
| Muốn tự động sao lưu / tự kiểm tra cú pháp / chặn bảo mật | **Lộ trình 2 Tích hợp khuyên dùng** (khoảng 2 phút) | Xem 「Triển khai khởi tạo một chạm」 Step 0–3 | `--json` xuất ra `installed ≥ 1`, và tệp bị sửa sinh ra tệp `.bak` |
| Môi trường bị quản lý, không có Python, hoặc IDE không thể tự động ghi cấu hình | **Lộ trình 3 Tích hợp thủ công** | Xem 「Cách kích hoạt B」 | `hooks.installed.json` được IDE nạp vào, không báo lỗi |

> Ba lộ trình không xung đột nhau: Lộ trình 1 luôn khả dụng; tích hợp thất bại không ảnh hưởng đến lõi kỹ năng, chỉ thiếu hàng rào bảo vệ cơ học. Sau khi hoàn tất bất kỳ lộ trình nào, nên rà soát lại một lượt 「Danh sách tự kiểm tra tích hợp」.
> 「Điểm thiết kế chính / Ma trận năng lực / Quan hệ giữa ba tệp hooks / Nền tảng tương thích」 thuộc tài liệu tham khảo, lần đầu tích hợp không bắt buộc phải đọc.

**Tính năng mặc định chưa có hiệu lực (cần cấu hình bổ sung, đừng nhầm là "cài xong là có sẵn")**

| Tính năng | Trạng thái mặc định | Cách kích hoạt | Ảnh hưởng khi chưa kích hoạt |
|---|---|---|---|
| Hàng rào bảo vệ hooks (28 mục) | Chưa tích hợp (`init_deploy.py` mặc định dry-run) | Lộ trình 2 gồm ba bước, dùng `--apply` để áp dụng thực tế | Không có tự động sao lưu / tự kiểm tra cú pháp / chặn bảo mật, phải tự thực hiện thủ công |
| Đồ thị tri thức dự án | Chưa xây dựng | `python scripts/build_graph.py --root <项目>` | Truy vấn phạm vi ảnh hưởng suy giảm thành grep |
| Kiểm tra tham chiếu số bước | Không kích hoạt khi chưa cài hook | Cài hooks, hoặc chạy thủ công `python hooks/step_ref_check.py` | Sau khi sửa tài liệu có thể xuất hiện tham chiếu treo |
| Tự tiến hóa lĩnh vực | Chưa kích hoạt | `python scripts/domain_evolve.py --detect "<任务>"` | Các lĩnh vực chưa bao phủ chỉ đưa ra tuyên bố `[DOMAIN-GAP]` |
| Bộ nhớ dự án (handoff) | Trống khi chưa có tệp lịch sử | Tác vụ đầu tiên tự động tạo `.ai-memory/` | Khi tiếp tục qua phiên khác cần trình bày lại bối cảnh |

### ⚠️ Lưu ý

> Mục đích của kỹ năng này là di chuyển nhanh giữa các công cụ: công cụ nào dùng không tốt thì đổi, tiến độ / quy chuẩn / sổ tay lỗi đã gặp / đồ thị đều không bị trói buộc bởi bất kỳ công cụ nào và có thể di chuyển theo công cụ.
> hooks và scripts (đồ thị tri thức) thuộc tính năng nâng cao chuyên sâu, cần tùy biến theo runtime của bạn để có hiệu lực.

## Danh sách kỹ năng con

> Xem nhanh 19 kỹ năng con trong một bảng. **Bạn không cần học thuộc chúng** — bảng trên chỉ giúp bạn đánh giá kết quả bàn giao có đúng kỳ vọng hay không, chỉ cần nói yêu cầu là hệ thống tự động khớp.

| Kỹ năng con | Chức năng | Từ khóa kích hoạt |
| ---------------- | ---------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- | ------------------------------------------------------------------------------------------------------------------------------------------------------------ |
| Điều phối tổng thể dự án phần mềm | Điều phối tổng thể dự án phần mềm thông thường từ yêu cầu đến bàn giao: ranh giới, hợp đồng hành vi, kiến trúc, dữ liệu/API/tích hợp, kiểm thử, bảo mật, phát hành, rollback, giám sát, cảnh báo, tuần kiểm và đúc kết | dự án phần mềm, dịch vụ API, dịch vụ backend, module quản trị, công cụ CLI, script dữ liệu, tác vụ tự động hóa, dự án plugin, tính năng hoàn chỉnh, bàn giao dự án, triển khai, phát hành, rollback, vận hành, giám sát, cảnh báo, tuần kiểm |
| Điều phối tổng thể dự án website | Điều phối tổng thể dự án xây dựng website từ yêu cầu đến ra mắt: quy hoạch trang, nội dung SEO, thiết kế frontend, CMS/API/dữ liệu, kiểm thử bảo mật, hiệu năng và triển khai, nghiệm thu vận hành | làm website, dựng trang web, website doanh nghiệp, trang marketing, website CMS, ra mắt website, bàn giao website |
| Thiết kế API | Thiết kế giao diện RESTful hoặc GraphQL API theo nhu cầu nghiệp vụ, tác vụ dài áp dụng hợp đồng Init-Step-Poll | thiết kế API, RESTful, GraphQL, quy chuẩn API, chống đơ AJAX, Init-Step-Poll, API tác vụ dài, API polling |
| Chẩn đoán Bug | Phân tích nhật ký lỗi và stack trace ngoại lệ, xác định nguyên nhân gốc rễ của Bug và đưa ra phương án sửa lỗi | chẩn đoán Bug, debug, báo lỗi, stack trace ngoại lệ |
| Quy chuẩn lập trình Karpathy | Cung cấp triết lý lập trình cốt lõi của Karpathy: ưu tiên tư duy, tối giản làm đầu | quy chuẩn lập trình Karpathy, Karpathy, triết lý lập trình |
| Phát triển hướng Spec | Đồng bộ đặc tả yêu cầu trước khi viết mã, sử dụng OpenSpec artifact flow | phát triển hướng Spec, spec, đồng bộ yêu cầu |
| Đánh giá mã nguồn | Đánh giá chất lượng mã nguồn, phát hiện Bug, lỗ hổng bảo mật và khiếm khuyết mã nguồn | đánh giá mã nguồn, code review, khiếm khuyết mã nguồn |
| Sinh mã nguồn | Sinh mã nguồn chất lượng cao theo yêu cầu chức năng, bao gồm xử lý lỗi và điều kiện biên | sinh mã nguồn, tạo mã, triển khai tính năng |
| Phân rã và thực thi tác vụ | Phân rã yêu cầu phức tạp thành các tác vụ nguyên tử, nhóm theo Wave để thực thi | phân rã và thực thi tác vụ, phân rã tác vụ, thực thi theo Wave |
| Lựa chọn công nghệ | Đề xuất tech stack, framework và công cụ phù hợp theo nhu cầu dự án, đồng thời đưa ra baseline runtime và chiến lược phiên bản | lựa chọn công nghệ, tech stack, lựa chọn framework, baseline runtime, chiến lược phiên bản |
| Tạo tài liệu | Sinh tài liệu kỹ thuật, README, tài liệu API, hướng dẫn triển khai và tài liệu vận hành từ mã nguồn | tạo tài liệu, tài liệu API, README, hướng dẫn triển khai, hướng dẫn rollback, tài liệu vận hành |
| Sinh ca kiểm thử | Sinh kiểm thử đơn vị, kiểm thử tích hợp, kiểm thử bảo mật, kiểm thử hiệu năng và kiểm thử tác vụ dài | sinh ca kiểm thử, unit test, ca kiểm thử, kiểm thử bảo mật, kiểm thử hiệu năng, kiểm thử tác vụ dài |
| Đề xuất tái cấu trúc | Phân tích cấu trúc mã nguồn, nhận diện code smell và cung cấp phương án tái cấu trúc | đề xuất tái cấu trúc, tái cấu trúc, code smell, mùi mã nguồn |
| Quản lý bộ nhớ dự án | Thu thập ngữ cảnh và quyết định, tích lũy bộ nhớ dự án xuyên suốt các phiên, và quản trị vòng đời tạo tác công việc (kế hoạch / sổ tay lỗi / đồ thị / tạo tác sinh ra) | quản lý bộ nhớ dự án, bộ nhớ dự án, xuyên phiên, vòng đời tạo tác |
| Phát triển thứ cấp CMS | Toàn chuỗi phát triển thứ cấp PHP+MySQL CMS: phát hiện CMS / phiên bản PHP / quy chuẩn cơ sở dữ liệu / lằn ranh đỏ bảo mật / phát triển plugin / chống đơ tác vụ dài | CMS, EmpireCMS, WordPress, ThinkPHP, tương thích PHP8, phát triển thứ cấp, phát triển plugin, tác vụ hàng loạt, nhập xuất dữ liệu, tạo trang tĩnh |
| Thiết kế Frontend | Thiết kế UI/UX và triển khai frontend: tư duy thiết kế, kiến trúc thông tin, quy chuẩn thị giác, thương hiệu, Banner, biểu tượng, ảnh mạng xã hội, responsive, khả năng tiếp cận, bảo mật, quy chuẩn đặt tên, quy chuẩn thư mục, chất lượng mã, baseline ESLint, tối ưu hiệu năng triển khai, kiểm chứng trình duyệt, polling tiến độ | thiết kế frontend, thiết kế UI, UX, thiết kế tương tác, responsive, hệ thống thiết kế, bảo mật frontend, quy chuẩn đặt tên, quy chuẩn thư mục, ESLint, chất lượng mã, tối ưu hiệu năng, thiết kế thương hiệu, Banner, biểu tượng, ảnh mạng xã hội, thanh tiến độ, trạng thái polling |
| Cơ sở dữ liệu MySQL | Mô hình hóa dữ liệu MySQL, bảo mật SQL, thiết kế chỉ mục, ranh giới giao dịch, chẩn đoán truy vấn chậm, di trú (migration) rollback và an toàn dữ liệu | MySQL, thiết kế cơ sở dữ liệu, SQL, chỉ mục, giao dịch, truy vấn chậm, EXPLAIN, DDL, migration, cấu trúc bảng, tối ưu SQL |
| Kiểm thử chuẩn hiệu năng | Kiểm chứng hiệu năng định lượng: nhận diện bề mặt kích hoạt, đo thời gian xử lý / bộ nhớ / thông lượng, tạo báo cáo điểm nghẽn, so sánh A/B trước và sau tối ưu | kiểm thử hiệu năng, benchmark, kiểm thử chuẩn, phân tích thời gian xử lý, phân tích bộ nhớ, thông lượng, QPS, phân tích điểm nghẽn, so sánh hiệu năng |
| Đồ thị tri thức dự án | Tự động xây dựng đồ thị phụ thuộc cấu trúc mã nguồn cho dự án (nút + cạnh phụ thuộc), tra cứu bao đóng phụ thuộc và phạm vi ảnh hưởng khi sửa đổi / tái cấu trúc / đánh giá xuyên module; chỉ dành cho agent đọc, không tạo biểu đồ trực quan mermaid | đồ thị phụ thuộc, quan hệ module, ai phụ thuộc, phạm vi ảnh hưởng, đồ thị cấu trúc mã nguồn, vẽ đồ thị phụ thuộc, phân tích phụ thuộc, sửa tệp này ảnh hưởng đến tệp nào |

## Cách sử dụng

### Làm quen trong 3 phút

| Bạn muốn làm gì | Cách nói khuyến nghị | Sẽ kích hoạt |
| ------------------ | ------------------------------------------------- | ------------------------------------ |
| Viết một tính năng | "Giúp tôi triển khai API đăng nhập, yêu cầu có kiểm tra tham số và kiểm thử" | Sinh mã nguồn + Sinh ca kiểm thử |
| Sửa một lỗi | "Giúp tôi xác định nguyên nhân lỗi này và đưa ra phương án sửa" | Chẩn đoán Bug |
| Kiểm tra mã nguồn có vấn đề không | "Đánh giá tệp này, tập trung xem bảo mật và hiệu năng" | Đánh giá mã nguồn |
| Phát triển thứ cấp CMS/PHP | "Đây là dự án WordPress/EmpireCMS, giúp tôi thêm một chức năng quản trị" | Phát triển thứ cấp CMS |
| Thiết kế API | "Thiết kế một API xuất đơn hàng, lượng dữ liệu lớn, cần thanh tiến độ" | Thiết kế API + Init-Step-Poll |
| Đổi máy tiếp tục tác vụ lần trước | "Tiếp tục tác vụ lần trước, khôi phục handoff trước" | Quản lý bộ nhớ dự án |
| Làm kèm hai việc cùng lúc | "Triển khai API xuất dữ liệu, tiện thể tạo luôn tài liệu API" | Sinh mã nguồn + Tạo tài liệu |
| Không biết tính năng tên là gì | "Giúp tôi xem đoạn mã này có an toàn không" | Đánh giá mã nguồn (chỉ cần mô tả mục tiêu, không cần nhớ tên) |

> **Khi tác vụ đơn giản**: Nói rõ 「chỉ sửa chỗ này thôi / mức nhẹ」, hệ thống sẽ bỏ qua quy trình nặng để sửa thẳng; chỉ khi xuyên module, liên quan cơ sở dữ liệu, thay thế hàng loạt mới tự động nâng cấp lên cổng kiểm soát đầy đủ (tiêu chí xem mục 「Mức độ → Tập thực thi tối thiểu」 trong `references/routing.md`).

### Nói yêu cầu thế nào cho tiết kiệm công sức nhất

Công thức vạn năng: **Mục tiêu + Ràng buộc + Nghiệm thu**. Càng đầy đủ, càng ít phải hỏi lại.

- ❌ Quá mơ hồ: `帮我把系统优化一下` → Sẽ kích hoạt thăm dò Wayfinder, thống nhất với bạn trước rồi mới bắt tay làm (không sai, nhưng chậm).
- ✅ Trúng đích ngay: `用户列表接口响应超过 2s，帮我定位慢查询并加索引，目标降到 200ms 内` → Khớp `mysql-database` + `performance-benchmark`.
- ✅ Kèm ràng buộc: `给后台加一个导出用户的功能：范围=按筛选条件、格式=CSV、要鉴权+限频、能正确导出 1 万行且带表头`.
- ✅ Kiểu tiện thể: `实现登录接口，并生成单元测试`; `定位这个报错，顺带看看附近代码有没有安全隐患`.
- ✅ Chỉnh sửa hướng dẫn: `刚才那个修复不对，第 12 行的判空应该用 if x is None 而不是 if not x` → Làm lại và chạy lại kiểm chứng.

> Điểm mấu chốt: **Nói mục tiêu chắc chắn hơn nhớ tên**. Không chắc gọi là gì thì cứ mô tả thẳng; nếu không khớp được hệ thống sẽ hỏi bạn một câu, không tự ý dùng nhầm kỹ năng.

### Đầu vào và đầu ra của một lần tương tác (Ví dụ)

**Trong phạm vi bao phủ**

- Đầu vào: `实现登录接口，要参数校验和单元测试`
- Luồng kỹ năng: Định tuyến 「Sinh mã nguồn」+「Sinh ca kiểm thử」→ Step 2 Phương án → Step 3 Triển khai → Step 4 Kiểm chứng
- Đầu ra (báo cáo kết thúc 5 trường, minh họa): `Tác vụ` API đăng nhập + kiểm tra tham số + unit test ｜ `Tình trạng hoàn thành` Sửa 3 tệp, 8 ca kiểm thử đạt ｜ `Quyết định chính` Đặt kiểm tra ở tầng DTO, mật khẩu dùng bcrypt ｜ `Bằng chứng kiểm chứng` `pytest -q` → `8 passed` (kết quả gốc) ｜ `Việc tồn đọng` Chưa làm giới hạn tốc độ (không được yêu cầu)

**Lĩnh vực chưa được bao phủ**

- Đầu vào: `帮我做个微信小程序，WXML 分包 + setData 卡顿`
- Luồng kỹ năng: `--detect` → `VERDICT=GAP` → Gắn nhãn `[DOMAIN-GAP: miniprogram]`
- Đầu ra: Tuyên bố khoảng trống (lĩnh vực này chưa có tiêu chí chuyên biệt, dưới đây dùng tiêu chí chung để thay thế, có thể không khớp quy chuẩn lĩnh vực) + Chọn 1 trong 2 (A Chỉ tuyên bố và tiếp tục / B Thu thập bằng chứng để sinh tiêu chí chuyên biệt)

**Kịch bản ít gặp 1: Phát triển thứ cấp CMS + Tương thích PHP8**

- Đầu vào: `这是帝国CMS 7.5 项目，后台加一个导出订单功能，PHP 8.2 环境，要鉴权`
- Luồng kỹ năng: `cms-development` (phát hiện CMS + ranh giới plugin) → Cổng kiểm soát `php8-compat` → Cổng an toàn (xác thực quyền + ghép chuỗi SQL)
- Đầu ra: Phương án (sửa những tệp nào, cấu trúc bảng có cần thay đổi không) → Triển khai → Bằng chứng cổng kiểm soát (`php -l` đạt toàn bộ, chạy thực tế EXPLAIN cho SQL sinh ra, đường dẫn sao lưu `.bak`) → Báo cáo kết thúc 5 trường
- Tiêu chí: Trang quản trị truy cập được thực tế và xuất thành công; không đạt mục tương thích PHP8 thì không được phép bàn giao

**Kịch bản ít gặp 2: Tiếp tục xuyên phiên**

- Đầu vào: `继续上次的任务，先恢复 handoff`
- Luồng kỹ năng: `project-memory-management` → Step 1.1 Khôi phục bộ nhớ lịch sử (`{PROJECT_ROOT}/.ai-memory/`, Metadata→Body→References, ngân sách token ≈ 1000)
- Đầu ra: Mục tiêu tuyến chính lần trước + vị trí thực thi + trạng thái nghẽn → Tiếp tục từ điểm dừng, không chạy lại phần đã kiểm chứng
- Tiêu chí: Hành động làm tiếp phải khớp với các mục chưa hoàn thành trong `handoff.md`; nếu không khớp phải hiệu chỉnh trước rồi mới làm

### ⚠️ Liếc qua lằn ranh đỏ trước khi bắt tay làm

- **Lĩnh vực không bao phủ**: Nghiên cứu người dùng, lập lịch công số giờ, điều phối container chuyên sâu, cấu hình IDE, quy trình theo dõi lỗi, quét bảo mật chuyên sâu (chỉ nêu giải thích ranh giới).
- **Chỉ bao phủ tầng tiêu chí / vật mang / chuẩn đo lường (không gồm quyết định tổ chức)**: `technical-strategy`, `tech-influence`, `engineering-metrics`.
- **Vùng cấm thực thi**: Ghép chuỗi SQL trực tiếp, dùng Shell ghi tệp tiếng Trung/UTF-8, sửa đổi lan rộng xuyên module, hardcode khóa bí mật, bỏ qua kiểm chứng để bàn giao thẳng, sửa test / nới lỏng assertion để ép nghiệm thu đạt, thử lại khi gặp lỗi thuộc nhóm bảo mật/dữ liệu, tự đoán để điền quy tắc nghiệp vụ, chạy ghi cơ sở dữ liệu qua luồng nhanh, đưa thay đổi xuyên module (≥2) / thay thế hàng loạt (>10 chỗ) qua luồng nhanh.
- **Giới hạn then chốt**: Quy trình được cắt tỉa theo mức độ tác vụ (**Nhẹ / Thông thường / Phức tạp / Dự án lớn**, tập thực thi xem mục 「Mức độ → Tập thực thi tối thiểu」 trong `references/routing.md`); mỗi lần tải tối đa 3 reference phối hợp (**không tính tập tải bắt buộc của Step**); Sub-Agent bị cấm viết/sửa mã nguồn (chỉ làm tìm kiếm thu thập); đánh giá mã nguồn là **chỉ đọc**, không tự động viết lại phần triển khai; các reference chuyên biệt như Laravel / Java / JS không hỗ trợ gọi tường minh bằng `@` (kích hoạt bằng từ khóa); ghi cơ sở dữ liệu / phân quyền / cấu hình production phải đưa phương án và đường dẫn rollback trước; lĩnh vực chưa bao phủ (mini-program / App / Unity, v.v.) phải tuyên bố `[DOMAIN-GAP]` trước, cấm mạo nhận theo láng giềng gần nhất.

> ⚠️ Lằn ranh đỏ không phải lời khuyên: ghép chuỗi SQL trực tiếp / ghi DB mù quáng / bỏ qua kiểm chứng để bàn giao thẳng, nếu vi phạm sẽ bị cổng an toàn chặn và kết quả bàn giao bị coi là không hợp lệ.

### Thứ tự đọc tài liệu

| Tình huống | Xem trước | Xem tiếp |
| -------------------------- | --------------------------------------------------- | ------------------------------------- |
| Chỉ muốn biết cách dùng | Mục 「Làm quen trong 3 phút」 và 「Danh sách kỹ năng con」 trong tệp này | `FAQ.md` |
| Không biết nên dùng kỹ năng nào | Mục 「Danh sách kỹ năng con」 trong tệp này | Bảng định tuyến lĩnh vực / Ma trận ưu tiên trong `references/routing.md` |
| Gặp lỗi, bị kẹt, không hiểu thông báo | `FAQ.md` | Cơ chế dự phòng khi thất bại của `references/*.md` tương ứng |
| Thực thi tác vụ dài / làm tiếp / bàn giao tin cậy | Mục 9 trong `FAQ.md` | `references/task-decomposition-and-execution.md` |
| Muốn sửa quy tắc thực thi của kỹ năng | `SKILL.md` (lối vào mỏng + bảng tải bắt buộc) | `references/*.md` tương ứng |
| Lĩnh vực tác vụ nằm ngoài phạm vi kỹ năng (mini-program / App / Unity) | Mục 「Tự tiến hóa lĩnh vực chưa biết (DOMAIN-GAP)」 trong tệp này | Mục 22: Tự tiến hóa lĩnh vực chưa biết trong `FAQ.md` |
| Muốn biết trước những gì không làm được / lằn ranh đỏ | 「Xem nhanh ranh giới năng lực」 / Mục 2: Vùng cấm thực thi / Mục 6: Ngoài ranh giới trong `FAQ.md` | Cổng an toàn / Phân cấp chiến lược làm rõ trong `references/execution-safety.md` |

### Kết hợp và nâng cao

- **Kết hợp là tự động**: Nói rõ mục tiêu đầy đủ (như "triển khai chức năng xuất dữ liệu và xuất tài liệu API") là hệ thống tự động nối chuỗi (Sinh mã nguồn + Tạo tài liệu), không cần tự gọi tên theo thứ tự.
- **Chỉ diễn đạt tường minh khi muốn kiểm soát chính xác**: ① Gọi tên kiểu tiện thể; ② Dùng nhiều `@` ("`@code-review` đánh giá trước, `@refactoring` tái cấu trúc sau") — chỉ bỏ qua bước khớp định tuyến, không ảnh hưởng việc tải phối hợp.
- **Thứ tự điển hình**: Nhóm đánh giá (Đánh giá mã nguồn / Chẩn đoán Bug) là chỉ đọc, ra báo cáo trước, bạn xác nhận rồi mới chuyển sang tái cấu trúc / sinh mã; nhóm hiệu năng chạy baseline trước rồi mới tái cấu trúc, cấm tuyên bố cải thiện khi không có baseline.
- **Thứ tự phối hợp đầy đủ (20 quy tắc) và ma trận ưu tiên**: Xem mục 「Quy tắc thứ tự phối hợp」 trong `references/routing.md` (tệp này không lặp lại danh sách).

## Tự tiến hóa lĩnh vực chưa biết (DOMAIN-GAP)

Kỹ năng không giả vờ biết tất cả: khi tác vụ rơi vào lĩnh vực chưa có tiêu chí chuyên biệt (mini-program, App di động, Unity, nhúng…), **xác định khoảng trống trước, rồi mới quyết định có phát triển thêm năng lực hay không**.

> 🧩 **Không phát minh lại bánh xe cho lĩnh vực đã có kỹ năng chính thức trưởng thành**: Các nền tảng mini-program (WeChat / Alipay / Douyin, v.v.) đều đã có kỹ năng chính thức hoặc cộng đồng trưởng thành — kỹ năng này **không sinh tiêu chí chuyên biệt cho chúng, không đi theo nhánh tiến hóa mức B ở bảng trên** (không `--scaffold` / không đăng ký), khi khớp sẽ đi theo tuyên bố mức A và hướng dẫn dùng kỹ năng chính thức tương ứng, chỉ bọc lót ở các tiêu chí kỹ thuật chung (bảo mật / kiểm chứng / bàn giao / rollback), tránh xuất hiện hai bộ tiêu chí xung đột nhau trong cùng một lĩnh vực.

**Nhận diện (tự động chạy ở Step 1.2)**: `python scripts/domain_evolve.py --detect "<任务描述>"` → `VERDICT=COVERED | GAP | UNSURE`

- Ba luồng tín hiệu: tuyên bố 「không áp dụng / không bao phủ」 của reference hiện có (tín hiệu cứng) / khớp từ khóa kích hoạt của bảng định tuyến lĩnh vực / từ kỹ thuật trong tác vụ không xuất hiện trong toàn bộ reference
- `GAP` ⇒ gắn nhãn `[DOMAIN-GAP: <domain>]` và liệt kê các tiêu chí còn thiếu; `UNSURE` ⇒ phân xử ngữ nghĩa trước, không đoán
- **Không lấy danh sách từ cố định làm ngưỡng**: các lĩnh vực chưa được ghi trong danh sách từ (như Unity) vẫn sẽ được nhận diện bình thường

**Hai hướng xử lý**:

| | A Chỉ tuyên bố | B Tiến hóa ngay trong cùng phiên |
|---|---|---|
| Làm gì | Thông báo rõ 「Lĩnh vực này chưa có tiêu chí chuyên biệt, dưới đây dùng tiêu chí chung để thay thế, có thể không khớp quy chuẩn lĩnh vực」, tác vụ vẫn tiếp tục bình thường | Tạo bản nháp → thu thập bằng chứng điền nội dung → kiểm tra hợp lệ → đăng ký, phát triển thành reference chuyên biệt |
| Câu lệnh | Không có | `--scaffold <domain> --title <中文名>` → điền tiêu chí → `--validate` → `--register` (dry-run) → `--register --apply` → `--check` |
| Phù hợp với | Vấn đề chỉ gặp một lần | Lĩnh vực xuất hiện lặp đi lặp lại |

**Ràng buộc cứng (chống tiêu chí giả)**:

- Mỗi tiêu chí bắt buộc phải có **neo bằng chứng** (`URL#chương` của tài liệu chính thức hoặc `tệp:số_dòng` của dự án), **không có neo thì không nhận**
- ≥5 tiêu chí + khung bảy phần (Yêu cầu đầu vào / Tiêu chí cốt lõi / Quy trình thực thi / Định dạng đầu ra / Cơ chế dự phòng khi thất bại / Reference liên kết / Danh sách kiểm chứng), `--validate` không đạt thì không được đăng ký
- Bản đầu tiên gắn nhãn `v0.1-provisional`, trước khi đủ 3 tác vụ thực tế không được dùng để bác bỏ phương án của bạn
- Đăng ký mặc định dry-run, có `--apply` mới ghi xuống đĩa; trước khi ghi tạo `.bak`, sau khi ghi đọc lại kiểm tra, `--check` kiểm tra tệp mồ côi / tham chiếu treo / bộ đếm
- Hiện tại chỉ dừng ở mức 「reference chuyên biệt」 (kích hoạt bằng từ khóa); muốn có kỹ năng con `@` cần nâng cấp riêng, không tự động mở rộng bề mặt gọi
- Không sửa `hooks/`, các assertion và baseline chấm điểm

**Ranh giới**: Tiêu chí chỉ lấy từ quy chuẩn công khai và mã thực tế của dự án thật; khi không có nguồn thu thập bằng chứng chỉ tuyên bố khoảng trống, không bịa đặt quy chuẩn lĩnh vực.

## Cách mở rộng kỹ năng con

Ba cách mở rộng, chọn từ chi phí thấp đến cao:

| Cách thức | Áp dụng khi | Sản phẩm tạo ra | Điểm đăng ký | Cách kích hoạt |
|---|---|---|---|---|
| ① Bổ sung reference hiện có | Lĩnh vực đã có tệp, chỉ thiếu tiêu chí | Sửa `references/<name>.md` | Không có (đã có trong sổ đăng ký) | Không đổi |
| ② Thêm mới reference chuyên biệt | Lĩnh vực mới, kích hoạt bằng từ khóa là đủ | `references/<domain>.md` | Bảng định tuyến lĩnh vực +1, ánh xạ chuyên biệt +1, đồng bộ bộ đếm | Từ khóa |
| ③ Thêm mới kỹ năng con chính thức | Cần gọi tên bằng `@<domain>` | Giống ② | Toàn bộ ② + Chỉ mục kỹ năng con +1 + Bảng kỹ năng con README +1 + Bộ đếm kỹ năng con 19→20 | `@` + từ khóa |

### Tự động sinh (khuyên dùng trước, chỉ tới mức ②)

```bash
python scripts/domain_evolve.py --scaffold <domain> --title <中文名>   # 生成骨架
# 取证填充：每条判据带锚（官方文档 URL#章节 / 项目 文件:行号）
python scripts/domain_evolve.py --validate <domain>                  # 不过则回填
python scripts/domain_evolve.py --register <domain>                  # dry-run 预览
python scripts/domain_evolve.py --register <domain> --apply          # 落盘（写前 .bak）
python scripts/domain_evolve.py --check                               # 孤儿/悬空/计数
```

**Nâng cấp lên mức ③ bắt buộc phải bổ sung thủ công hai chỗ đăng ký** (Chỉ mục kỹ năng con + Bảng kỹ năng con trong README) — không tự động hóa, vì việc này mở rộng bề mặt gọi, sẽ ảnh hưởng đến ma trận ưu tiên và thứ tự phối hợp.
### Danh sách kiểm tra khi thêm thủ công (tích từng mục, thiếu một mục sẽ thành tệp mồ côi hoặc tham chiếu treo)

1. **Đặt tên**: Định danh tiếng Anh `^[a-z][a-z0-9-]{2,30}$` (khớp với danh sách cho phép của script); tệp `references/<định-danh>.md`; tên tiếng Trung 3-5 ký tự
2. **Bộ khung 7 phần**: Yêu cầu đầu vào / Tiêu chí cốt lõi (≥5, mỗi mục kèm neo bằng chứng) / Quy trình thực thi (phải xuất hiện `Step 2/3/4`) / Định dạng đầu ra / Cơ chế hoàn tác khi thất bại / reference liên quan / Danh sách kiểm tra xác minh
3. **Đánh dấu phiên bản đầu**: Đầu văn bản `> Phiên bản: 0.1-provisional ｜ Nguồn bằng chứng: … ｜ Tác vụ đã xác minh: 0`
4. Thêm 1 dòng vào mục "Chỉ mục kỹ năng con" trong `references/routing.md` (chỉ áp dụng cho mức ③)
5. Thêm 1 dòng vào mục "Bảng định tuyến lĩnh vực" trong `references/routing.md` (Tín hiệu kích hoạt / Ưu tiên hàng đầu / Phối hợp / Ranh giới định tuyến)
6. Thêm 1 dòng vào mục "Ánh xạ reference chuyên đề" trong `references/routing.md`
7. Thêm 1 dòng vào mục "Danh sách kỹ năng con" trong `README.md` (chỉ áp dụng cho mức ③) + **đồng bộ toàn bộ số lượng đếm**: tìm kiếm giá trị cũ và thay thế **tất cả các vị trí xuất hiện** (`19 kỹ năng con`, `tổng cộng 46 tệp md`), không chỉ sửa mỗi dòng tiêu đề bảng
8. Ghi chú cuối bảng "Ánh xạ reference chuyên đề" trong `routing.md` là "Chuyên đề gồm N tệp" phải đồng bộ cùng chuẩn thống kê với "N reference chuyên đề" trong README

Biến động số lượng theo từng mức (lấy hiện trạng 19 kỹ năng con / 25 chuyên đề / 46 md làm mốc cơ sở):

| Mức | Số kỹ năng con | Số chuyên đề | Tổng số md |
|---|---|---|---|
| ② Thêm reference chuyên đề mới | 19 (không đổi) | 25 → 26 | 46 → 47 |
| ③ Thêm kỹ năng con chính thức mới | 19 → 20 | 25 (không đổi) | 46 → 47 |

> Số lượng đếm là tiêu chí cứng của `--check`: khai báo không khớp với đĩa sẽ FAIL ngay lập tức, vì vậy đừng để bước 7 và bước 8 "bổ sung sau".

### Nghiệm thu (tất cả đều xanh mới tính là mở rộng hoàn tất)

| Lệnh | Kỳ vọng |
|---|---|
| `python scripts/domain_evolve.py --check` | `CHECK=PASS`, không có tệp mồ côi / tham chiếu treo, số lượng đếm khớp nhau |
| `python hooks/step_ref_check.py` | `✅ 全部匹配` (Khớp toàn bộ), EXIT=0 |
| `python scripts/domain_evolve.py --validate <domain>` | `VALIDATE=PASS` (mức ② / ③) |
| Tác vụ thực tế E2E | Chạy thông một tác vụ thực tế thuộc lĩnh vực đó, kèm bằng chứng (đầu ra lệnh / ảnh chụp màn hình / chỉ số dung lượng) |

### Phản mẫu (sẽ bị cổng kiểm soát từ chối hoặc để lại rủi ro tiềm ẩn)

- Chỉ viết giới thiệu mà không viết tiêu chí → `--validate` kết luận `<5 tiêu chí` và từ chối tiếp nhận
- Tiêu chí không có neo bằng chứng → từ chối tiếp nhận (ngăn mô hình đưa ký ức tự suy diễn vào kho)
- Sao chép quy chuẩn lĩnh vực lân cận mà không ghi rõ khác biệt → tối thiểu phải xếp vào mức A và tuyên bố "thay thế bằng tiêu chí chung, có thể không phù hợp quy chuẩn lĩnh vực"
- Đã thêm `@` nhưng chưa đưa vào chỉ mục kỹ năng con → không gọi tới được, tương đương không tồn tại
- Sửa sót số lượng đếm → `--check` báo "khai báo N / thực tế M" và FAIL
- Đặt trực tiếp bản nháp vào `references/` → bị tính vào tổng số md và bị coi là tệp mồ côi; bản nháp chỉ được đặt trong `references/.drafts/`

## Tự động bảo vệ bằng Hooks (tùy chọn, nâng cao; phải tùy chỉnh thích ứng theo runtime của bản thân)

> **Không dùng ngay được khi cài đặt**: phải triển khai / tích hợp theo runtime của bản thân mới có hiệu lực. Tổng cộng 28 hook rào chắn tùy chọn (PreToolUse 9 + PostToolUse 18 + PreCompact 1), dùng **hợp tập tên công cụ khớp mẫu (matcher)** trên đa IDE, tự động khớp sau khi tích hợp.
>
> **Quy chuẩn thư mục**: dưới `hooks/` có tổng cộng **31 tệp `.py`** ＝ 28 hook đã đăng ký + `install_hooks.py` (trình cài đặt) + `ledger_common.py` (thư viện dùng chung) + `step_ref_check.py` (trình kiểm tra số bước, được `step_ref_guard` gọi). Con số "28" chỉ số lượng đăng ký, không bằng số tệp trong thư mục.

Bao phủ các hạng mục chốt chặn cơ học: sao lưu, lint, tương thích PHP8, bảo mật / che giấu dữ liệu nhạy cảm, UTF-8, mã gỡ lỗi sót lại, `SELECT *`, ảnh chụp nén ngữ cảnh, chặn lập kế hoạch, chặn trước khi ghi vào thư mục được bảo vệ, kiểm tra tổng hợp trước khi ghi, chặn gửi dữ liệu ra ngoài, truy hồi / kiểm tra trùng lặp lỗi từng gặp, phạm vi ảnh hưởng trên đồ thị, lưu trữ nhật ký vết, tính nhất quán tham chiếu số bước.

### Điểm thiết kế trọng yếu (mỗi mục đều có thể tra cứu căn cứ trong `hooks/*.py`)

| # | Điểm thiết kế trọng yếu | Căn cứ |
| - | - | - |
| 1 | **Chặn trước khi ghi là kênh truyền đạt mạnh nhất** — stdout trần của PostToolUse không truyền ngược về Agent (`hookSpecificOutput.additionalContext` JSON của nó có thể truyền đạt), chỉ có `exit 2` của PreToolUse mới truyền ngược được **lý do từ chối**; do đó các kiểm tra "bắt buộc từ chối" sẽ chạy ở giai đoạn trước khi ghi | `hooks/precheck_on_write.py:3-7`, `step_ref_guard.py:56-62` |
| 2 | **Mẫu kết hợp để giảm báo động giả** — hạng mục bảo mật yêu cầu "hàm nguy hiểm **VÀ** nguồn đầu vào từ người dùng" xuất hiện đồng thời mới bắt lỗi; `replace_in_file` chỉ rà soát đoạn `new_str` | `precheck_on_write.py:47-50`, `:19-23` |
| 3 | **Gặp lỗi đều cho qua** — mọi ngoại lệ / thiếu thư viện phụ thuộc / trình thông dịch không khả dụng → `exit 0` trong im lặng, tuyệt đối không chặn nhầm | Thoát sớm `except → return 0` ở các script |
| 4 | **Chuỗi dò tìm phụ thuộc, không gán cứng đường dẫn** — PHP phân giải theo `PHP_BIN` → biến môi trường đa phiên bản → thư mục ứng viên trên 3 nền tảng × thứ tự phiên bản giảm dần; Java dùng `javac` và chỉ nhận lỗi cú pháp trong danh sách cho phép | `lint_on_write.py:20-39`, `:6-9` |
| 5 | **Chống phần mềm diệt virus chặn nhầm** — tên hàm nguy hiểm / từ nhạy cảm đều được tạo bằng cách nối chuỗi, đồng thời chống việc "hook tự chặn chính mình khi được ghi lại" | `precheck_on_write.py:31-32`, `secret_scan.py:13-15` |
| 6 | **Một bộ cấu hình dùng đa IDE** — hợp tập tên công cụ matcher (`write_to_file\|replace_in_file\|Write\|Edit`); dò tìm công cụ đang dùng qua 5 nguồn bằng chứng; lũy đẳng chỉ thêm không xóa; từ chối ghi kép đối với "thư mục cài đặt skill / chính bản mẫu" | `scripts/hooks.json:2`, `scripts/init_deploy.py` |

**Hạ cấp im lặng (không chủ động thông báo, đối chiếu theo đây khi gỡ lỗi)**: các kiểm tra sau khi thiếu phụ thuộc / không có mục cần xử lý sẽ `exit 0` và không in phản hồi — `graph_impact` (thiếu bộ 3 đồ thị hoặc không có nút thượng nguồn), `step_ref_guard` (không có tham chiếu treo; khi thiếu trình kiểm tra thì không chặn không báo), `errors_recall_guard` (thiếu chỉ mục hai sổ), `memory_prune` (không có gì để lưu trữ hoặc không phân giải được gốc bộ nhớ), `errors_dup_guard` (thiếu chỉ mục); không chặn thao tác ghi, xem đầu mối kiểm tra lỗi tại `FAQ.md` mục 15.

**Lưu vết chỉ ghi ra stderr (không truyền tới Agent, khi gỡ lỗi xem nhật ký hook của máy chủ)**: fail-open tầng cao nhất của `cmd_hygiene_guard` / `measure_advisor`, lỗi phân tích tải trọng của `ledger_common.note_failopen`, lỗi sao lưu của `backup_on_write` (các ngoại lệ còn lại vẫn fail-open); khi bản thân trình kiểm tra `step_ref_guard` thất bại (rc=3) còn truyền thêm thông báo "lần này chưa kiểm định (không phải đã đạt)" qua `additionalContext`.

**Ranh giới bao phủ (các dạng máy chủ chưa bao phủ, cần đối chiếu trước khi tích hợp)**: hợp tập matcher gồm `write_to_file｜replace_in_file｜Write｜Edit｜MultiEdit｜NotebookEdit｜str_replace_editor｜create_file｜delete_file｜edit_file` + nhóm lệnh shell; các trường được chuẩn hóa thống nhất qua `ledger_common.tool_input_of` — đường dẫn nhận `filePath/file_path/path/target_file/notebook_path/file`, nội dung nhận `content/new_string/new_str/newText/new_text/text/fileText/code_edit` và `edits[]` của `MultiEdit`. Vẫn **chưa bao phủ**: `apply_patch` (cả đoạn diff, không có đường dẫn từng tệp), quét nội dung `.ipynb` (các hook theo đường dẫn có hiệu lực, hook theo nội dung không quét). Đường dẫn tương đối khi CWD của máy chủ ≠ gốc dự án sẽ bị bỏ qua theo nhánh "đọc đĩa thất bại".

### Ma trận năng lực

| Chiều năng lực | Quy mô bao phủ | Hook |
| - | - | - |
| Chặn trước khi ghi | 4 loại kiểm tra cấp độ nội dung (cú pháp PHP / mã gỡ lỗi sót lại / tổ hợp bảo mật / quy chuẩn ngôn ngữ), trúng điều kiện sẽ `exit 2` từ chối ghi và trả về lý do | `precheck_on_write` |
| Lưới hoàn tác | Tự động tạo `.bak` trước khi sửa đổi, giữ lại 10 phiên bản gần nhất (`.bak` + `.bak.1`…`.bak.9`); nội dung giống nhau thì bỏ qua, tệp mới không sao lưu, miễn trừ 8 loại thư mục, có hiệu lực với 35 loại tên tệp (30 loại phần mở rộng gồm `.htaccess` + 5 tệp bắt đầu bằng dấu chấm/không phần mở rộng bổ sung; gồm các bản kê phụ thuộc như `.lock`/`.toml`/`.gradle`/`.mod`); việc xoay vòng/sao chép cùng một tệp và ghi sổ ERR·SUC chạy qua khóa sidecar liên tiến trình (không lấy được khóa thì hạ cấp thành không khóa); tệp >10MB bỏ qua sao lưu và cảnh báo (`[BACKUP-WARN]`) | `backup_on_write`, `errors_recall_guard` |
| Bảo vệ ranh giới | Từ chối ghi vào 4 thư mục được bảo vệ (`uploads` / `backup` / `vendor` / `node_modules`); trước khi sửa thư mục lõi yêu cầu phải tồn tại `*_plan.md` đang tiến hành (mặc định 7 thư mục lõi / 15 thư mục loại trừ / 9 phần mở rộng, có thể ghi đè bằng env) | `guard_dirs`, `plan_guard` |
| Tự kiểm tra cú pháp | 3 ngôn ngữ: PHP `php -l` / Java `javac` (lọc theo danh sách cho phép) / Python `compile()` (không tạo tệp sản phẩm) | `lint_on_write` |
| Quét tương thích | PHP 8.x 3 loại (thẻ ngắn / khóa mảng trần / `each`·`create_function`·`get_magic_quotes_gpc`, bỏ qua hằng số viết hoa toàn bộ); Java 10 tính năng phiên bản phán đoán theo phiên bản mục tiêu, không dò ra thì giữ im lặng | `php8_compat`, `java_compat` |
| Quét bảo mật | PHP 5 quy tắc + Java 7 quy tắc (giải tuần tự hóa nguyên bản / thực thi lệnh / ghép chuỗi SQL / XXE / băm yếu / mã hóa yếu / rò rỉ stack trace) | `security_scan` |
| Chặn gửi dữ liệu ra ngoài | Phát hiện trước khi ghi tổ hợp "lệnh gọi gửi ra ngoài **VÀ** nguồn nhạy cảm", bao phủ PHP / Python / JS·TS / Java / Go / Shell | `egress_scan` |
| Tiêm mã SQL (SQL Injection) | 7 mẫu rủi ro × 14 phần mở rộng × 5 ngôn ngữ; gồm từ khóa rủi ro cao của MySQL (`LOAD DATA` / `INTO OUTFILE` / `GRANT`); bỏ qua 4 loại với 10 mẫu an toàn | `sql_injection_check` |
| CMS / Framework | 37 quy tắc = 18 quy tắc tiêm mã SQL của CMS/framework + 7 quy tắc đặc thù framework + 12 quy tắc rủi ro chung, bao phủ 17 hệ sinh thái (EmpireCMS / DedeCMS / Discuz / WordPress / PHPCMS / Drupal / Joomla / ThinkPHP / CI / Laravel / Yii / Symfony / Typecho / ZBlog / Emlog / PDO / mysqli) | `cms_risk_check` |
| Che giấu dữ liệu nhạy cảm | Thông tin xác thực dạng bản rõ gán cứng (10 nhóm biến thể tên thông tin xác thực) + ghi log / tệp có chứa biến nhạy cảm | `secret_scan` |
| Mã gỡ lỗi sót lại | 4 họ ngôn ngữ (PHP `var_dump`·`print_r`·`die`; JS·TS `console.log`; Java·Kotlin `System.out.print*`·`printStackTrace`; Laravel·Symfony `dd`·`dump`), 18 phần mở rộng, bỏ qua `tests/` | `debug_residue` |
| Lỗ hổng phụ thuộc | Thay đổi tệp phụ thuộc thuộc 7 hệ sinh thái (npm / yarn / pnpm · pip · composer · Go · Maven / Gradle · Ruby) sẽ nhắc ngay lệnh `audit` tương ứng | `dep_scan` |
| Vòng khép kín học tập | Truy hồi hai sổ (sổ phản diện `[ERR-RECALL]` / sổ chính diện `[SUC-RECALL]`, hạn mức 3 mục mỗi sổ); sổ phản diện dựa theo tái diễn (RC≥3 + Tasks≥2 + 30 ngày), sổ chính diện dựa theo tái sử dụng (hit_count≥3) để đưa ra đề xuất thăng cấp; không chặn luồng, không tự động ghi tệp (quyết định thăng cấp do Agent tự đánh giá) | `capture_learning`, `errors_recall_guard` (hai sổ), `errors_dup_guard`; `recurrence_promote` (CLI thủ công, không gắn nhắc nhở tự động) |
| Chốt chặn đồ thị | Sau khi viết mã sẽ đính kèm tóm tắt phụ thuộc thượng nguồn 2 bước nhảy (≤5 tệp / quá thời gian 15s); đủ bộ 3 tệp mới truy vấn, `--no-rebuild` tuyệt đối không dựng lại, không có thượng nguồn thì im lặng | `graph_impact` |
| Ngữ cảnh và vệ sinh | Ghi ảnh chụp điểm kiểm tra trước khi nén; lưu trữ nhật ký vết quá hạn (chỉ di chuyển không xóa); tự động chạy kiểm tra nhất quán số bước sau khi sửa tài liệu skill; `select_star`, `utf8_check` | `handoff_snapshot`, `memory_prune`, `step_ref_guard` |

### Quan hệ giữa ba tệp hooks (nguồn / bản nháp bổ sung / sản phẩm cài đặt)

Cả ba đều nằm trong **`scripts/`** (cùng thư mục với bên tiêu thụ duy nhất `scripts/init_deploy.py`); `hooks/` chứa các script hook lúc chạy cùng các phụ thuộc của chúng (`ledger_common.py`, `step_ref_check.py`) và trình cài đặt `install_hooks.py`, các công cụ thủ công khác nằm trong `scripts/`.

| Tệp | Phân loại | Tác dụng |
| -------------------------- | ---------------------------- | ------------------------------------------------------------------------------------------------ |
| `hooks.json` | Bản mẫu chính (nguồn, viết tay) | Định nghĩa đầy đủ 28 hook bảo vệ; biến giữ chỗ `{{PYTHON_BIN}}` / `{{HOOKS_DIR}}` được runtime hoặc trình triển khai thay thế; **không chứa** đoạn `UserPromptSubmit` |
| `hooks.capture-draft.json` | Bản nháp bổ sung (nguồn, tùy chọn) | Cùng một mục `capture_learning.py` + thêm một mục `UserPromptSubmit` (`--mode correction`, bắt các mẫu câu sửa lỗi của bạn). Vì không phải mọi IDE đều hỗ trợ tên sự kiện này nên **tách riêng để opt-in** |
| `hooks.installed.json` | Sản phẩm cài đặt (tạo tự động, không sửa tay) | Cấu hình có thể nạp được sau khi các biến giữ chỗ đã được thay bằng đường dẫn thật; mỗi lần `--apply` sẽ ghi đè lại; đã được loại trừ trong `.gitignore` |

### Triển khai khởi tạo một chạm (Tuyến 2: ba câu lệnh)

> Chỉ có một lộ trình duy nhất: Step 1 chạy thử → Step 2 triển khai thực tế → Step 3 xác minh. Mọi thứ ngoài ba bước này đều là tài liệu tham khảo.

**Step 0 Điều kiện tiên quyết (Agent tự động dò tìm, bạn không cần thao tác)**: **Python ≥3.8** (phụ thuộc runtime duy nhất của bước này cùng hooks, đồ thị và kiểm tra số bước):

- Agent **thực thi thực tế** trước để dò `py -3` → `python` → `python3` (dùng `-c "import sys;print(sys.executable)"` để nhận diện bí danh giả của Windows Store), trúng lệnh nào thì lấy làm `PYTHON_BIN`.
- Không phát hiện thấy → **thông báo trước, sau khi được bạn đồng ý mới tự động cài đặt** (không cài âm thầm): Windows `winget install -e --id Python.Python.3.12 --scope user` / macOS `brew install python@3.12` / Debian·Ubuntu `sudo apt-get install -y python3` / RHEL·Fedora `sudo dnf install -y python3` / Alpine `sudo apk add python3`; cài xong tự động kiểm tra lại.
- Cài đặt thất bại hoặc bạn không cài → bỏ qua triển khai hooks và đồ thị, **phần lõi của skill không bị ảnh hưởng** (các kiểm tra tương ứng lùi về thực thi thủ công theo nội dung chính).

**Step 1 Chạy thử (mặc định dry-run, không ghi bất kỳ tệp nào)**:

```bash
python scripts/init_deploy.py
```

Xem danh sách "Công cụ × Phạm vi" và kết quả kiểm tra `*.py` trong đầu ra; nếu thiếu script sẽ báo lỗi trực tiếp và không ghi xuống đĩa.

**Step 2 Triển khai thực tế**:

```bash
python scripts/init_deploy.py --apply
```

Tạo `.bak` trước khi ghi, chỉ thêm không xóa, xung đột trùng tên mặc định bỏ qua (chỉ thay thế khi có `--allow-overwrite`).

**Step 3 Xác minh (cả hai mục đều đạt mới tính là tích hợp hoàn tất)**:

```bash
python scripts/init_deploy.py --json
```

① `installed` của công cụ mục tiêu ≥ 1, và trong `skipped` không có "thiếu script"; ② Sửa bừa một tệp, xác nhận có sinh ra `.bak` (chứng tỏ hook sao lưu đã có hiệu lực).

**Step 4 Hoàn tác khi thất bại**: Lấy tệp `cfg.bak` cạnh cấu hình ghi đè lại tệp gốc, hoặc xóa tham chiếu trong cấu hình hooks của IDE; script không bị xóa, có thể cài lại bất cứ lúc nào.

**Tham số nâng cao (lần đầu không cần xem)**:

```bash
python scripts/init_deploy.py --scope both --apply     # 作用域 project（默认）/ user（⚠️ 影响所有项目）/ both
python scripts/init_deploy.py --tools codebuddy,trae --apply
python scripts/init_deploy.py --root D:/proj --apply --copy-to-project
python scripts/init_deploy.py --root D:/proj --apply --copy-to-project --copy-rel .myide/hooks
python scripts/init_deploy.py --events PreToolUse,PostToolUse --apply   # 运行时因未知事件名加载失败时裁剪
```

**Căn cứ dò tìm (trúng bất kỳ nguồn nào trong 5 nguồn bằng chứng thì coi là "đang dùng")**: `exe` (tệp thực thi ở vị trí cài đặt phổ biến)｜`cmd` (tên lệnh trong PATH)｜`data` (thư mục dữ liệu ứng dụng)｜`user_cfg` (tồn tại điểm đặt cấu hình cấp người dùng)｜`proj_cfg` (tồn tại điểm đặt cấu hình cấp dự án). Công cụ tích hợp sẵn: CodeBuddy CN, Trae (Trae CN), Cursor, Claude Code, Windsurf; đa nền tảng, không gán cứng bất kỳ đường dẫn máy nào (tất cả đều mở rộng qua `%VAR%` / `~`); công cụ không dò ra → không ghi.

**Lệnh này sẽ làm gì**: ① Dò tìm công cụ đang dùng + điểm đặt cấu hình + kiểm tra từng `*.py` theo tham chiếu trong `hooks.json` (thiếu mục nào báo lỗi ngay và không ghi xuống đĩa); ② Tạo danh sách điểm đặt "Công cụ × Phạm vi" theo `--scope` rồi gộp ghi một cách lũy đẳng (một mục tiêu thất bại không ảnh hưởng các mục tiêu khác); ③ Đọc lại từng mục tiêu để kiểm tra JSON hợp lệ + từng script mà command trỏ tới đều tồn tại.

**Đảm bảo an toàn**: mặc định dry-run; có `--apply` mới ghi; tạo `.bak` trước khi ghi; chỉ thêm không xóa; xung đột trùng tên mặc định bỏ qua (chỉ thay thế khi có `--allow-overwrite`); `--scope user|both` sẽ nhắc "ảnh hưởng mọi dự án của người dùng này"; tự động từ chối ghi nếu gốc dự án nghi là thư mục cài đặt skill, hoặc cấu hình mục tiêu trùng tệp với bản mẫu skill. Khi không dò được công cụ nào vẫn sinh ra `hooks.installed.json`, tích hợp thủ công theo Cách B là được.

**Chỉ dùng khi không thể ghi tự động (Tuyến 3 tích hợp thủ công)**:

Ở Step 2 nếu do quyền hạn hoặc IDE không hỗ trợ nên không thể ghi cấu hình, hãy tích hợp theo một trong hai cách dưới đây; sau khi tích hợp xong vẫn xác minh theo Step 3 như cũ.

- **Cách A (Thay thế biến giữ chỗ, phù hợp với IDE hỗ trợ thay thế biến)**: đưa `hooks.json` vào runtime, đặt biến môi trường `PYTHON_BIN` (đường dẫn trình thông dịch) và `HOOKS_DIR` (thư mục script hook, có thể trỏ tới `hooks/` đi kèm skill hoặc `.codebuddy/hooks/` của dự án bạn), thay thế biến giữ chỗ khi nạp.
- **Cách B (Tiền xử lý bằng trình cài đặt, khuyến nghị cho đa nền tảng)**: chạy `python hooks/install_hooks.py` (có thể thêm `--python-bin` / `--hooks-dir`, hoặc đặt biến môi trường cùng tên) để sinh ra `hooks.installed.json`, nạp trực tiếp tệp này; `--in-place` ghi đè tại chỗ (tự động sao lưu `.bak`). Khi đổi máy / đổi dự án chỉ cần chạy lại.

> Khai báo điểm đặt nền tảng tập trung tại `scripts/platforms.json` (nguồn dữ liệu duy nhất của trình dò tìm, khi thiếu hoặc không hợp lệ sẽ **từ chối khởi động**, mã thoát 2, không hạ cấp im lặng thành bảng rỗng): ghi lại đường dẫn dò tìm / điểm đặt cấu hình hooks / thư mục nạp skill và quy ước đặt tên / sổ đăng ký nền tảng của từng công cụ, đánh dấu độ tin cậy cho từng trường (`measured` / `documented` / `candidate` / `unknown`). **Tệp này chỉ mang tính khai báo, không tự động cài đặt skill, không ghi vào bất kỳ sổ đăng ký nền tảng nào**. Có thể dùng `--platforms <đường-dẫn>` để chỉ định khai báo bên ngoài.

> hooks là rào chắn chứ không phải vật thay thế kiểm định: tính đúng đắn động / nghiệp vụ (chạy thực tế, đầu cuối đến đầu cuối) vẫn bắt buộc Agent xuất bằng chứng tường minh; bị chặn tức là chưa vượt qua tuyến phòng thủ đó, nghiêm cấm vượt rào; khi runtime không tích hợp hooks thì lùi về thực thi thủ công theo nội dung chính. Khắc phục sự cố xem `FAQ.md` mục 15.

> Tên công cụ của các công cụ lập trình không thống nhất, khuyến nghị khi dùng tính năng hook hãy tự tùy chỉnh thích ứng riêng theo công cụ AI bạn đang sử dụng.

### Danh sách tự kiểm tra tích hợp (tích hết là hoàn tất)

| # | Hạng mục kiểm tra | Tiêu chí đạt | Không đạt thì xem ở đâu |
|---|---|---|---|
| 1 | Python khả dụng | `python -V` ≥3.8, và không phải bí danh giả của Windows Store | `FAQ.md` mục 15 |
| 2 | Cấu hình đã được ghi | Trong `init_deploy.py --json`, công cụ mục tiêu có `installed ≥ 1` | `FAQ.md` mục 15; chạy lại Step 1 để xem báo lỗi |
| 3 | Hook có hiệu lực | Sau khi sửa tệp có sinh ra `.bak` | Như trên; hoặc xóa tham chiếu rồi chạy lại Step 2 |
| 4 | Không chặn nhầm | Ghi tệp bình thường không bị từ chối | Sửa lại theo lý do từ chối; nếu xác nhận là báo động giả có thể dùng `hook-allow` để miễn trừ |
| 5 | Tài liệu và triển khai khớp nhau | `python scripts/selfcheck.py` xuất ra `docs=PASS version=PASS` | Sửa theo gợi ý ở dòng `[FAIL]` |

> Việc tích hợp là tùy chọn: chỉ đi theo Tuyến 1 cũng hoàn toàn dùng được, chỉ là thiếu sao lưu tự động và tự kiểm tra cú pháp.

### Tự kiểm tra (một câu lệnh)

```bash
python scripts/selfcheck.py            # 汇总
python scripts/selfcheck.py --verbose  # 附 28 条钩子明细
```

Xuất kết quả theo từng phân đoạn (`docs` / `version` / `hooks` / `silent` / `probe` / `contract`), bất kỳ đoạn nào `FAIL` tức là tài liệu và phần triển khai đã bị lệch nhau:

| Phân đoạn | Ý nghĩa | Xử lý khi FAIL |
|---|---|---|
| `docs` | Đối chiếu số lượng hook / số kỹ năng con / số references với khai báo trong README | Lấy `scripts/hooks.json`, bảng kỹ năng con, thư mục `references/` làm nguồn chân lý, sửa tài liệu |
| `version` | Frontmatter của `SKILL.md` và dòng phiên bản trong README/FAQ có bằng nhau không | Sửa cả ba nơi thành cùng một số phiên bản |
| `hooks` | 28 script đã đăng ký có tồn tại không, cú pháp có phân tích được không, phụ thuộc có đủ không | Thiếu script thì bổ sung tệp trước; lỗi cú pháp thì sửa theo số dòng |
| `silent` | Số lượng hook sẽ im lặng cho qua khi thiếu phụ thuộc (nguyên tắc thiết kế, không phải lỗi) | Muốn biết cụ thể là những mục nào thì thêm `--verbose` |
| `probe` | Dùng mẫu tạm thời để xác minh "đã cài rồi có thật sự có hiệu lực không" (PASS/n/m; có thể bỏ qua bằng `--no-probe`) | Số lần trúng không khớp ⇒ hook tương ứng đã bị cho qua trong im lặng, kiểm tra phán đoán của script đó |
| `contract` | Tự kiểm tra khế ước JSON đầu ra (`hookSpecificOutput.additionalContext`) | Khế ước không khớp ⇒ cảnh báo sẽ không truyền được tới Agent, sửa kênh đầu ra trước |

> Script này chỉ đọc, không tích hợp vào runtime; nó biến "thất bại trong im lặng" từ hành vi ẩn thành danh sách liệt kê được, khi gỡ lỗi hãy chạy nó trước tiên.
### Nền tảng tương thích (Đa IDE)

Đây là năng lực ở **tầng khớp nối (matcher)**, không đồng nghĩa với việc dùng được ngay (out-of-the-box): trước tiên cần hoàn tất tích hợp và điều chỉnh môi trường theo runtime của chính bạn, sau đó chỉ cần tên công cụ nằm trong một họ nào đó ở bảng dưới đây là sẽ được tự động khớp. Khi tên công cụ khác, chỉ cần dùng `|` bổ sung vào `matcher` là được, không cần sửa script.

| Nền tảng | Họ tên công cụ | matcher | Vị trí triển khai / Ghi chú |
| ----------------------- | ---------------------------------------------- | --------- | ---------------------------------------------------------------------- |
| **CodeBuddy CN** | `Write` / `Edit` (4.x: `write_to_file` / `replace_in_file`; phía lệnh: `PowerShell`) | ✅ Đã bao phủ | `~/.codebuddy/settings.json` hoặc `~/.codebuddycn/settings.json` (đo thực tế đều có khóa `hooks`) |
| **Trae / Trae CN** | `Write` / `Edit` | ✅ Đã bao phủ | Đo thực tế `~/.trae-cn/hooks.json`; `~/.trae/hooks.json` làm ứng viên dự phòng |
| **Cursor** | `Write` / `Edit` | ✅ Đã bao phủ | Đã xác nhận qua mã nguồn / lịch sử |
| **Qoder CN** | `write_to_file` / `replace_in_file` | ✅ Đã bao phủ | Đo thực tế `~/.qoder-cn/settings.json`; tài liệu chính thức `~/.lingma/settings.json` làm ứng viên dự phòng |
| **WorkBuddy** | `write_to_file` / `replace_in_file` | ✅ Đã bao phủ | Đo thực tế `~/.workbuddy/settings.json` (có khóa `hooks`) |
| **Claude Code** | `Write` / `Edit` / `Bash` / `UserPromptSubmit` | ✅ Đã bao phủ | Đầy đủ sự kiện nhất; `UserPromptSubmit` là tùy chọn |
| **Codex / Gemini CLI / OpenClaw** | `Bash` / nhóm lệnh | ✅ Đã bao phủ | Họ nhóm lệnh |
| **Họ Windows PowerShell** | `PowerShell` / `powershell` | ✅ Đã bao phủ | Host có tên công cụ nhóm lệnh là `PowerShell` (như CodeBuddy Windows); 4 guard phía lệnh (`cmd_hygiene_guard` / `capture_learning` / `step_ref_guard` / `measure_advisor`) được kích hoạt dựa trên tên này |
| **Cline / Roo Code** | `write_to_file` / `replace_in_file` | ⚠️ Chỉ cùng họ tên công cụ | Chạy ký sinh trên VS Code; đo thực tế không có vị trí hooks dạng tệp (cấu hình nằm trong `globalState.json` của extension), cần tích hợp thủ công hoặc không áp dụng |
| **Windsurf** | `write_file` / `edit_file` | ⚠️ Cần bổ sung | Bổ sung `write_file \| edit_file` vào matcher |
| **Zed / Continue** | Tùy cấu hình / extension | ⚠️ Chờ xác nhận | Bổ sung sau khi xác nhận tên công cụ |
| **Aider** | Cơ chế riêng của CLI | ❌ Không áp dụng | Đi theo hook có sẵn / lớp bọc (wrapper), không nằm trong phạm vi matcher |

**Bổ sung nền tảng chưa liệt kê**: Chỉnh sửa từng chuỗi matcher trong `hooks.json`, dùng `|` gộp thêm tên công cụ mới (ví dụ thêm `MultiEdit`, `save_file`, `PowerShell`). **Tên bổ sung khi không khớp sẽ vô hại**, có thể yên tâm hợp nhất; sửa xong chạy lại trình cài đặt là được.

**Cắt tỉa khóa sự kiện**: Nếu runtime tải thất bại toàn bộ cấu hình do tên sự kiện lạ, dùng `python scripts/init_deploy.py --events PreToolUse,PostToolUse --apply` để chỉ giữ lại các sự kiện được hỗ trợ; **mặc định giữ nguyên toàn bộ, không cắt tỉa** (mẫu skill này chỉ đăng ký `PreToolUse` / `PostToolUse` / `PreCompact`; danh sách sự kiện của các nền tảng còn lại chưa được kiểm chứng từng mục).

> ⚠️ **Tác vụ dài / hook thu thập muốn "tự động thực thi + tự động kiểm thử" phải mở quyền ở runtime**: Để `capture_learning.py` và vòng lặp khép kín cho tác vụ dài tự chủ chạy thông suốt quy trình "thực thi lệnh → chạy kiểm thử (`php -l` / `phpunit` / `node --check`) → ghi nhận nhật ký", cần phụ thuộc vào **quyền thực thi không cần xác nhận** mà runtime cấp cho `Bash` / `execute_command`. Mở ở hai tầng: ① phía skill đã khai báo `allowed-tools` trong `SKILL.md`; ② phía runtime phải cho phép auto-approve các công cụ này. Khi chưa mở quyền, bắt buộc hạ cấp xuống chế độ "yêu cầu xác nhận ở từng bước", không được giả định có thể tự động thực thi không cần giám sát.

## Skill phối hợp

19 skill con tham chiếu chéo lẫn nhau thông qua mục `## 关联 reference` ở cuối mỗi tệp (sự phối hợp giữa các reference chuyên biệt được gom đầu mối tại mục "Ánh xạ reference chuyên biệt" trong `references/routing.md`). Hình thái của các chuỗi liên kết phổ biến (không liệt kê hết, **đầy đủ 20 chuỗi lấy mục "Quy tắc thứ tự phối hợp" trong `references/routing.md` làm nguồn chân lý duy nhất**):

- Nhóm bàn giao: Phát triển hướng Spec → Phân rã và thực thi tác vụ → Sinh mã nguồn → Đánh giá mã nguồn → Sinh ca kiểm thử → Sinh tài liệu → Quản lý bộ nhớ dự án
- Nhóm quản trị: Chẩn đoán Bug / Đề xuất tái cấu trúc → Đánh giá mã nguồn → Quản lý bộ nhớ dự án
- Nhóm chuyên biệt: Phát triển mở rộng CMS / MySQL / Laravel / Java / Kiểm thử chuẩn hiệu năng → Phối hợp theo nhu cầu với Sinh mã nguồn, Đánh giá mã nguồn, Sinh ca kiểm thử
- Bộ skill này là một gói độc lập, hiện chưa có bộ skill nghề nghiệp nào khác để liên kết phối hợp; khi cần dữ liệu hoặc dịch vụ bên ngoài, sử dụng công cụ tra cứu sẵn có của Agent chính.

## Cấu trúc tệp

- `SKILL.md` - Chỉ thị runtime của skill (**điểm vào mỏng**: khung 7 bước Step 0–6 + chỉ mục cổng kiểm soát + bảng nạp bắt buộc; chi tiết nằm trong `references/`, nạp bắt buộc theo từng bước)
- `README.md` - Tệp này, tài liệu nhập môn dành cho người dùng
- `FAQ.md` - Câu hỏi thường gặp, vùng cấm thực thi, giải đáp lỗi xác minh và yêu cầu ngoài phạm vi
- `LICENSE.txt` - Toàn văn giấy phép GPL-3.0-or-later
- `hooks/` - Thư mục script hook (tính năng nâng cao, cần điều chỉnh theo IDE của bạn): 28 hook bảo vệ (sao lưu / lint / bảo vệ chất lượng kế hoạch / vệ sinh câu lệnh / nhắc nhở quy chuẩn đo lường / tương thích phiên bản PHP8 và Java / bảo mật / chặn rò rỉ dữ liệu ra ngoài / ẩn danh hóa dữ liệu nhạy cảm / UTF-8 / mã gỡ lỗi còn sót / `SELECT *` / quét phụ thuộc / SQL injection / rủi ro CMS / thu thập bài học / ảnh chụp nhanh trước khi nén / chặn lập kế hoạch / chặn thư mục được bảo vệ / kiểm tra tổng hợp trước khi ghi / truy hồi vết xe đổ (kèm tự động ghi sổ khi trúng) / kiểm tra trùng lặp vết xe đổ / phạm vi ảnh hưởng trên đồ thị / lưu trữ nhật ký ngày / nhất quán tham chiếu số bước / **chặn cứng phía ghi sổ phản mẫu** / **chặn cứng phía ghi sổ chính mẫu**) + trình cài đặt `install_hooks.py` + mô-đun tiêu chí dùng chung `ledger_common.py` (gốc bộ nhớ / đánh số / phân giải chỉ mục / từ kích hoạt / ngày tháng / kiểm chứng tham chiếu / phân giải miền giá trị — nguồn chân lý miền giá trị = bảng trong `references/error-ledger.md`, phân giải trực tiếp trong cây skill, ở trạng thái triển khai được ghi đè qua `ERR_CATEGORY_RULES` hoặc lưu dấu hạ cấp, **cấm đặt riêng tệp triển khai khác**) + `step_ref_check.py` (**phụ thuộc runtime của hook**: `step_ref_guard` gọi nó theo đường dẫn cùng thư mục để đối soát số bước, nên bắt buộc phải thường trú trong `hooks/`; cũng có thể chạy thủ công). **Thư mục `hooks/` chứa các script hook runtime và phần phụ thuộc của chúng, cộng thêm trình cài đặt `install_hooks.py`; các công cụ thủ công còn lại nằm trong `scripts/`**
- `scripts/ledger_judge.py` - **Hiện thực đơn nhất** cho tiêu chí quản trị (ngưỡng và tiêu chí ứng viên cho thăng hạng / lưu trữ / cho nghỉ hưu / phản hồi bổ sung / trạng thái kế hoạch + nhận diện 4 loại đầu ra xử lý): mọi nguyên thủy đều đi qua `hooks/ledger_common.py`, được dùng chung bởi `recurrence_promote.py` và `metrics_report.py` (cấm viết lại tiêu chí ở phía bên tiêu thụ — họ ERR-226)
- `scripts/metrics_report.py` - Tổng hợp chỉ số kết quả chỉ đọc (chạy thủ công): tỷ lệ hội tụ kế hoạch M1 / tỷ lệ tái phát ERR M2 / tỷ lệ đầy đủ trường M3·M5 / tỷ lệ bao phủ tiêu thụ M4 / tỷ trọng nhóm dự phòng M6 / tỷ trọng nhóm lớn nhất M7 / khả năng di chuyển lưu trữ M9 / ứng viên cho nghỉ hưu M9-SUC / phản hồi chéo giữa hai sổ M10 / ứng viên thăng hạng R1·R1-SUC; mỗi hạng mục đều báo cáo kèm mẫu số, mọi chỉ số dạng ứng viên đều đi kèm đầu ra xử lý (số lượt tắt cảnh báo hiển thị rõ); **chỉ dùng để định vị điểm nghẽn, cấm dùng để đánh giá hiệu suất cá nhân**; quyền phán quyết thuộc về Agent tự đánh giá
- `scripts/err_slim_eval.py` - Đánh giá phân mức cắt ngắn tóm tắt chỉ mục (chạy thủ công): chạy `err_index_gen.py --summary-limit` ở nhiều mức để đối chiếu "tỷ lệ nén vs tổn thất độ phủ truy hồi" (từ quan sát mặc định tự động suy xuất từ cột từ khóa cơ sở), bắt buộc chạy trước khi chốt mức, kết luận do con người đưa ra
- `scripts/recurrence_promote.py` - Quét đề xuất thăng hạng (CLI thủ công, không phải hook): xuất **đề xuất** thăng hạng theo mức độ tái phát ở sổ phản mẫu (RC≥3 + Tasks≥2 + cửa sổ 30 ngày) và theo mức độ tái sử dụng ở sổ chính mẫu (hit_count≥3 + Tasks≥2); chỉ thực thi thủ công, **cấm** nối vào kênh nhắc nhở tự động (thăng hạng dạng nhắc nhở tự động là hình thái đã bị loại bỏ, chi phí nhiễu cao hơn lợi ích); quyền phán quyết thuộc về Agent tự đánh giá + đầu ra xử lý
- `scripts/err_next_id.py` / `err_index_gen.py` / `success_index_gen.py` / `err_id_dup_check.py` / `err_fields_check.py` / `success_fields_check.py` - Bộ công cụ cơ giới hóa cho sổ chính mẫu và phản mẫu (chạy thủ công): cấp số cho cả hai sổ (chỉ mục ∪ đĩa), sinh chỉ mục cho cả hai sổ (3 cột + vùng đang hoạt động / vùng lưu trữ), kiểm tra tính duy nhất của mã số và trùng lặp nội dung, kiểm tra tính hợp lệ các trường dữ liệu tồn đọng của cả hai sổ (mã thoát đồng nhất với verdict); mọi tiêu chí đều đi qua nguồn đơn nhất `hooks/ledger_common.py`
- `scripts/init_deploy.py` - Trình khởi tạo và triển khai (công cụ, không phải hook; mặc định là dry-run)
- `scripts/domain_evolve.py` / `scripts/domain_keywords.json` - Tự tiến hóa lĩnh vực (CLI thủ công): `--detect` xác định lĩnh vực chưa được bao phủ (DOMAIN-GAP) → `--scaffold` sinh bản nháp v0.1 → `--validate` kiểm tra số lượng tiêu chí và neo bằng chứng → `--register --apply` đăng ký bộ bốn thành phần (mặc định dry-run, tạo `.bak` trước khi ghi) → `--check` kiểm tra tính nhất quán tệp mồ côi / tham chiếu treo / bộ đếm → `--selftest` tự kiểm thử đầu cuối
- `scripts/build_graph.py` - Xây dựng / truy vấn đồ thị tri thức (thuần regex, 0 LLM token): `--root` toàn bộ / `--query <file|symbol> [--direction up|down|both] [--depth N]` / `--rebuild` / `--selftest`; đầu ra `{PROJECT_ROOT}/.ai-memory/knowledge-graph/{graph,meta,symbols}.json`
- `scripts/hooks.json` - Mẫu hooks chính (tệp nguồn, bảo trì thủ công)
- `scripts/hooks.installed.json` - Tệp sản phẩm cài đặt hooks (tự động sinh, không sửa thủ công; chưa tồn tại trước lần triển khai đầu tiên, không đưa vào kho lưu trữ phiên bản và gói phát hành)
- `scripts/platforms.json` - Khai báo vị trí triển khai theo nền tảng (nguồn sự thật đơn nhất; thiếu là fail-closed)
- `scripts/hooks.capture-draft.json` - Bản nháp bổ sung cho hook thu thập (tùy chọn opt-in)
- `references/` - **Tổng cộng 46 tệp md**: 19 mẫu chi tiết skill con + 25 reference chuyên biệt + 1 reference tầng định tuyến (`routing.md`) + 1 giao thức suy luận và hành vi công cụ (`agent-reasoning-patterns.md`) (không tính vào skill con, trong đó có 11 chuyên đề thuộc tầng kỷ luật kỹ thuật)
- `references/task-decomposition-and-execution.md` - Phân rã và thực thi tác vụ (cấu trúc 5 yếu tố / thực thi chuỗi Wave / Task Summary / checkpoint / lưu trữ bằng chứng / kỷ luật ủy thác Agent con / giao thức thực thi không điểm gãy / phân cấp dự án lớn P0-P1-P2 và phân chia Wave / phán định tiền điều kiện TDD / 3 nhãn dữ liệu thế hệ con và cơ chế lấy mẫu kiểm tra hủy bỏ)
- `references/routing.md` - Tầng định tuyến: chỉ mục skill con / bảng định tuyến lĩnh vực / ma trận độ ưu tiên / loại trừ lẫn nhau / thứ tự phối hợp (20 chuỗi) / ánh xạ chuyên biệt / phép chia ba ý định / Wayfinder / tính kinh tế nạp tệp và tập thực thi (**cấp độ → tập thực thi tối thiểu** làm nguồn định nghĩa đơn nhất / giới hạn tối đa ≤3 mỗi lượt / **định tuyến dự phòng**)
- `references/agent-reasoning-patterns.md` - Giao thức suy luận và hành vi công cụ (nạp theo nhu cầu): 16 mẫu thức + khung chuỗi tư duy 5 đoạn + trình tự cứng 4 bước Method + hiệu chuẩn trọng tâm suy luận + phân cấp cường độ chuỗi tư duy (tên cấp độ: Nhẹ / Thông thường / Phức tạp / Dự án lớn, tiêu chí xem tại `routing.md`) + mẫu thức tư duy bậc cao (bao gồm chống rập khuôn / lưu vết tự sửa sai trong chuỗi / liệt kê hiệu ứng bậc hai / phân cấp chế độ lỗi / danh sách mơ hồ / danh sách chưa biết) + tự kiểm tra xác minh (siêu xác minh, 9 mục)
- `references/delivery-assurance.md` - Đảm bảo bàn giao: tự kiểm tra tỷ lệ thực thi (27 mục, bao gồm chốt hoàn thiện độ bao phủ / xác minh chức năng như người dùng thật / tính toàn vẹn di chuyển / chống gian lận / cổng kiểm soát độ tin cậy / ngoại hóa suy luận / quy chuẩn báo cáo / vệ sinh sản phẩm và đầu dò / trạng thái kép quyền hoàn thành / phân loại tác vụ / bốn trạng thái) / cổng kiểm soát độ tin cậy / kháng hợp lý hóa / báo cáo chốt phiên (mẫu 5 trường + bắt buộc định lượng) / phân loại tác vụ (tuyến chính / tuyến phụ / siêu tác vụ) / bốn trạng thái / công khai hạng mục chưa xác minh / quá thời gian xác nhận / Graceful Abort
- `references/execution-safety.md` - An toàn thực thi: cổng kiểm soát lập kế hoạch (3 nhóm 10+13 + tự kiểm duyệt kế hoạch + tự kiểm tra định hình phương án) / tách biệt kiểm toán và sửa lỗi / GATE-CHECK đầu ra giai đoạn 3 / đếm lỗi và nâng cấp xử lý (quy chuẩn chữ ký lỗi / quy nhân trước tiên / 3 trục đổi khung tư duy) / phương pháp luận giải bài toán (15 nhóm chiến thuật) / 6 quy tắc tra cứu bên ngoài / 7 tuyến phòng thủ khi sửa đổi hàng loạt (tiêu chí vị trí đặt script) / danh mục kiểm tra chất lượng và bảo mật (lệnh cấm nợ kỹ thuật / điều cấm hiệu năng / chú thích tối giản) / 5 điều răn chống bệnh kinh niên của AI / thiết luật nhất quán kiến trúc (kèm đăng ký bảng tự phục hồi DDL) / liệt kê độ bao phủ hoàn chỉnh / kiểm chứng khế ước ghép cặp / khóa tồn tại khi gỡ bỏ hoặc ngừng kích hoạt / 3 câu hỏi rà soát / đường cơ sở hồi quy / quyết định hoàn tác / ràng buộc cứng xác minh chức năng như người dùng thật / tài sản cổng kiểm soát chỉ đọc / phạm vi tác dụng của guard bảo vệ / trục quyết định hành động / ví dụ thuận nghịch phân định ranh giới
- `references/mysql-database.md` - Chuyên đề MySQL (bao gồm "Thiết luật xác minh dựng câu lệnh SQL động")
- `references/error-ledger.md` - Sổ tay chính - phản mẫu (Sổ phản mẫu errors/ + Sổ chính mẫu success/: chỉ mục và mẫu mục đơn, đối chiếu hình thái thuận nghịch, truy xuất tất định, gặp lỗi mới ghi ngay (ngưỡng thành quả có quyền phủ quyết một phiếu), trúng là kiểm tra lại, đánh giá lưu trữ, phán quyết thăng hạng (Agent tự đánh giá + đầu ra xử lý), phản hồi bổ sung chéo giữa hai sổ)
- `references/style-alignment.md` - Đồng bộ phong cách (bắt buộc lấy mẫu dự án gốc trước khi phát triển mở rộng, xuất đường cơ sở phong cách để căn chỉnh từng dòng)
- `references/architecture-decision.md` - Quyết định kiến trúc (ứng viên + trade-off + lập luận phản bác lựa chọn + điều kiện thu hồi)
- `references/cms-development.md` - Chuyên đề phát triển mở rộng CMS
- `references/frontend-design.md` - Chuyên đề thiết kế Frontend
- `references/design-audit.md` - Chuyên đề kiểm toán kịch bản cải tạo UI
- `references/design-critique.md` - Chuyên đề đánh giá thiết kế và tải nhận thức
- `references/api-design.md` - Chuyên đề thiết kế API
- `references/software-project.md` - Chuyên đề tổng điều phối dự án phần mềm
- `references/website-project.md` - Chuyên đề tổng điều phối dự án website
- `references/spec-driven-development.md` - Chuyên đề phát triển hướng Spec
- `references/code-generation.md` / `code-review.md` / `refactoring.md` / `test-generation.md` / `bug-diagnosis.md` / `doc-generation.md` / `tech-selection.md` / `performance-benchmark.md` / `karpathy-coding-guidelines.md` / `project-memory-management.md` / `project-knowledge-graph.md` - Mẫu chính của từng skill con
- `references/laravel-development.md` / `laravel-testing.md` / `java-development.md` / `java-testing.md` / `javascript-development.md` - Chuyên đề framework (không tính vào skill con)
- `references/domain-driven-design.md` / `distributed-systems.md` - Chuyên đề mô hình hóa miền nghiệp vụ và hệ thống phân tán
- `references/root-cause-debugging.md` / `dev-navigation.md` / `incident-review.md` / `threat-modeling.md` / `production-readiness.md` / `ai-coding-governance.md` / `code-readability-for-agents.md` / `llm-application-security.md` / `technical-strategy.md` / `tech-influence.md` / `engineering-metrics.md` - Chuyên đề tầng kỷ luật kỹ thuật

## Bảo trì

- **Dung lượng**: Các reference nạp theo nhu cầu không đặt giới hạn cứng về số dòng / số ký tự (nạp theo nhu cầu, tối đa ≤3 mỗi lần, lấy dùng theo từng mục); mốc 400 dòng chỉ mang tính tham khảo gợi ý, không dùng làm điều kiện kích hoạt việc tách tệp hay kết luận lỗi. `SKILL.md` ≤8000 ký tự (giới hạn cứng của nền tảng, vượt quá sẽ bị cắt cụt âm thầm).
- **Lệnh tự kiểm tra**: `python hooks/step_ref_check.py` (kiểm tra tính nhất quán tham chiếu số bước, mã thoát 0=khớp / 1=phát hiện không khớp / 3=lỗi nội tại của bộ kiểm tra); `python scripts/init_deploy.py` (tính toàn vẹn của script, dry-run); `python scripts/domain_evolve.py --check` (đếm số lượng md / skill con / chuyên đề, PASS mới được tính là nhất quán quy chuẩn).
- **Quy chuẩn phiên bản**: Nguồn duy nhất của phiên bản gói = `SKILL.md` frontmatter `version`; **không sao chép số phiên bản vào nội dung chính** (bản sao chép ra chắc chắn sẽ lỗi thời, khi cần hãy đọc trực tiếp frontmatter hoặc xem mục mới nhất trong `CHANGELOG.md`). `tool_version` của `scripts/build_graph.py`, `schema_version` của `scripts/platforms.json`, và `version: 0.1-provisional` bên trong reference lần lượt là **phiên bản công cụ / phiên bản định dạng / phiên bản đơn tệp**, không đồng bộ theo phiên bản gói, cấm dựa vào đó để kết luận xung đột phiên bản gói.
- **Đường cơ sở tự đánh giá chất lượng (9 chiều, tiêu chí tự định nghĩa của gói này)**: Ảnh chụp ngày 2026-11-20 đạt 93/100 (giá trị tại thời điểm đó, khi đánh giá lại phải cập nhật đồng thời ngày tháng); các hạng mục bị trừ điểm = một số reference chưa khai báo luồng ngoại lệ, tính hợp lệ của trường `allowed-tools` cần đối chiếu lại chuẩn quy phạm, frontmatter chưa được bọc trong `metadata` (đã khai báo `version` / `author` ở tầng cao nhất, thuộc về sở thích định dạng chứ không phải xung đột phiên bản). Điểm số chỉ dùng để đối chiếu theo chiều dọc trong nội bộ gói này (cải tiến đơn biến: tăng điểm thì giữ lại, bằng/giảm thì hoàn tác), không được dùng để so sánh ngang hàng với các dự án khác.

## Phụ lục A: So sánh mức tiêu thụ token của đồ thị tri thức

Ước lượng theo bậc độ lớn (không phải tính phí chính xác); chuẩn tham chiếu: dự án CMS gồm 332 tệp / ~50.000 dòng mã, đồ thị chứa 2890 cạnh phụ thuộc hợp lệ, giới hạn cứng số nút `MAX_NODES=80`.

| Khía cạnh | Hiểu mã bằng LLM thông thường (Không có đồ thị) | Phương thức Đồ thị tri thức |
| --------------- | -------------------------------------------------- | ---------------------------------------------- |
| Chi phí xây dựng / lập chỉ mục | Không có (mỗi lần đọc trực tiếp mã nguồn) | 0 token (trích xuất cục bộ thuần regex, không đưa vào ngữ cảnh LLM) |
| Một lần truy vấn phụ thuộc | 6k–60k token (nạp 5–50 tệp mã nguồn vào ngữ cảnh) | 1k–3k token (trả về JSON đồ thị con, ≤80 nút) |
| Tích lũy sau 10 tác vụ | 60k–600k token | 10k–30k token |
| Tái sử dụng qua các phiên | Đọc lại mỗi lần, không lưu giữ | Tái sử dụng bộ nhớ đệm đồ thị, query ổn định ở mức ~2k |
| Nhiễu ngữ cảnh | Lớn (mã nguồn chiếm đầy cửa sổ ngữ cảnh) | Nhỏ (chỉ chứa tôpô phụ thuộc, không chứa chi tiết cài đặt) |

**Vì sao tiết kiệm được**: Đưa công đoạn trích xuất "mã nguồn → phụ thuộc" ra bên ngoài LLM (trích xuất tĩnh thuần regex, LSP chỉ dò tính khả dụng và không tham gia trích xuất), LLM chỉ tiêu thụ dữ liệu JSON tôpô phụ thuộc đã được tinh gọn. Giai đoạn xây dựng có token≈0, giai đoạn truy vấn không đọc lại mã nguồn; mỗi lượt tiết kiệm khoảng 70%–95%, và hiệu quả tích lũy qua nhiều phiên còn rõ rệt hơn. Xem chi tiết tại `references/project-knowledge-graph.md`.

## Giấy phép và Nghĩa vụ (GPL-3.0-or-later)

Toàn bộ skill này được cấp phép theo **GNU GPL v3 hoặc phiên bản cao hơn** (SPDX: `GPL-3.0-or-later`), bản quyền thuộc về **智慧&半岛-www.ebandao.cn**. Toàn văn giấy phép xem tại `LICENSE.txt`; cũng có thể lấy tại <https://www.gnu.org/licenses/gpl-3.0.txt>.
> ⚠️ Chỉ giới hạn cho mục đích sử dụng cá nhân, nghiêm cấm phát tán vô hạn dưới mọi hình thức, đưa lên chợ skill, hoặc chuyển tiếp thành skill trả phí! Hãy giữ lấy chút tự trọng!
**Nghĩa vụ khi sao chép / phân phối / chỉnh sửa skill này (toàn bộ nội dung SKILL.md / references / hooks / scripts)**:

| # | Nghĩa vụ | Căn cứ |
|---|---|---|
| 1 | **Giữ nguyên bản quyền và ghi danh tác giả** — không được xóa hoặc sửa đổi dòng `author` trong frontmatter của `SKILL.md`, thông báo bản quyền cũng như mục này; các tệp đã chỉnh sửa phải đính kèm thông báo rõ ràng nêu rõ đã sửa đổi và ngày tháng | GPL §5 |
| 2 | **Lan truyền cùng giấy phép** — khi tái phân phối skill này hoặc bản sửa đổi của nó, toàn bộ gói phải được cấp phép theo GPL-3.0-or-later, **cấm áp đặt thêm điều kiện hạn chế bổ sung** (như thu phí / cấm thương mại đều bị coi là hạn chế bổ sung) | GPL §7/§10 |
| 3 | **Cung cấp mã nguồn tương ứng** — khi phân phối dưới dạng đóng gói / mã đích, phải đồng thời cung cấp đầy đủ mã nguồn tương ứng hoặc phương thức tiếp cận bằng văn bản | GPL §6 |
| 4 | **Giữ nguyên chỉ dẫn văn bản giấy phép** — mục này và URL của giấy phép phải được giữ lại kèm theo gói | GPL §5/§6 |
| 5 | **Không bảo đảm** — skill này không đi kèm bất kỳ cam kết bảo đảm nào | GPL §15/§16 |

> ⚠️ Tuyên bố nghĩa vụ không thể cưỡng chế bằng kỹ thuật — tác dụng của nó là để nghĩa vụ **lan truyền theo gói** (sao chép toàn bộ gói đồng nghĩa với sao chép cả nghĩa vụ) và cấu thành căn cứ cấp phép. **Xóa bỏ bản quyền / ghi danh = vi phạm GPL §5 = mất quyền được cấp phép**, mọi hành vi phân phối sau đó đều cấu thành vi phạm bản quyền. Mục này là bản tóm tắt tuân thủ kỹ thuật, **không phải tư vấn pháp lý**.

> Skill này hoàn toàn mã nguồn mở, được thiết kế chuyên biệt để xử lý hành vi trôi dạt và thiếu ổn định của agent lập trình trên các mô hình tầm trung và thấp, giúp đạt được đầu ra ổn định; chưa từng phát hành bất kỳ biến thể skill nâng cao trả phí nào. Mọi biến thể skill trả phí được phân phối trên các chợ skill đều là hành vi cá nhân của bên thứ ba; bảo lưu quyền truy cứu đối với mọi đơn vị phát hành tự ý xóa bỏ bản quyền.
