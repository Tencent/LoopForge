# Thiết kế giao diện web (frontend-design)

Cung cấp quy trình đầy đủ cho Web front-end, H5, trang quản trị, website giới thiệu, landing page, trang mẫu CMS, nhận diện thương hiệu, Banner, biểu tượng và hình ảnh mạng xã hội. Quy trình đi từ hiểu yêu cầu, tư duy thiết kế, kiến trúc thông tin, thiết kế thị giác, trạng thái tương tác, bố cục responsive cho đến triển khai kỹ thuật và kiểm chứng trên trình duyệt.

> Thứ tự ưu tiên thiết kế: Khả năng tiếp cận > Responsive > Phân cấp thị giác > Tính nhất quán > Hiệu năng > Phản hồi tương tác > Bố cục chữ > Màu sắc > Hiệu ứng chuyển động > Khoảng cách (yêu cầu cụ thể xem các bước sau).

## Yêu cầu đầu vào

1. **Mục tiêu trang/chức năng** (bắt buộc): trang cần giải quyết vấn đề nào của người dùng hoặc mục tiêu kinh doanh nào
2. **Người dùng mục tiêu** (bắt buộc): vai trò người dùng, bối cảnh thiết bị, tần suất thao tác
3. **Tư liệu nội dung** (tùy chọn): văn案, hình ảnh, màu thương hiệu, Logo, trang hiện có
4. **Công nghệ sử dụng** (tùy chọn): HTML/CSS/JS, Vue, React, Taro, mẫu CMS, v.v.
5. **Ràng buộc thiết kế** (tùy chọn): quy chuẩn thương hiệu, trình duyệt cần tương thích, SEO, hiệu năng, yêu cầu về khả năng tiếp cận
6. **Loại tài sản thiết kế** (tùy chọn): trang, thư viện component, quy chuẩn thương hiệu, Banner, biểu tượng, ảnh mạng xã hội, biểu đồ dữ liệu

## Quy trình thực hiện

### Bước 1: Phân tích yêu cầu và bối cảnh

- Xác định rõ mục tiêu cốt lõi của trang và lộ trình chuyển đổi
- Nhận diện vai trò người dùng, thiết bị, điểm truy cập và các tác vụ chính
- Xác định loại sản phẩm bàn giao: website giới thiệu/trang quản trị/H5/biểu mẫu/danh sách/chi tiết/dashboard/mẫu CMS/quy chuẩn thương hiệu/Banner/biểu tượng/ảnh mạng xã hội
- Đánh dấu thông tin chưa chắc chắn; chỉ dừng lại khi thuộc đúng ba điều kiện duy nhất (phá hủy · bảo mật · không thể hoàn tác / phương án mơ hồ và không có đề xuất đã được kiểm chứng / đầu vào bắt buộc do người dùng cung cấp), các trường hợp còn lại cứ tiến hành theo mặc định và ghi chú giả định

```
✓ Phân tích bối cảnh front-end:
- Loại trang: [loại]
- Tài sản thiết kế: [trang/thương hiệu/Banner/biểu tượng/ảnh MXH]
- Người dùng mục tiêu: [vai trò]
- Tác vụ cốt lõi: [tác vụ]
- Thiết bị chính: [desktop/mobile/thích ứng]
```

### Bước 2: Tư duy thiết kế và chiến lược UX

- Dùng mô hình Kim cương kép: khám phá vấn đề → xác định vấn đề → hình thành giải pháp → bàn giao giải pháp
- Khi cần, xuất persona người dùng, hành trình người dùng, điểm đau, câu phát biểu vấn đề HMW
- Trang marketing có thể dùng AIDA: Chú ý → Quan tâm → Mong muốn → Hành động
- Trang dữ liệu phải chọn biểu đồ phù hợp: cột/đường/phễu/nhiệt/radar/treemap, v.v., và nêu lý do
- Xác định rõ giá trị cốt lõi ở màn hình đầu, CTA chính, và lộ trình đến mục tiêu của người dùng trong vòng ba lần nhấp

### Bước 2.5: Nguyên mẫu nhanh và phác thảo

Trước khi vào kiến trúc thông tin đầy đủ, xuất nguyên mẫu độ trung thực thấp cho các trang then chốt để nhanh chóng thống nhất kỳ vọng thị giác, giảm làm lại về sau.

**Điều kiện áp dụng** (thỏa một trong các điều kiện là bật):

- Thiết kế trang/component này lần đầu, chưa có tham chiếu sẵn
- Mô tả yêu cầu của người dùng dưới 30 chữ và không có ảnh tham chiếu thiết kế
- Liên quan đến luồng tương tác nhiều bước

**Nội dung đầu ra**:

1. **Wireframe**: dùng ASCII hoặc bảng Markdown vẽ bố cục khối của các trang then chốt, ghi chú nội dung và mức ưu tiên của từng khối
2. **Luồng tương tác**: dùng văn bản mũi tên mô tả chuyển trang và thay đổi trạng thái trên lộ trình chính
3. **Điểm quyết định then chốt**: đánh dấu những lựa chọn thiết kế cần người dùng xác nhận (như kiểu điều hướng, danh sách so với thẻ, popup so với trang mới)

**Định dạng đầu ra**:

```
┌─────────────────────────────┐
│  Header (Logo + 导航)       │  ← P0
├─────────────────────────────┤
│  Hero / 核心操作区          │  ← P0
├─────────────────────────────┤
│  内容区 (列表/卡片/表单)    │  ← P1
├─────────────────────────────┤
│  Footer                     │  ← P2
└─────────────────────────────┘

交互流: 列表页 → 点击[新建] → 表单页 → 提交 → 列表页(刷新+提示)
待确认: 列表用表格还是卡片？筛选放顶部还是侧栏？
```

Bước này cho ra sản phẩm chưa được trau chuốt thị giác, chỉ dùng để thống nhất cấu trúc. Sau khi người dùng xác nhận khung xương, chuyển sang Bước 3 để chi tiết hóa.

### Bước 3: Kiến trúc thông tin và phân cấp nội dung

- Rà soát các khối của trang: Header / Hero / Vùng nội dung / CTA / Footer, v.v.
- Xác định rõ ưu tiên thông tin: màn hình đầu bắt buộc truyền tải gì, nội dung thứ cấp triển khai ra sao
- Định nghĩa cấu trúc điều hướng, breadcrumb, bộ lọc, phân trang, tag
- Với trang CMS, xác định rõ biến mẫu và nguồn của trường dữ liệu
- Với Banner/ảnh MXH, xác định rõ tiêu đề chính, tiêu đề phụ, CTA, Logo, nền, tiêu điểm thị giác và vùng an toàn

### Bước 4: Phong cách thị giác, thương hiệu và hệ thống thiết kế

Định nghĩa một hệ thống thiết kế có thể triển khai được, thay vì chỉ mô tả "đẹp":

| Chiều | Sản phẩm đầu ra |
| --------- | -------------------------------------------------- |
| Phong cách thiết kế | Tên phong cách, bối cảnh phù hợp, bối cảnh không phù hợp, đặc trưng thị giác then chốt |
| Màu sắc | Màu chính, màu phụ, màu nền, màu trạng thái, màu văn bản, ghi đè cho chế độ tối |
| Phông chữ | Cặp phông, thang cỡ chữ, chiều cao dòng, độ đậm, tiêu đề/nội dung/chú thích |
| Khoảng cách | Lưới 4/8px hoặc spacing token sẵn có của dự án, khoảng cách component/phân vùng |
| Bo góc/đổ bóng | Quy chuẩn cho thẻ, nút, lớp nổi, ô nhập liệu |
| Biểu tượng/hình ảnh | Phong cách biểu tượng, tỷ lệ ảnh, alt, placeholder, chiến lược nén và xuất |
| Component | Button/Input/Card/Table/Dialog/Toast, v.v. |
| Thương hiệu | Khoảng cách an toàn của Logo, kích thước tối thiểu, quy tắc cấm, giọng điệu thương hiệu |

Hệ thống thiết kế bắt buộc áp dụng tư duy token ba cấp:

```css
/* 原始 Token */
--color-blue-600: #2563eb;
--space-4: 1rem;

/* 语义 Token */
--color-primary: var(--color-blue-600);
--spacing-section: var(--space-12);

/* 组件 Token */
--button-bg: var(--color-primary);
--card-padding: var(--space-6);
```

#### Ba núm vặn thiết kế (chỉnh mức theo dự án, tránh một mức cho tất cả)

Thiết kế không có "đáp án đúng duy nhất", chỉ có "mức phù hợp với ngữ cảnh". Trước khi triển khai thị giác, hãy xác định ba giá trị núm vặn **1–10** và ghi vào phương án; sau đó mọi quyết định thị giác phải nhất quán với các mức này.

| Núm vặn | 1–3 (tiết chế) | 4–7 (tiêu chuẩn) | 8–10 (biểu đạt mạnh) |
| ------------------- | -------------------- | ------------------------ | ---------------------------- |
| **DESIGN_VARIANCE** (độ thử nghiệm bố cục) | Căn giữa, đối xứng, lưới chỉnh tề | Phân vùng so le, phá khung đôi chút | Bất đối xứng, khoảng trắng lớn đan xen, dàn trang kiểu tạp chí |
| **MOTION_INTENSITY** (độ sâu chuyển động) | Chỉ phản hồi hover / focus | Hiện dần khi vào + tiết lộ nhẹ khi cuộn | Gắn với cuộn, xếp chồng dính, trượt ngang, bám từ tính |
| **VISUAL_DENSITY** (mật độ thông tin) | Mỗi màn hình 1 thông tin chính, khoảng trắng lớn | Mật độ SaaS thông thường | Thẻ và bảng dày đặc kiểu dashboard |

**Mức mặc định theo loại trang** (dùng thẳng khi người dùng không chỉ định, và nêu rõ trong phương án):

| Loại trang | VARIANCE | MOTION | DENSITY |
| -------------------- | -------- | ------ | ------- |
| Trang chủ website / landing page thương hiệu | 7 | 7 | 3 |
| Trang giới thiệu sản phẩm / bảng giá | 5 | 5 | 5 |
| Hệ thống quản trị | 3 | 2 | 8 |
| Tài liệu / trung tâm trợ giúp | 2 | 2 | 6 |
| Trang sự kiện / khuyến mãi lớn | 8 | 8 | 4 |
| Bảng điều khiển dữ liệu | 4 | 3 | 9 |

**Kỷ luật**:

1. Ba mức phải được **ghi rõ** trong phương án kèm một câu lý do ("website thiên về trưng bày, nên VARIANCE 7").
2. Các trang khác nhau trong cùng một site có thể tinh chỉnh nhẹ, nhưng **trong cùng một trang không được trộn mức** (như đầu trang tiết chế, chân trang biểu đạt mạnh).
3. Giọng điệu của người dùng ánh xạ trực tiếp sang mức: nói "cao cấp / tiết chế / less is more" → hạ xuống 2–3; nói "ngầu / có sức tác động" → nâng lên 8+, nhưng **vẫn chịu ràng buộc của "tiết chế chuyển động" và `prefers-reduced-motion`**.

#### Hướng phong cách thẩm mỹ (chọn hướng trước, rồi điền chi tiết)

Ngoài cấu trúc và thị giác còn có chiều **hướng thẩm mỹ**: nó quyết định "trang này trông giống do ai làm". Khi chưa chỉ định, chọn một hướng từ bảng dưới và ghi rõ trong phương án; **cấm trộn yếu tố của hai hướng** (trộn lẫn là nguồn "mùi AI" thường gặp nhất).

| Hướng | Đặc trưng | Màu sắc | Phông chữ | Chuyển động | Phù hợp |
| ------------------------ | ------------------------------ | ---------------------- | -------------------------- | -------------------- | ---------------------- |
| **Tối giản kiểu tạp chí** (Editorial Minimal) | Nhiều khoảng trắng, đường phân cách mảnh như sợi tóc, nội dung chính là trang trí | Gần đen trắng + 1 màu nhấn tiết chế | Tiêu đề serif tương phản cao + nội dung sans-serif | Gần như không có chuyển động, chỉ mờ dần vào | Tài liệu, blog, câu chuyện thương hiệu, B2B cao cấp |
| **Mềm mại cao cấp** (Soft Premium) | Tương phản mềm, bo tròn, có độ thoáng | Tông ấm độ bão hòa thấp / sáng trung tính | Một sans-serif hình học duy nhất, kéo giãn độ đậm để tạo tầng lớp | Easing kiểu lò xo, chuyển chậm | Website SaaS, thương hiệu tiêu dùng, trang thành viên |
| **Công nghiệp thô ráp** (Industrial Brutalist) | Cạnh cứng, chữ đậm, mô-đun lộ cấu trúc | Tương phản cao (đen trắng + một màu huỳnh quang) | Sans-serif siêu đậm / monospace, giãn chữ chặt | Chuyển tức thời (không easing) | Công cụ cho lập trình viên, thương hiệu công nghệ, trang sự kiện |
| **Dày đặc dữ liệu** (Data Dense) | Căn theo lưới, mật độ cao, bảng và biểu đồ chủ đạo | Thang xám trung tính + màu trạng thái ngữ nghĩa | Số monospace + sans-serif rõ nét | Chỉ chuyển động phản hồi trạng thái | Quản trị, dashboard, giám sát, BI |
| **Cuộn kể chuyện** (Scroll Narrative) | Chia màn hình / kể chuyện bằng cuộn | Chuyển các khối màu nền tương phản mạnh | Tiêu đề cỡ lớn + câu ngắn | Gắn với cuộn, xếp chồng dính | Ra mắt sản phẩm, kể chuyện thương hiệu, báo cáo thường niên |

**Kỷ luật**:

1. Một khi đã chọn hướng, ngôn ngữ về màu sắc / phông chữ / bo góc / chuyển động phải **cùng nguồn** (không cho phép "tiêu đề serif kiểu tạp chí + chuyển động lò xo kiểu mềm mại").
2. Hướng phải nhất quán với ba núm vặn (ví dụ phong cách công nghiệp thô ráp đi với `MOTION_INTENSITY=2`).
3. Người dùng cho site tham chiếu → **lấy site tham chiếu làm chuẩn**, không cần gò theo bảng này (phương pháp phân tích site tham chiếu xem `design-audit.md` mục "Nguồn cảm hứng và phương pháp 'bóc site'").
4. **Xác định giọng điệu thương hiệu (brand voice) trước**: đầu dự án dùng một câu định nghĩa giọng điệu (như "truyền cảm hứng, hơi thi vị, đam mê công nghệ"), sau đó **tiêu đề / nút / trạng thái rỗng / thông báo lỗi đều viết thống nhất theo giọng điệu này**; **cấm sáo ngữ** ("đòn bẩy", "đột phá", "trao quyền", "tối thượng", "mang tính cách mạng"); dùng động từ cụ thể thay cho danh từ trừu tượng (ví dụ: `编织你的代码故事` tốt hơn `创建你的项目`). Giọng điệu phải nhất quán với hướng thẩm mỹ đã chọn (phong cách tạp chí thiên tiết chế, cuộn kể chuyện thiên nhiệt huyết).

#### Ràng buộc kỹ thuật CSS/SCSS

| Quy tắc | Yêu cầu |
| :--------- | :-------------------------------------------------------------------------------------------------------------------- |
| Độ sâu lồng | ≤3 cấp, cấm lồng quá sâu gây phình độ đặc hiệu |
| z-index | Quản lý thống nhất, định nghĩa hằng số tầng: `--z-dropdown:100` / `--z-sticky:200` / `--z-overlay:300` / `--z-modal:400` / `--z-toast:500` |
| Thứ tự ưu tiên đơn vị | `rem` > `vh/vw/%` > `px`; phông chữ/khoảng cách dùng rem, bố cục dùng phần trăm hoặc vw |
| Style dùng chung | Biến/mixin/hàm tách vào `variables.scss`/`mixins.scss`, cấm định nghĩa lặp trong component |
| Style nội tuyến | Cấm; trường hợp đặc biệt phải có chú thích nêu lý do |
| Màu viết cứng | Cấm; bắt buộc dùng biến CSS hoặc design token |

#### Thiết kế chống khuôn mẫu AI

**1. Đa dạng cấu trúc > đa dạng thị giác (ưu thế cốt lõi nhất)**

Hai trang có yêu cầu khác nhau tuyệt đối không nên dùng chung nhịp `Hero → 3 tính năng → CTA → Footer`. Đổi màu chỉ là "thay skin cho cùng một khuôn mẫu", cấu trúc khác nhau mới là site khác nhau.

- Trước khi vào Bước 4, hãy chọn một cấu trúc có tên từ **danh sách cấu trúc vĩ mô (macrostructure) của trang** dưới đây, rồi mới điền chi tiết thị giác (cấu trúc có tên đã kèm sẵn vị trí tiêu đề, thành phần nội dung, ngôn ngữ phân cách, giọng điệu nút, cách xử lý ảnh, hiệu ứng tiết lộ):
  - Dạng tài liệu: Long Document (văn bản dài/đọc), Manifesto (tuyên ngôn/áp phích), Catalogue (danh mục/đánh số)
  - Dạng lưới: Bento Grid (lưới bento), Workbench (bàn làm việc), Marquee Hero (Hero chữ chạy)
  - Dạng dữ liệu: Stat-Led (số liệu dẫn dắt), Quote-Led (trích dẫn dẫn dắt)
  - Dạng áp phích: Letter (thư/cột trái), Specimen (mẫu vật/tiêu đề serif lớn, chuyên cho dạng biên tập), Display-Heavy (nặng về hiển thị)
  - Dạng kể chuyện: Story Scroll (kể chuyện cuộn), Split Narrative (chia đôi trái phải)
- **Kỷ luật đa dạng hóa (diversification, bắt buộc)**: các trang do cùng một dự án liên tiếp tạo ra phải có cấu trúc vĩ mô khác nhau; nếu yêu cầu mơ hồ và chưa chỉ định phong cách, đừng mặc định Specimen / SaaS ba cột tiêu chuẩn, hãy cung cấp ít nhất **3 phương án thuộc các nhóm khác nhau** (mỗi nhóm lưới / tài liệu / áp phích một phương án) để người dùng chọn.
- **Mặc định tránh các dấu vân tay AI dễ bị nhận ra nhất**: điều hướng mặc định tránh xa `N1a` (chỉ Logo + vài liên kết nội tuyến + nút bên phải); chân trang mặc định tránh xa `Ft3` (bốn cột liên kết + hàng mạng xã hội + bản quyền nhỏ). Sản phẩm thực tế ưu tiên điều hướng `N1b / N5 / N11 / N13`; chỉ dùng N1a khi trang thực sự chỉ có 2 đích đến, chỉ dùng Ft3 khi đúng là trang gốc tài liệu/trang tổng hợp.

**2. Tự phê bình trước khi xuất (pre-emit self-critique, bắt buộc)**

Trước khi bàn giao bất kỳ sản phẩm front-end nào, chấm điểm 1–5 ở sáu chiều, bất kỳ chiều nào **< 3 thì kích hoạt một vòng chỉnh sửa**:

| Chiều | Ý nghĩa | Dấu hiệu điển hình khi < 3 |
| ------------ | ------------------------------------------ | ----------------------------------------------- |
| Philosophy | Lập trường thiết kế có rõ ràng không | Không nói rõ được "trang này muốn trở thành gì" |
| Hierarchy | Phân cấp thị giác có đọc được ngay không | Tiêu đề và nội dung cùng trọng lượng, trọng điểm bị chìm |
| Execution | Mức độ hoàn thiện khi thực thi | Placeholder chưa điền, thiếu trạng thái, breakpoint chưa xử lý |
| Specificity | Có cụ thể cho site hay chỉ là khuôn mẫu chung chung | Đổi sang thương hiệu nào cũng đúng, không có đặc trưng nhận diện |
| Restraint | Mức độ tiết chế | Chuyển động/màu sắc/trang trí chất đầy, quá tải thông tin |
| Variety | Có khác với trang trước/các trang khác cùng dự án không | Nhịp, cấu trúc, chủ đề giống nhau |

Điểm tự chấm được đóng dấu ở đầu sản phẩm bàn giao dưới dạng chú thích, ví dụ: `/* dev-expert · anti-slop: P5 H4 E5 S4 R5 V5 */`, và ghi lại trong danh sách kiểm chứng ở Bước 9.

**3. Văn案 trung thực (honest copy, bắt buộc)**

Chỉ số/dữ liệu/đánh giá/số ca mà người dùng không cung cấp thì **không được bịa**.

- Bố cục dạng dữ liệu (hàng so sánh, thanh tin cậy, khối thống kê) bắt buộc dùng số liệu thật, placeholder (khối xám + ghi chú "chỉ số chờ xác nhận"), hoặc đổi sang cấu trúc vĩ mô khác.
- `"+47% 转化"`, `"50000+ 团队信赖"`, `"10× 更快"` một khi là bịa thì thành sáo rỗng (slop); lời chứng thực khách hàng, tường Logo, số ca điển hình cũng vậy.
- Các tệp `*.md` giới thiệu/tài liệu/đề xuất do người dùng cung cấp được coi là tư liệu tham khảo, chưa được cho phép rõ ràng thì không được chép nguyên văn vào trang.

**4. Khóa token (locked tokens, bắt buộc)**

Bước 4 đã yêu cầu token ba cấp; kỷ luật này quy định thêm:

- Sau khi chọn chủ đề/hệ thống thiết kế, **mọi màu, mọi `font-family` trong sản phẩm đều phải tham chiếu token có tên** (`var(--color-accent)`, `font-family: var(--font-display)`). Cấm viết nội tuyến `oklch()` / `hex` / `rgb()` hoặc vòng qua khối token để viết `font-family: "Some Font"`.
- Nếu giá trị cần dùng chưa tồn tại dưới dạng token, trước hết **nâng nó lên khối token** thành biến có tên, rồi mới tham chiếu; không cho phép "ứng biến viết cứng giữa lúc render".
- **Ưu tiên OKLCH**: mọi màu đều khai báo bằng `oklch()` thành thuộc tính tùy chỉnh CSS dưới `:root`, thuận lợi cho độ đồng đều về cảm thụ, ghi đè chế độ tối và kiểm soát độ tương phản (nhất quán với bảng màu sắc ở Bước 4).
- Stylesheet toàn cục (như `app/globals.css`, `src/index.css`) là **dạng nối thêm**: giữ nguyên các chỉ thị `@tailwind` / `@import`, token mới và quy tắc nền đặt bên dưới; người dùng không yêu cầu rõ thì không được ghi đè toàn bộ.
- **Gradient phải đi qua biến định nghĩa sẵn**: `--gradient-primary` / `--gradient-surface`, v.v. được khai báo trong khối token, component chỉ tham chiếu (`background: var(--gradient-primary)`); **cấm ứng biến viết `linear-gradient(...)` trong component**. Đặc biệt cảnh giác với **mã màu gradient mặc định đặc trưng của AI `#667eea → #764ba2`** (đường chéo tím xanh) — hễ xuất hiện là coi như "chưa chỉ định màu thương hiệu", bắt buộc thay bằng gradient thương hiệu của dự án hoặc đổi sang màu đơn (tương ứng mục "Không có gradient tím xanh của AI" trong danh sách cổng kiểm). Cần gradient mới thì **nâng thành token trước rồi mới tham chiếu**.

**5. Sự thuần khiết của bố cục chữ (typography purity)**

- Tiêu đề và chữ hiển thị luôn dùng `font-style: normal` (chữ đứng La Mã). Dùng `<em>` in nghiêng để nhấn mạnh trong tiêu đề là dấu hiệu AI đáng tin cậy nhất; nhấn mạnh hãy dùng độ đậm, màu nhấn hoặc gạch chân vẽ tay.
- Chữ nghiêng chỉ được xuất hiện ở **nhấn mạnh trong dòng của đoạn nội dung**.
- Tiêu đề/nội dung phải dùng **phông chữ ghép cặp** (display face + body face), không cho phép cả trang chỉ một phông (trừ khi trang đó cố ý thiết kế phong cách terminal thuần hoặc đơn phông).

**6. Cấm vẽ lại UI chrome giả (re-drawn chrome)**

- Không được vẽ tay thanh trình duyệt giả (viên thuốc địa chỉ + chấm tròn đỏ vàng xanh), khung điện thoại giả, cửa sổ code giả (thanh tiêu đề mô phỏng + chấm tròn bao `<pre>`), viền IDE giả — môi trường người dùng đã có chrome thật.
- Cần hiển thị ảnh chụp sản phẩm thì dùng ảnh chụp thật đặt trong `<figure>` (tối đa một đường viền mảnh như sợi tóc), hoặc bỏ hẳn viền để nội dung tự hiện.

**7. Tiết chế chuyển động (motion discipline)**

- Chỉ chuyển động `transform` và `opacity`, **tuyệt đối không** chuyển động thuộc tính bố cục (width/height/top/margin, v.v.).
- Chỉ dùng easing có tên (`--ease-out` / `--ease-in` / `--ease-in-out`), không dùng `ease` mặc định của trình duyệt, trên trạng thái UI cấm bounce/overshoot.
- Hỗ trợ `prefers-reduced-motion: reduce`: chuyển động không gian hạ cấp thành cross-fade opacity ≤150ms; vòng `:focus-visible` phải hiện **tức thì**, không được làm hiệu ứng xuất hiện.
- Mặc định **cắt bớt chuyển động trước rồi mới thêm**: gỡ một animation nếu không ảnh hưởng truyền đạt thông tin thì gỡ đi.

**8. Danh sách cổng kiểm chống sáo mòn AI (các dấu hiệu tần suất cao, đối chiếu từng mục trước khi bàn giao)**

| # | Cổng kiểm (fail = xuất hiện vấn đề này) | Hiện tượng tương ứng |
| -- | ----------------------------------------------------- | -------------------------------- |
| 1 | Tồn tại cuộn ngang / `html,body` dùng `overflow:hidden` | Bị cắt trên mobile (nên dùng `overflow-x:clip`) |
| 2 | Văn bản có thể nhấp bị xuống hai dòng (nút/điều hướng/chân trang/CTA) | Khó chạm, giống khuôn mẫu |
| 3 | Track lưới ảnh dùng `1fr` trần (không phải `minmax(0,1fr)`) | Tràn làm vỡ bố cục |
| 4 | Tiêu đề dùng chữ nghiêng (gồm nhấn mạnh nghiêng bằng `<em>`) | Dấu hiệu AI |
| 5 | Vẽ lại chrome trình duyệt/điện thoại/cửa sổ code giả | Dấu hiệu AI |
| 6 | oklch/hex/rgb nội tuyến hoặc font-family vòng qua token | Phá vỡ tính nhất quán của hệ thống thiết kế |
| 7 | Bịa chỉ số/lời chứng thực/Logo/số ca điển hình | Văn案 không trung thực |
| 8 | Tiêu đề treo (hai cột: nhãn cột trái + tiêu đề cột phải) | Dấu hiệu biên tập khuôn mẫu đáng tin cậy nhất |
| 9 | Các trang liên tiếp có cấu trúc/chủ đề giống nhau (Hero→3 tính năng→CTA→Footer) | Thiếu đa dạng cấu trúc |
| 10 | Mặc định điều hướng N1a + chân trang Ft3 | Dấu vân tay AI dễ nhận ra nhất |
| 11 | Văn案 dùng gạch ngang dài (—) làm thành phần chêm | Dấu vân tay AI ở tầng chữ (đổi sang dấu phẩy / ngoặc đơn / tách câu) |
| 12 | Nhãn mắt đánh số chương (`01 / 02`, `Section 3`) | Cảm giác cấu trúc giả, không có thông tin |
| 13 | Khu trưng bày xuất hiện nhãn số phiên bản / ngày tháng (`v2.0`, `2026 版`) | Siêu thông tin mang tính trang trí |
| 14 | Chồng nhãn viên thuốc (pill) lên ảnh hoặc thẻ | Trang trí rẻ tiền |
| 15 | Gợi ý "cuộn xuống", chấm tròn trang trí, lạm dụng đường phân cách | Trang trí không chức năng |
| 16 | Số ô bento không thành nhóm (ép số ngoài 2 / 3 / 4 / 6) | Bố cục mất cân bằng |
| 17 | Phần thòi xuống (g / y / p) của tiêu đề nghiêng bị cắt | Thất thủ ở chi tiết bố cục chữ |
| 18 | Trang xuất hiện chữ nhỏ bản quyền kiểu "Nguồn ảnh: xxx" | Dư thừa từ khuôn mẫu |
| 19 | Thanh chuyển đổi ngôn ngữ / khu vực xuất hiện ở khu trưng bày thay vì chân trang | Dư thừa từ khuôn mẫu |
| 20 | Dùng `vw` đặt cỡ chữ mà không có giới hạn trên | Cỡ chữ mất kiểm soát trên màn hình siêu rộng (nên dùng `clamp()` / `rem`) |
| 21 | Dùng flex `gap` mà không có phương án dự phòng cho iOS Safari cũ | Khoảng cách sụp trên Safari cũ (nên dùng `margin` thay thế hoặc `@supports`) |
| 22 | Giá trị `minmax` của lưới không thích ứng màn hình nhỏ (như dùng `minmax(250px,1fr)` ở 375px) | Quá rộng / lệch cột đơn trên màn hình nhỏ (nên giảm giá trị hoặc chuyển sang dọc) |

### Bước 5: Component, trạng thái tương tác và quy cách tài sản

Mỗi phần tử có thể tương tác phải bao phủ các trạng thái (**đủ 8 trạng thái**, nhất quán với kỷ luật chống khuôn mẫu AI ở Bước 4):

- Mặc định / Hover / `:focus-visible` / Active / Disabled
- Loading / Empty / Error / Success

> `:focus-visible` bắt buộc có vòng focus nhìn thấy được với độ tương phản ≥3:1 và hiện tức thì; Error/Success/Loading không được bỏ qua. Khi bàn giao component nên kèm bản trình diễn 8 trạng thái (mỗi trạng thái một dòng, có nhãn) để xem đủ trong một lần.
- Lỗi kiểm tra biểu mẫu, gửi bất đồng bộ, chống gửi lặp
- Popup, ngăn kéo (drawer), thông báo, xác nhận thao tác lần hai
- Quản trị phải cân nhắc thao tác hàng loạt, đặt lại bộ lọc, giữ nguyên phân trang
- Tác vụ dài bắt buộc thiết kế tương tác AJAX tiến dần chống treo: Init tạo tác vụ, Step thực thi theo lô, Poll thăm dò trạng thái
- Banner bắt buộc định nghĩa kích thước, hình ảnh chủ đạo, tiêu đề chính, tiêu đề phụ, CTA, Logo và vùng an toàn
- Biểu tượng bắt buộc định nghĩa kích thước, độ dày nét, bo góc, tô đặc/viền, chiến lược SVG title/aria
- Ảnh MXH bắt buộc định nghĩa kích thước theo nền tảng, vùng an toàn của chữ, định dạng xuất và tính nhất quán thương hiệu

#### Quy chuẩn tương tác front-end Init-Step-Poll

| Giai đoạn | Hành động front-end | Trạng thái UI |
| --------- | -------------------------------------- | ------------------------------ |
| Init | Gửi tham số, vô hiệu hóa nút, tạo tác vụ | `queued`, hiển thị đang khởi tạo |
| Step | Yêu cầu theo vòng lặp hoặc do Poll điều khiển thực thi theo lô | `running`, hiển thị thanh tiến độ/lô hiện tại |
| Poll | Thăm dò trạng thái tác vụ, không gửi lại biểu mẫu | Hiển thị phần trăm, số lỗi, tóm tắt nhật ký |
| Done | Dừng thăm dò, hiển thị kết quả và thao tác tiếp theo | `success`, cho phép tải xuống/xem/làm mới |
| Failed | Dừng thăm dò, hiển thị lỗi và lối thử lại | `error`, cho phép thử lại/sao chép lỗi |
| Cancelled | Dừng thăm dò, hiển thị trạng thái đã hủy và lối khởi động lại | `cancelled`, cho phép khởi động lại/quay về |

**Ràng buộc tương tác**:

- Khoảng thời gian thăm dò khuyến nghị 800-2000ms, khi trang bị ẩn thì giảm tần suất hoặc tạm dừng
- Thất bại liên tiếp 3 lần bắt buộc dừng thăm dò và báo lỗi mạng/dịch vụ
- Trước khi người dùng rời trang, nếu tác vụ vẫn đang chạy, nên nhắc rằng tác vụ có thể tiếp tục chạy nền hoặc xác nhận hủy
- Cấm người dùng nhấp lặp gây ra tác vụ trùng lặp; nút bắt buộc có trạng thái disabled/loading
- Tiến độ phải cảm nhận được: phần trăm, đã xử lý/tổng số, bước hiện tại, số lỗi — tối thiểu cung cấp hai mục
- Sau khi hủy, trạng thái chuyển thành `cancelled`, bắt buộc dừng thăm dò và cấm tiếp tục gửi Step / Poll; cho phép khởi động lại hoặc quay về
### Bước 6: Thiết kế responsive và tương thích

| Breakpoint | Trọng tâm thiết kế |
| ------------ | ------------------------------------------------- |
| `sm` 640px | Bố cục một cột trên di động, vùng chạm không nhỏ hơn 44px, ưu tiên thao tác ở phía dưới |
| `md` 768px | Máy tính bảng: hai cột / thanh bên thu gọn, bảng cuộn ngang |
| `lg` 1024px | Mật độ thông tin kiểu desktop, thao tác nhanh, bộ lọc/thanh bên cố định |
| `xl` 1280px | Màn hình lớn: kiểm soát chiều rộng nội dung, tránh dòng chữ quá dài |
| `2xl` 1536px | Màn hình rộng: chừa khoảng trắng, mở rộng lưới, bố cục bảng điều khiển dữ liệu |

Yêu cầu tương thích:

- Tránh phụ thuộc vào CSS thử nghiệm, trừ khi được cho phép rõ ràng
- Bảng, văn bản dài, hình ảnh bắt buộc phải định nghĩa chiến lược xử lý tràn
- Template CMS phải tương thích với phạm vi CSS (scope) hiện có của site đích, tránh gây ô nhiễm toàn cục

**Các điểm không được thỏa hiệp trên di động (tương ứng mục #1/#2/#3 của "Danh sách cổng kiểm soát chống rập khuôn AI" ở Bước 4):**

- Xác minh **TẤT CẢ** các breakpoint 320 / 375 / 414 / 768 / 1024 / 1440px, không được chỉ xem trên desktop.
- Không có cuộn ngang: `html, body { overflow-x: clip }` (không dùng `hidden`, để tránh bàn phím/cuộn bị cắt); container gốc dùng `box-sizing: border-box`.
- Văn bản có thể bấm trên di động (nút / điều hướng / liên kết chân trang / CTA) không được xuống hai dòng; khi cần thì nới chiều cao vùng chạm hoặc chuyển sang dạng không phải nút để cho phép xuống dòng.
- Track của lưới dùng `minmax(0, 1fr)` (không dùng `1fr` trần), kết hợp `min-width: 0` để chống tràn flex/grid; `img { max-width: 100% }`.
- Màn hình lớn chỉ thêm, không bớt: chi tiết bổ sung cho desktop không được xóa ngược thông tin cần thiết của di động.
- Không phụ thuộc hover (di động không có hover); phương án thay thế khi chạm dùng `:focus-visible` / trạng thái hiển thị rõ.

### Bước 7: Kiểm tra khả năng truy cập, bảo mật và tính khả dụng

#### Khả năng truy cập

- Độ tương phản màu tối thiểu đạt WCAG AA
- Điều khiển biểu mẫu bắt buộc có label hoặc aria-label
- Truy cập bằng bàn phím: thứ tự Tab, kiểu Focus, Esc để đóng lớp phủ
- Hình ảnh bắt buộc có alt; ảnh trang trí có thể dùng alt rỗng
- Hoạt ảnh phải có thể giảm cấp, tránh nhấp nháy mạnh và hiệu ứng quá mức
- Phản hồi tương tác phải cảm nhận được trong vòng 100ms; tác vụ dài bắt buộc có Loading hoặc chỉ báo tiến độ
- Trạng thái rỗng không được để trống, phải có giải thích, hướng dẫn hoặc CTA

#### Đánh giá thiết kế (bắt buộc với trang phức tạp / luồng then chốt)

- Với trang phức tạp / luồng then chốt / rà soát trực quan trước khi ra mắt, phải xuất báo cáo đánh giá thiết kế theo `design-critique`: rà soát 10 lăng kính + phiếu chấm điểm heuristic của Nielsen + kiểm toán tải nhận thức + kiểm tra UX copy
- Phân cấp kết luận đánh giá: còn vấn đề P0 / P1 chưa giải quyết thì không được tuyên bố "thiết kế đạt"; danh sách vấn đề phải đủ ba yếu tố (vị trí / hiện tượng / đề xuất)

#### Bảo mật frontend

| Mối đe dọa | Biện pháp phòng vệ |
| :--------- | :-------------------------------------------------------------------------------------------------- |
| XSS | Nội dung người dùng xuất ra bắt buộc dùng `htmlspecialchars()` / `v-text` / rà soát `dangerouslySetInnerHTML`; rich text lọc theo danh sách trắng |
| CSRF | Request thay đổi trạng thái bắt buộc kèm Token; Cookie `SameSite=Strict` |
| Thông tin nhạy cảm | Cấm lưu khóa/Token dạng văn bản thuần trong mã frontend hoặc localStorage; dữ liệu nhạy cảm chỉ lưu trong HttpOnly Cookie |
| Quyền truy cập API | Route guard ở frontend + xác thực quyền ở API backend, cấm chỉ dựa vào việc ẩn nút ở frontend |
| Script bên thứ ba | Tài nguyên CDN bắt buộc có `integrity` + `crossorigin`, cấm JS bên thứ ba không đáng tin |

### Bước 8: Phương án triển khai frontend

Xuất phương án triển khai có thể thực thi theo tech stack của dự án:

- Cấu trúc ngữ nghĩa HTML
- Chiến lược đặt tên và phạm vi CSS (BEM/CSS Modules/Scoped CSS/Tailwind/quy ước hiện có của dự án)
- Tách component: component trang, component nghiệp vụ, component cơ sở
- Quản lý trạng thái: trạng thái cục bộ, tham số truy vấn URL, trạng thái toàn cục
- Giao diện dữ liệu: ánh xạ trường, xử lý giá trị rỗng, thông báo lỗi
- Template CMS: thẻ template, escape trường, xóa cache, đường dẫn tài nguyên tĩnh
- Tương tác tác vụ dài: trường API Init/Step/Poll, khoảng thời gian polling, chiến lược hủy/thử lại
- Chọn thư viện component: chọn native, Tailwind, shadcn/ui, Ant Design, Element Plus, v.v. theo tech stack của dự án, và giải thích sự đánh đổi
- Thương hiệu/Banner/biểu tượng/ảnh mạng xã hội: xuất HTML/CSS/SVG hoặc thông số thiết kế, không để tài sản thiết kế dừng ở mô tả bằng chữ

#### Quy chuẩn thư mục dự án

Cấu trúc dự án frontend chung (điều chỉnh theo tech stack):

```
src/
├── api/          # 接口请求层，按模块拆分
├── assets/       # 静态资源（图片/字体/图标）
├── components/   # 公共组件
├── composables/  # 组合式函数（Vue）/ 自定义 Hooks（React）
├── constants/    # 常量与枚举
├── hooks/        # 业务 Hooks
├── layouts/      # 布局组件
├── pages/        # 页面组件
├── router/       # 路由配置
├── store/        # 状态管理
├── styles/       # 全局样式、变量、mixin
├── types/        # TypeScript 类型定义
├── utils/        # 工具函数
└── App.vue / main.ts
```

#### Quy ước đặt tên

| Loại | Quy tắc | Ví dụ |
| :------------- | :----------------- | :--------------------------------- |
| Tệp component | PascalCase | `UserList.vue`、`OrderDetail.tsx` |
| Tiện ích/trang/kiểu dáng | kebab-case (gạch ngang) | `user-info.ts`、`index.scss` |
| Biến | camelCase | `userList`、`isLoading` |
| Hằng số | CHỮ HOA + gạch dưới | `MAX_COUNT`、`API_BASE_URL` |
| Boolean | Tiền tố is/has/should | `isVisible`、`hasPermission` |
| Hàm | Bắt đầu bằng động từ | `getUserInfo()`、`handleSubmit()` |
| Xử lý sự kiện | Tiền tố handle | `handleClick`、`handleChange` |
| Tên lớp CSS | kebab-case / BEM | `user-card`、`card__title--active` |

#### Chuẩn chất lượng mã

| Ngôn ngữ | Quy tắc |
| :------------- | :------------------------------------------------------------------------------- |
| **Chung** | const/let, cấm var; cấm số ma thuật → tách thành hằng số; lồng ≤3 tầng; return sớm để loại bỏ else |
| **JavaScript** | Ưu tiên arrow function; ưu tiên async/await; mảng dùng map/filter/reduce |
| **TypeScript** | Bắt buộc định nghĩa interface/type; cấm any → dùng unknown; tham số và giá trị trả về của hàm bắt buộc chú thích kiểu |
| **Vue** | Tên component nhiều từ; props định nghĩa type/default/validator; computed cấm tác dụng phụ; thận trọng với watch |
| **React** | Function component + Hooks; cấm dùng Hooks trong vòng lặp/điều kiện; trạng thái phẳng hóa; sự kiện bắt đầu bằng handle |

#### Cấu hình nền ESLint / Prettier

| Quy tắc | Giá trị |
| :--------- | :----------------- |
| Thụt lề | 2 dấu cách |
| Dấu nháy | Nháy đơn |
| Dấu chấm phẩy | Bắt buộc có ở cuối câu lệnh |
| Cuối tệp | Giữ một dòng trống |
| Biến không dùng | error |
| console | warn (production: error) |
| Dấu phẩy cuối | chế độ es5 |
| Độ rộng dòng | 100 ký tự |

#### Quy chuẩn triển khai hiệu năng

| Loại | Quy tắc |
| :-------- | :------------------------------------------------------------------------------ |
| Hình ảnh | Nén + định dạng WebP; lazy load bằng `loading="lazy"`; `srcset` responsive |
| Component/route | Route lazy load `() => import()`; component ngoài màn hình đầu tải bất đồng bộ |
| Sự kiện tần suất cao | scroll/resize/input bắt buộc debounce (300ms) hoặc throttle (100ms) |
| Danh sách lớn | >100 mục bắt buộc cuộn ảo, cấm render toàn bộ DOM |
| Tối ưu render | `React.memo`/`useMemo`/`computed` giảm render dư thừa; tránh tạo object/hàm mới trong render |
| Màn hình đầu | Inline CSS quan trọng, tài nguyên không quan trọng dùng `async/defer`; kiểm soát số request ở màn hình đầu |

### Bước 9: Xác minh trên trình duyệt

Bàn giao frontend bắt buộc có bằng chứng xác minh:

| Hạng mục xác minh | Phương pháp |
| -------- | ---------------------------------------------------- |
| Độ khớp thị giác | Ảnh chụp màn hình trình duyệt hoặc đối chiếu thủ công |
| Responsive | Kiểm tra các breakpoint di động/máy tính bảng/desktop |
| Trạng thái tương tác | Click, nhập liệu, gửi, lỗi, trạng thái rỗng |
| Console | Không có lỗi JS / tài nguyên 404 |
| Mạng | Mã trạng thái của các API cốt lõi đúng |
| Hiệu năng | Tài nguyên màn hình đầu không quá lớn, kích thước ảnh hợp lý |
| A11y | Độ tương phản, điều hướng bàn phím, aria/label |
| Tài sản thiết kế | Kích thước, định dạng xuất, vùng an toàn, tính nhất quán thương hiệu |
| Bảo mật | Lọc XSS, CSRF Token, thông tin nhạy cảm không nằm trong mã frontend, quyền API |
| Tác vụ dài | Luồng trạng thái Init/Step/Poll đúng, polling có thể dừng, có thông báo lỗi khi thất bại |
| Chống rập khuôn AI | Đối chiếu từng mục 22 mục của "Danh sách cổng kiểm soát chống rập khuôn AI" ở Bước 4, và đầu trang có dấu tự rà soát `anti-slop: P/H/E/S/R/V` với mỗi chiều ≥3 |
| Đa dạng cấu trúc | Đặt tên cấu trúc vĩ mô của trang này + có khác với các trang khác trong cùng dự án không (mặc định tránh điều hướng N1a + chân trang Ft3) |

> Chống rập khuôn AI (anti-slop) và đa dạng cấu trúc là **ngưỡng bắt buộc khi bàn giao**: mọi sản phẩm frontend trước khi bàn giao phải qua hai cửa này, nếu không phải quay lại sửa.

### Bước 10: Ghi vào bộ nhớ dự án

Sau khi hoàn tất thiết kế frontend, ghi các quyết định then chốt vào bộ nhớ dự án (xem `project-memory-management.md`):

- Ghi token của hệ thống thiết kế, cặp phông chữ, bảng màu, quy ước component và quy chuẩn breakpoint
- Ghi cấu trúc trang, mẫu tương tác, phong cách thiết kế và yêu cầu về khả năng truy cập
- Ghi quy chuẩn thương hiệu, kích thước Banner, phong cách biểu tượng, thông số ảnh mạng xã hội
- Ghi biến template CMS, ánh xạ trường và quy ước đường dẫn tài nguyên tĩnh

## Quốc tế hóa (i18n)

> Bật mục này khi dự án cần hỗ trợ đa ngôn ngữ, đa khu vực hoặc nhiều múi giờ.

**Điều kiện kích hoạt**: dự án yêu cầu ≥2 ngôn ngữ / cùng một giao diện cần hiển thị định dạng khác nhau theo khu vực / thông báo API cần chuyển theo ngôn ngữ của client / back office cần quản lý nội dung đa ngôn ngữ.

**Quy tắc cốt lõi**:

- Mọi văn bản người dùng nhìn thấy đều tách ra gói ngôn ngữ, không hardcode trong component
- Khóa gói ngôn ngữ đặt tên theo `module.ngữ cảnh.khóa`, mỗi khóa kèm chú thích nơi xuất hiện
- Placeholder dùng biến nội suy, số nhiều dùng ICU MessageFormat, không viết biểu thức ba ngôi
- Dự án chỉ định ngôn ngữ fallback, khi thiếu khóa thì quay về ngôn ngữ mặc định thay vì hiển thị tên khóa
- Ngày/số/tiền tệ/phần trăm dùng `Intl.*Format`, múi giờ thống nhất lưu UTC và chuyển đổi khi hiển thị
- Cấu trúc gói ngôn ngữ: `locales/{locale}.json` + bộ nạp `index.js` tải bất đồng bộ theo locale

**Quy ước đa ngôn ngữ cho API**: client truyền ngôn ngữ qua header `Accept-Language` hoặc tiền tố URL; server trả thông báo lỗi và nhãn enum theo ngôn ngữ của request; giá trị enum nghiệp vụ giữ độc lập với ngôn ngữ, nhãn hiển thị do frontend ánh xạ theo locale; API trả về timestamp ISO 8601 và số gốc, việc định dạng do frontend xử lý.

**Điểm xác minh**: mọi văn bản hiển thị đã được tách ra / placeholder số nhiều dùng quy tắc ICU / khóa thiếu có fallback / hoàn thành kiểm tra phủ đầy đủ cho ít nhất 2 ngôn ngữ.

## Định dạng đầu ra

````markdown
## Phương án thiết kế frontend

### 1. Mục tiêu trang

- **Loại trang**: [Website giới thiệu/Back office/H5/Template CMS]
- **Tài sản thiết kế**: [Trang/Thương hiệu/Banner/Biểu tượng/Ảnh mạng xã hội]
- **Người dùng mục tiêu**: [Vai trò người dùng]
- **Tác vụ cốt lõi**: [Giải thích trong một câu]

### 2. Chiến lược UX

- **Mô hình thiết kế**: [Double Diamond/AIDA/Hành trình người dùng/Khác]
- **Đề xuất giá trị màn hình đầu**: [Giải thích]
- **CTA chính**: [Giải thích]

### 3. Kiến trúc thông tin

| Khối     | Nội dung   | Ưu tiên   | Giải thích   |
| -------- | ------ | -------- | ------ |
| [Tên khối] | [Nội dung] | P0/P1/P2 | [Giải thích] |

### 4. Quy chuẩn thị giác và thương hiệu

| Hạng mục          | Giá trị                  | Công dụng       |
| ------------- | ------------------- | ---------- |
| Phong cách thiết kế      | [Phong cách]              | [Tình huống áp dụng] |
| Primary Color | [Màu/token]        | [Công dụng]     |
| Cặp phông chữ      | [Tiêu đề/Nội dung]         | [Công dụng]     |
| Quy tắc Logo    | [Khoảng cách an toàn/Kích thước tối thiểu] | [Giải thích]     |

### 5. Component và trạng thái

| Component   | Trạng thái                           | Hành vi   |
| ------ | ------------------------------ | ------ |
| Button | default/hover/loading/disabled | [Hành vi] |

### 6. Thông số tài sản thiết kế

| Tài sản   | Kích thước/Định dạng | Vùng an toàn | Yêu cầu xuất |
| ------ | --------- | ------ | -------- |
| Banner | [Kích thước]    | [Giải thích] | [Định dạng]   |
| Icon   | [Kích thước]    | [Giải thích] | SVG/PNG  |

### 7. Chiến lược responsive

| Breakpoint   | Bố cục   | Lưu ý |
| ------ | ------ | -------- |
| mobile | [Bố cục] | [Giải thích]   |

### 8. Ghi chú triển khai

```[ngôn ngữ/framework]
[Cấu trúc hoặc mã component then chốt]
```

### 9. Danh sách kiểm tra xác minh

| Hạng mục kiểm tra     | Trạng thái        | Bằng chứng        |
| ---------- | ----------- | ----------- |
| Responsive     | Đạt/Không đạt | [Ảnh chụp/Các bước] |
| Lỗi console | Đạt/Không đạt | [Kết quả]      |
| Khả năng truy cập   | Đạt/Không đạt | [Kết quả]      |
| Bảo mật     | Đạt/Không đạt | [Kết quả]      |
````

## Tiêu chuẩn chất lượng

- Không được chỉ đưa ra mô tả thẩm mỹ trừu tượng, phải đưa ra bố cục, component, trạng thái và token có thể thực thi
- Phải giải thích phong cách thiết kế, màu sắc, phông chữ, khoảng cách, thương hiệu và quy tắc component
- Yêu cầu về thương hiệu/Banner/biểu tượng/ảnh mạng xã hội phải xuất kích thước, định dạng xuất, vùng an toàn và tiêu chí nghiệm thu
- Tương tác then chốt phải bao phủ các trạng thái Loading/Empty/Error/Disabled
- Tác vụ dài phải dùng Init → Step → Poll; frontend phải cung cấp tiến độ, lỗi, thử lại/hủy và chống gửi trùng
- Vùng chạm trên di động không được nhỏ hơn 44px
- Biểu mẫu phải có quy tắc kiểm tra hợp lệ và thông báo lỗi
- Nội dung người dùng xuất ra trang phải được escape, template CMS phải tránh XSS
- Hình ảnh phải có kích thước, tỷ lệ, alt và chiến lược giảm cấp
- Phải giải thích breakpoint responsive và cách xử lý tràn
- Sản phẩm frontend phải qua "Danh sách cổng kiểm soát chống rập khuôn AI" 22 mục + dấu tự rà soát trước khi xuất (sáu chiều đều ≥3), và cấu trúc vĩ mô phải khác với các trang khác trong cùng dự án
- Bàn giao frontend phải kèm phương pháp hoặc bằng chứng xác minh trên trình duyệt
- Độ sâu lồng CSS ≤3, z-index phải được quản lý thống nhất, cấm hardcode màu
- Bảo mật frontend phải kiểm tra từng mục: lọc XSS, CSRF Token, thông tin nhạy cảm không vào localStorage, quyền API do backend đảm bảo cuối cùng
- Trang phức tạp / luồng then chốt phải kèm kết luận đánh giá thiết kế (10 lăng kính + phiếu điểm + kiểm toán tải nhận thức, không còn P0/P1 chưa giải quyết, xem `design-critique`)
- Đặt tên theo quy chuẩn: component PascalCase, tiện ích kebab-case, boolean tiền tố is/has, hàm bắt đầu bằng động từ
- TypeScript cấm any, chữ ký hàm phải chú thích kiểu đầy đủ
- Cấu hình nền ESLint/Prettier phải xuất đủ bốn mục: 2 dấu cách/nháy đơn/dấu chấm phẩy/dòng trống cuối tệp

## Ba cổng kiểm tra Cấu trúc / Bố cục / Thị giác (bắt buộc khi sửa cấu trúc HTML/biểu mẫu/CSS/bố cục/template back office)

> **Nguyên tắc cốt lõi**: `php -l` và các hook hiện có **hoàn toàn không bao phủ** cấu trúc HTML/CSS — thẻ không đóng, khối cấp block lồng trong `<p>`, thay đổi ngữ nghĩa container, CSS đẩy phần tử thao tác được ra ngoài vùng nhìn thấy, thì `php -l` vẫn xanh, hook không báo. Bắt buộc phải kiểm tra tường minh; `php -l` qua ≠ cấu trúc đúng. Hễ đồng thời có JS inline (`window.open`/onclick/`<script>`), thì phải thực hiện cả quy tắc này lẫn "Ba cổng kiểm tra JS inline" trong `javascript-development.md`.

**Điều kiện kích hoạt (khớp bất kỳ mục nào)**: sửa cấu trúc thẻ HTML (div↔p / block↔inline / lồng container) ｜ sửa biểu mẫu (input/select/button/lối gửi) ｜ sửa CSS (gồm style inline, body overflow, định vị, chiều cao, flex) ｜ sửa template back office/bố cục trang front office.

**Ba cổng kiểm tra bắt buộc**:

1. **Kiểm tra lồng và ghép cặp thẻ**: dùng Python phân tích tệp đã sửa, kiểm tra cân bằng đóng/mở thẻ, cấm lồng block trong `<p>`; trích `<?php...?>`/`<?=...?>` thành placeholder để tránh biến PHP gây nhiễu. Nếu FAIL phải quay về nguồn `Read` để xác nhận hình thái thực (phân biệt cấu trúc thật với artifact do trích xuất).
2. **Kiểm tra khả năng tiếp cận phần tử thao tác**: `grep` tệp đã sửa, xác nhận lối gửi/thao tác không bị `overflow:hidden` cắt, không bị chiều cao/định vị của container cha đẩy ra ngoài; body của popup không `hidden`; cấm `<button type=submit>` (lối inline logic tự chứa trong một tệp). FAIL→sửa trước rồi mới sang bước tiếp.
3. **Khẳng định bố cục khách quan (khả năng hiển thị DOM + breakpoint di động, thay cho ảnh chụp)**: dùng Playwright `evaluate` khẳng định với các phần tử thao tác then chốt rằng `getBoundingClientRect()` nằm trong viewport và `getComputedStyle(el).overflow !== 'hidden'`, xuất pass/fail xác định (khách quan, không phải nhìn ảnh chủ quan). **Mức sàn bắt buộc cho breakpoint di động**: cả bốn mức 320 / 375 / 414 / 768 px đều phải — `html,body { overflow-x: clip }` (cấm `hidden`) không có cuộn ngang; văn bản bấm được (nút/điều hướng/liên kết chân trang/CTA) cấm hai dòng; grid track chứa ảnh dùng `minmax(0,1fr)`; tiêu đề section trên di động thu về một cột. Trang back office phải đăng nhập một lần lấy cookie rồi mới chạy; trình duyệt/headless không khả dụng → phải ghi rõ "bố cục chưa khẳng định bằng DOM" như một giới hạn đã biết, không được lặng lẽ bỏ qua.

**Component tương tác đủ 8 trạng thái**: mọi component tương tác thêm mới/sửa đổi (nút/ô nhập/dropdown/tag/công tắc/thẻ/popup/Toast/tải lên, v.v.), CSS bắt buộc bao phủ đủ 8 trạng thái: `default·hover·:focus-visible·:active·disabled·loading·error·success`, mỗi trạng thái đều có kiểu dáng thật (không chỉ để sẵn tên lớp làm chỗ giữ). `:focus-visible` phải có vòng nhìn thấy với tương phản ≥3:1 và xuất hiện tức thì; `loading/error/success` dùng `data-state` thật hoặc tên lớp để điều khiển kiểu dáng. Thiếu trạng thái thì coi là cấu trúc không đầy đủ.

**Phản mẫu thị giác (áp dụng cho: trang viết mới/front office; trường hợp tồn đọng back office dùng hệ template gốc được miễn)**: cấm thoái hóa về bộ ba template chung (nền gradient tối + phát sáng neon + kính mờ + nút viên thuốc); heading/display luôn `font-style: normal` (cấm từ nhấn mạnh in nghiêng); cấm nhãn cột trái treo (hanging header) và eyebrow đánh số chương; cấm chrome giả vẽ tay (thanh địa chỉ trình duyệt giả/khung điện thoại giả/cửa sổ mã giả); cấm bịa dữ liệu/chỉ số (số liệu, lời chứng thực, tường logo mà người dùng chưa cung cấp đều cấm, dùng số liệu thật hoặc khối giữ chỗ đánh dấu "chỉ số chờ xác nhận").

**Khoanh vùng thay đổi trên trang tồn đọng (tiêu chuẩn miễn trừ, L1)**: khi động đến cấu trúc/biểu mẫu/CSS/bố cục của **trang tồn đọng** (không viết mới, không tái cấu trúc cả trang), phạm vi khẳng định của ba cổng kiểm tra và breakpoint di động/8 trạng thái component **= phần tử thay đổi lần này và container trực tiếp của nó**; việc cả trang tồn đọng chưa đạt tiêu chuẩn mới theo lịch sử **không nằm trong phạm vi sửa lần này** — chỉ cần ghi rõ "giới hạn tồn đọng đã biết", cấm lặng lẽ bỏ qua, cũng cấm nhân một thay đổi nhỏ để khởi động cải tạo responsive toàn site (nghiệm thu không được nở rộng). Trang viết mới/tái cấu trúc cả trang/component tương tác mới vẫn thực hiện theo mức sàn bắt buộc đầy đủ.

**Loại thay đổi → ma trận kiểm tra tối thiểu (chống bỏ sót)**:

| Loại thay đổi | Kiểm tra tối thiểu bắt buộc |
| --- | --- |
| JS inline (window.open/onclick/`<script>`) | Node ghép cặp dấu nháy + features không rỗng ở phần kết (`javascript-development.md`) |
| Cấu trúc HTML (div↔p/lồng container) | Python ghép cặp thẻ + block trong p |
| Biểu mẫu / lối gửi | grep khả năng tiếp cận (overflow/height/button) |
| Component tương tác (nút/ô nhập/dropdown/thẻ/popup/Toast, v.v.) | Đối chiếu đủ kiểu dáng 8 trạng thái |
| CSS / bố cục / popup | grep overflow:hidden + khẳng định khả năng hiển thị DOM + breakpoint di động (320/375/414/768px) |
| PHP chứa bất kỳ loại nào ở trên | Cộng dồn tất cả |

## Cơ chế dự phòng khi thất bại

| Bước | Điều kiện thất bại | Mục tiêu quay lui | Đường leo thang khi không thể khôi phục |
| ------------------------------------ | -------------------------------------------- | ------------------------------------------ | -------------------------------------- |
| Bước 1: Phân tích yêu cầu và bối cảnh | Mục tiêu trang hoặc vai trò người dùng chưa rõ | Liệt kê 2-3 giả thuyết loại trang/tài sản để người dùng chọn | Xuất danh sách câu hỏi làm rõ, chờ người dùng xác nhận |
| Bước 2: Tư duy thiết kế và chiến lược UX | Lộ trình người dùng hoặc mục tiêu chuyển đổi chưa rõ | Dùng hành trình người dùng tối thiểu và bản nháp AIDA | Xuất danh sách giả thuyết UX |
| Bước 3: Kiến trúc thông tin và phân cấp nội dung | Thiếu tư liệu nội dung | Tạo khung cấu trúc và đánh dấu nội dung/hình ảnh cần bổ sung | Xuất danh sách thiếu hụt tư liệu |
| Bước 4: Phong cách thị giác, thương hiệu và hệ thống thiết kế | Không có quy chuẩn thương hiệu | Dùng hệ thống thiết kế trung tính, đánh dấu token có thể thay thế | Yêu cầu người dùng cung cấp màu thương hiệu/site tham khảo |
| Bước 5: Component, trạng thái tương tác và thông số tài sản | Quy trình nghiệp vụ hoặc thông số tài sản chưa đầy đủ | Bao phủ các trạng thái chung và kích thước chuẩn, trạng thái phức tạp đánh dấu chờ xác nhận | Xuất bản nháp máy trạng thái/thông số tài sản |
| Bước 6: Responsive và tương thích | Thiết bị mục tiêu chưa rõ | Mặc định mobile-first + nâng cao cho desktop | Đánh dấu giả định phạm vi tương thích |
| Bước 7: Khả năng truy cập, bảo mật và tính khả dụng | Không đo được độ tương phản, thiếu nền tảng bảo mật hoặc hành vi bàn phím không dùng được | Xuất danh sách kiểm tra và các bước xác minh thủ công | Đánh dấu các mục chưa đo thực tế |
| Bước 8: Phương án triển khai frontend | Chưa rõ tech stack | Xuất phương án HTML/CSS chung, tránh mã riêng cho framework | Yêu cầu người dùng xác nhận tech stack |
| Bước 9: Xác minh trên trình duyệt | Không có môi trường chạy | Xuất các bước xác minh cục bộ, đánh dấu chưa chụp ảnh | Chờ người dùng cung cấp địa chỉ chạy hoặc ảnh chụp |
| Bước 10: Ghi vào bộ nhớ dự án | Hệ thống bộ nhớ dự án không khả dụng | Xuất các quyết định thiết kế frontend ra tệp cục bộ | Đánh dấu "quy chuẩn thiết kế chưa được lưu lại", nhắc người dùng tự lưu thủ công |


> Quy ước thống nhất về số lần thử lại xem `delivery-assurance.md` mục "Đường cơ sở thử lại khi thất bại"; bảng này chỉ liệt kê các điểm khác biệt (mục tiêu quay lui / đường leo thang).
## Reference liên quan

- **design-audit**（Kiểm toán và cải tạo thiết kế）— **Cải tạo trang hiện có**: trước tiên kiểm toán và thu thập bằng chứng (căn chỉnh bố cục / phân cấp / màu sắc và chủ đề / trạng thái thành phần / chuyển động / tính xác thực của nội dung văn bản / responsive), sau đó sửa theo từng đợt theo thứ tự ưu tiên; bao gồm các anti-pattern theo từng ngành, tham số micro-interaction, nguồn cảm hứng và cổng kiểm soát cứng khi bàn giao
- **code-generation**（Sinh mã）— Sinh cấu trúc trang, kiểu dáng (style) và mã thành phần dựa trên phương án thiết kế frontend
- **design-critique**（Đánh giá thiết kế）— Rà soát thiết kế cho các trang phức tạp / luồng quan trọng: 10 lăng kính, thẻ chấm điểm heuristic, kiểm toán tải nhận thức, kiểm tra văn bản UX
- **code-review**（Review mã）— Review khả năng truy cập, hiệu năng, bảo mật và độ bao phủ trạng thái của phần triển khai frontend
- **test-generation**（Sinh test case）— Sinh test cho tương tác, biểu mẫu, responsive và thành phần
- **doc-generation**（Sinh tài liệu）— Biên soạn design system và đặc tả thành phần thành tài liệu
- **cms-development**（Phát triển tùy biến CMS）— Với trang template CMS, tham khảo biến template, cơ chế escape đầu ra và quy chuẩn cache của nó
- **project-memory-management**（Quản lý bộ nhớ dự án）— Ghi lại design token, quy ước thành phần và quy chuẩn breakpoint
