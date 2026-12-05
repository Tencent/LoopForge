---
name: ui-ux-pro-max-vi
description: >-
  Hệ thống thiết kế UI/UX Pro Max từ SkillHub (35 bộ dữ liệu ngành, bảng màu, Google Fonts, React/Tailwind/Three.js). Kích hoạt khi thiết kế giao diện web/mobile, hệ thống thiết kế và kiểm định UX.
---


# UI/UX Pro Max - Trí tuệ thiết kế

## Hướng dẫn nhanh (Quick Guide)

- **Làm gì**: Cung cấp đề xuất thiết kế theo mức độ ưu tiên từ cơ sở dữ liệu cục bộ có thể tìm kiếm (phong cách, bảng màu, cặp phông chữ, loại sản phẩm, quy tắc UX, biểu tượng, hiệu ứng chuyển động GSAP, loại biểu đồ).
- **Khi nào dùng**: Khi thiết kế và rà soát trang, thành phần giao diện, phối màu, kiểu chữ, bố cục, khả năng tiếp cận, hiệu ứng chuyển động hoặc trực quan hóa dữ liệu; không áp dụng cho các tác vụ thuần backend, API/cơ sở dữ liệu, hiệu năng phi trực quan và hạ tầng.
- **Các bước cốt lõi**: ① Xác định vị trí `<skill-root>` và đảm bảo Python 3.x khả dụng; ② Dùng `search.py "<query>" --domain <domain>` để tìm kiếm theo tác vụ; ③ Định vị trọng tâm theo thứ tự ưu tiên 1→10 từ các nhóm quy tắc như khả năng tiếp cận, tương tác chạm, hiệu năng; ④ Đọc `references/quick-reference.md` và `references/pro-rules.md` khi cần để lấy quy tắc chi tiết và triển khai.
- **Khả năng truy cập nội địa**: Toàn bộ dữ liệu và script tìm kiếm đều nằm cục bộ trong thư mục skill (CSV + Python, không có phụ thuộc bên ngoài), không cần kết nối mạng hay dịch vụ nước ngoài.

Cơ sở dữ liệu có thể tìm kiếm gồm các quy tắc thiết kế UI/UX kèm đề xuất theo mức độ ưu tiên: 84 phong cách, 192 bảng màu, 74 cặp phông chữ, 192 loại sản phẩm kèm quy tắc suy luận, 98 hướng dẫn UX, 104 mục biểu tượng, 16 bộ thiết lập sẵn chuyển động GSAP và 25 loại biểu đồ trên 22 stack công nghệ.

## Khi nào áp dụng

Sử dụng Skill này khi tác vụ liên quan đến **cấu trúc UI, quyết định thiết kế trực quan, mẫu tương tác hoặc kiểm soát chất lượng trải nghiệm người dùng**: thiết kế trang mới, tạo/tái cấu trúc thành phần UI, chọn hệ thống màu sắc/kiểu chữ/khoảng cách/bố cục, rà soát UI về UX/khả năng tiếp cận/tính nhất quán, triển khai điều hướng/hoạt ảnh/hành vi đáp ứng (responsive) hoặc cải thiện chất lượng cảm nhận và khả năng sử dụng.

Bỏ qua Skill này đối với logic thuần backend, thiết kế API/cơ sở dữ liệu, tối ưu hiệu năng phi trực quan, hạ tầng/DevOps hoặc các script phi trực quan — trừ khi tác vụ làm thay đổi cách một thành phần **hiển thị, tạo cảm giác, chuyển động hoặc được tương tác**.

## Danh mục quy tắc theo mức độ ưu tiên

*Tuân theo thứ tự ưu tiên 1→10 để quyết định danh mục nào cần tập trung trước; sử dụng `--domain <Domain>` để truy vấn chi tiết đầy đủ. Toàn bộ nội dung quy tắc cho từng danh mục nằm trong `references/quick-reference.md` — hãy đọc theo nhu cầu thay vì nạp toàn bộ mỗi lần.*

| Thứ tự ưu tiên | Danh mục | Tác động | Domain | Điểm kiểm tra chính (Bắt buộc có) | Mẫu phản thiết kế (Cần tránh) |
|----------------|----------|----------|--------|-----------------------------------|-------------------------------|
| 1 | Khả năng tiếp cận | CRITICAL | `ux` | Độ tương phản 4.5:1, Alt text, Điều hướng bàn phím, Aria-labels | Xóa focus ring, Nút chỉ có biểu tượng mà không có nhãn |
| 2 | Chạm & Tương tác | CRITICAL | `ux` | Kích thước tối thiểu 44×44px, Khoảng cách 8px+, Phản hồi đang tải | Chỉ dựa vào hover, Thay đổi trạng thái tức thì (0ms) |
| 3 | Hiệu năng | HIGH | `ux` | WebP/AVIF, Tải lười (Lazy loading), Dự trữ không gian (CLS &lt; 0.1) | Layout thrashing, Cumulative Layout Shift |
| 4 | Lựa chọn phong cách | HIGH | `style`, `product` | Phù hợp loại sản phẩm, Nhất quán, Biểu tượng SVG (không dùng emoji) | Trộn lẫn flat và skeuomorphic tùy tiện, Dùng emoji làm biểu tượng |
| 5 | Bố cục & Đáp ứng (Responsive) | HIGH | `ux` | Breakpoint theo hướng mobile-first, Thẻ meta viewport, Không cuộn ngang | Cuộn ngang, Chiều rộng container cố định bằng px, Vô hiệu hóa zoom |
| 6 | Kiểu chữ & Màu sắc | MEDIUM | `typography`, `color` | Cỡ chữ cơ sở 16px, Line-height 1.5, Token màu ngữ nghĩa | Chữ nội dung chính &lt; 12px, Xám trên nền xám, Mã hex thô trong thành phần |
| 7 | Hoạt ảnh | MEDIUM | `ux`, `gsap` | Thời lượng 150–300ms, Chuyển động truyền tải ý nghĩa, Tính liên tục không gian | Hoạt ảnh chỉ mang tính trang trí, Tạo hoạt ảnh width/height, Thiếu reduced-motion |
| 8 | Biểu mẫu & Phản hồi | MEDIUM | `ux` | Nhãn hiển thị rõ ràng, Lỗi đặt gần trường nhập, Văn bản trợ giúp, Tiết lộ lũy tiến | Nhãn chỉ dùng placeholder, Chỉ báo lỗi ở đầu trang, Nhồi nhét quá tải ngay từ đầu |
| 9 | Mẫu điều hướng | HIGH | `ux` | Nút quay lại dễ đoán, Thanh điều hướng dưới cùng ≤5 mục, Deep linking | Điều hướng quá tải, Hành vi quay lại bị lỗi, Không có deep link |
| 10 | Biểu đồ & Dữ liệu | LOW | `chart` | Chú giải (Legends), Tooltips, Màu sắc dễ tiếp cận | Chỉ dựa vào màu sắc để truyền tải ý nghĩa |

Để xem danh sách quy tắc đầy đủ cho từng danh mục (toàn bộ ~98 hướng dẫn UX kèm lý giải), hãy đọc `references/quick-reference.md`. Để xem các quy tắc trau chuốt riêng cho ứng dụng (biểu tượng, phản hồi chạm, độ tương phản chế độ tối, vùng an toàn) và danh sách kiểm tra chuẩn trước khi bàn giao, hãy đọc `references/pro-rules.md`.

---

## Chạy công cụ tìm kiếm

Script tìm kiếm nằm ngay trong thư mục của skill này, không nằm trong thư mục dự án. Xuyên suốt tài liệu này, `<skill-root>` có nghĩa là **thư mục chứa tệp `SKILL.md` này** — hãy xác định vị trí của nó một lần ở đầu quy trình làm việc (nơi skill này được cài đặt: thư mục skills, thư mục plugin hoặc các thư mục tương đương), sau đó gọi script và đọc bất kỳ tệp dữ liệu/tham chiếu nào theo đường dẫn tương đối với nó. Không giả định thư mục làm việc hiện tại của bạn là thư mục skill, và không mã hóa cứng bất kỳ đường dẫn cài đặt riêng theo host nào — skill này hoạt động trên nhiều skill host khác nhau (Claude Code / Deep Code / Cursor / các host khác):

```bash
python "<skill-root>/scripts/search.py" "<query>" --domain <domain>
```

Nếu môi trường thực thi của bạn tình cờ cung cấp biến trỏ tới thư mục gốc plugin/skill, bạn có thể thay thế cho `<skill-root>` (ví dụ `CLAUDE_PLUGIN_ROOT` trong bản cài đặt plugin Claude Code) — đây là một tiện ích tùy chọn, không bao giờ là yêu cầu bắt buộc; dạng placeholder ở trên hoạt động ở mọi nơi.

Nếu không tìm thấy `python`, hãy thử `python3`, rồi đến `py -3`. Yêu cầu Python 3.x, không có phụ thuộc bên ngoài (xem README để biết hướng dẫn cài đặt nếu thiếu Python).

## Ví dụ minh họa tối giản

**Ví dụ 1 — tìm kiếm theo domain mục tiêu.** Điều kiện tiên quyết: Có sẵn Python 3.x. Lệnh gọi:

```bash
python "<skill-root>/scripts/search.py" "saas dashboard dark" --domain color -n 2
```

Trích đoạn đầu ra thực tế (đã rút gọn):

```
## UI Pro Max Search Results
**Domain:** color | **Query:** saas dashboard dark
**Source:** colors.csv | **Found:** 2 results

### Result 1
- **Product Type:** Financial Dashboard
- **Primary:** #0F172A
- **Background:** #020617
- **Notes:** Dark bg + green positive indicators
```

**Ví dụ 2 — tạo hệ thống thiết kế.** Lệnh gọi:

```bash
python "<skill-root>/scripts/search.py" "beauty spa wellness service" --design-system -p "Serenity Spa"
```

Trích đoạn đầu ra thực tế (đã rút gọn):

```
TARGET: Serenity Spa - RECOMMENDED DESIGN SYSTEM
--- PATTERN ---
  Name: Hero-Centric + Social Proof
--- STYLE ---
  Name: Soft UI Evolution
--- COLORS ---
  Primary:    #EC4899   (--color-primary)
  Background: #FDF2F8   (--color-background)
```

## Thoát lỗi và Lỗi môi trường

Script trả về mã thoát 0 mỗi khi chạy hoàn tất — bao gồm cả lần tìm kiếm có 0 kết quả (`Found: 0 results` kèm ghi chú rõ ràng "no database match"). Hãy chẩn đoán theo triệu chứng, không dựa vào mã thoát:

| Triệu chứng bạn quan sát được | Nguyên nhân | Hành động |
|-------------------------------|-------------|-----------|
| `command not found: python` (hoặc `can't open file ... search.py`) | Thiếu trình thông dịch, hoặc sai đường dẫn `<skill-root>` | Thử lại với `python3`, rồi đến `py -3`; nếu vẫn thiếu, thông báo cho người dùng rằng cần có Python 3.x (ngoài ra không có phụ thuộc bên ngoài nào khác). Nếu đường dẫn sai, hãy xác định lại thư mục chứa tệp `SKILL.md` này — không đoán đường dẫn cài đặt. |
| `FileNotFoundError` / `KeyError` nhắc đến tệp `.csv` | Thư mục `data/` của skill bị thiếu hoặc không đầy đủ | Báo cho người dùng biết bản cài đặt skill chưa đầy đủ (các tệp dữ liệu CSV trong `<skill-root>/data/` phải tồn tại); không tự bịa nội dung cơ sở dữ liệu để lấp khoảng trống. |
| `Found: 0 results` | Truy vấn không khớp với cơ sở dữ liệu (vấn đề từ khóa, không phải lỗi hệ thống) | Thử lại một lần với từ khóa rộng hơn/khác đi (xem mục xử lý 0 kết quả bên dưới); nếu vẫn trống, quay về dùng bảng ưu tiên và nêu rõ điều đó. |
| Kết quả có vẻ lạc đề | Domain được tự động nhận diện đã định tuyến nhầm các thuật ngữ trùng lặp | Chạy lại với `--domain` được chỉ định rõ ràng. |

Không có truy cập mạng và không có bộ nhớ đệm: mỗi lần gọi đều đọc các tệp CSV cục bộ, vì vậy một truy vấn lặp lại sau khi sửa lỗi sẽ trả về cùng kết quả — nếu nó đã thất bại một lần do vấn đề đường dẫn hoặc dữ liệu, nó sẽ tiếp tục thất bại cho đến khi vấn đề đó được khắc phục.

## Quy trình làm việc

### Bước 1: Phân tích yêu cầu người dùng

Trích xuất từ yêu cầu của người dùng:
- **Loại sản phẩm**: SaaS, thương mại điện tử, portfolio, bảng điều khiển (dashboard), giải trí, công cụ, năng suất hoặc kết hợp
- **Đối tượng mục tiêu & bối cảnh**: nhóm tuổi, bối cảnh sử dụng (di chuyển, thư giãn, làm việc)
- **Từ khóa phong cách**: vui nhộn, rực rỡ, tối giản, chế độ tối, ưu tiên nội dung, đắm chìm và các phong cách tương tự
- **Stack**: phát hiện từ dự án — kiểm tra các dependency trong `package.json` (react/next/vue/svelte/nuxt/@angular), `pubspec.yaml` (Flutter), `*.xcodeproj`/`Package.swift` (SwiftUI), `composer.json` (Laravel) hoặc các dấu hiệu nhận biết React Native (`app.json` + dependency `react-native`). Nếu không phát hiện được gì, hãy hỏi người dùng hoặc mặc định là `html-tailwind`. **Không bao giờ tự giả định stack** — một giá trị mặc định được gán cứng sẽ âm thầm định tuyến sai mọi đề xuất.

### Bước 2: Tạo hệ thống thiết kế (BẮT BUỘC cho các trang/dự án mới)

Luôn bắt đầu với `--design-system` để nhận các đề xuất toàn diện kèm lý giải:

```bash
python "<skill-root>/scripts/search.py" "<product_type> <industry> <keywords>" --design-system [-p "Project Name"]
```

Lệnh này tìm kiếm song song trên các domain product/style/color/landing/typography, áp dụng các quy tắc suy luận từ `ui-reasoning.csv`, và trả về mẫu bố cục, phong cách, màu sắc, kiểu chữ, hiệu ứng và các mẫu phản thiết kế cần tránh.

**Ví dụ:**
```bash
python "<skill-root>/scripts/search.py" "beauty spa wellness service" --design-system -p "Serenity Spa"
```

### Bước 2b: Lưu trữ hệ thống thiết kế (Mẫu Master + Ghi đè)

Để lưu hệ thống thiết kế phục vụ truy xuất qua nhiều phiên làm việc, hãy thêm `--persist` **và luôn truyền `--output-dir` trỏ tới thư mục gốc dự án** — nếu không có cờ này, các tệp sẽ được ghi tương đối theo thư mục mà công cụ tình cờ chạy từ đó:

```bash
python "<skill-root>/scripts/search.py" "<query>" --design-system --persist -p "Project Name" --output-dir "<project-root>"
```

Lệnh này tạo ra:
- `design-system/<project-slug>/MASTER.md` — Nguồn chân lý toàn cục (Global Source of Truth)
- `design-system/<project-slug>/pages/` — Thư mục chứa các phần ghi đè riêng cho từng trang

Với phần ghi đè riêng cho từng trang, hãy thêm `--page "dashboard"` để tạo thêm `design-system/<project-slug>/pages/dashboard.md`.

Nếu `design-system/<project-slug>/MASTER.md` đã tồn tại, `--persist` **sẽ bỏ qua việc ghi và giữ nguyên tệp đó** trừ khi bạn truyền thêm `--force` — hãy kiểm tra xem tệp đã tồn tại chưa (và đọc nó) trước khi tạo lại, để không âm thầm làm mất các quyết định trước đó mà người dùng hoặc đồng đội đã thực hiện.

**Truy xuất khi xây dựng một trang cụ thể:**
1. Đọc `design-system/<project-slug>/MASTER.md`
2. Kiểm tra xem `design-system/<project-slug>/pages/<page-name>.md` có tồn tại không — nếu có, các quy tắc trong đó sẽ ghi đè Master
3. Nếu không, chỉ sử dụng các quy tắc từ Master
### Bước 2c: Thanh tinh chỉnh thiết kế (tùy chọn)

Ba thanh trượt tùy chọn từ 1-10 giúp tinh chỉnh đầu ra của `--design-system` mà không làm thay đổi truy vấn của bạn. Thêm bất kỳ tổ hợp nào của chúng vào cùng một lệnh:

```bash
python "<skill-root>/scripts/search.py" "<query>" --design-system --variance <1-10> --motion <1-10> --density <1-10>
```

| Thanh tinh chỉnh | Thấp (1-3) | Trung bình (4-7) | Cao (8-10) |
|------|-----------|-----------|-------------|
| `--variance` | Căn giữa / tối giản (ưu tiên các nhóm phong cách Tối giản - Minimalism) | Cân bằng / hiện đại | Táo bạo / bất đối xứng (ưu tiên Brutalism, Bento Grids) |
| `--motion` | Vi tương tác tinh tế | Chuyển động cuộn / so le tiêu chuẩn | Điều phối chuyển động phức tạp (pin, Flip, SplitText) |
| `--density` | Thoáng rộng (thang khoảng cách 24-96px) | Tiêu chuẩn (16-64px, mặc định hiện tại) | Dày đặc / bảng điều khiển (thang khoảng cách 8-32px) |

- `--motion` đính kèm đoạn mã GSAP sẵn sàng sử dụng (kèm ghi chú theo framework, Nên/Không nên và ghi chú hiệu năng) được lấy từ `--domain gsap`, khớp với cấp độ đã xác định (Subtle/Standard/Complex).
- `--density` ghi đè bảng biến CSS `--space-*` trong đầu ra ASCII/markdown/MASTER.md — dùng cho bảng điều khiển (cao) so với trang tiếp thị (thấp) mà không cần chỉnh sửa thủ công các token.
- Nếu không đặt một thanh tinh chỉnh nào đó, phần đầu ra tương ứng sẽ được giữ nguyên như trước (không thay đổi hành vi).

**Ví dụ:**
```bash
python "<skill-root>/scripts/search.py" "internal analytics dashboard" --design-system --variance 8 --motion 7 --density 8 -p "Ops Console"
```

### Bước 3: Bổ sung bằng tìm kiếm chi tiết (khi cần)

```bash
python "<skill-root>/scripts/search.py" "<keyword>" --domain <domain> [-n <max_results>]
```

| Nhu cầu | Domain | Ví dụ |
|------|--------|---------|
| Mẫu theo loại sản phẩm | `product` | `--domain product "entertainment social"` |
| Thêm tùy chọn phong cách | `style` | `--domain style "glassmorphism dark"` |
| Bảng màu | `color` | `--domain color "entertainment vibrant"` |
| Cặp phông chữ | `typography` | `--domain typography "playful modern"` |
| Từng phông chữ Google Fonts | `google-fonts` | `--domain google-fonts "sans serif popular variable"` |
| Đề xuất biểu đồ | `chart` | `--domain chart "real-time dashboard"` |
| Thực hành UX tốt nhất | `ux` | `--domain ux "animation accessibility"` |
| Cấu trúc trang đích (landing page) | `landing` | `--domain landing "hero social-proof"` |
| Đề xuất biểu tượng (icon) | `icons` | `--domain icons "navigation outline"` |
| Bộ thiết lập sẵn hoạt ảnh GSAP | `gsap` | `--domain gsap "scroll reveal stagger"` |
| Hiệu năng React/Next.js | `react` | `--domain react "rerender memo list"` |
| Hướng dẫn giao diện ứng dụng/native | `web` | `--domain web "accessibilityLabel touch safe-areas"` |

Domain sẽ được tự động nhận diện từ truy vấn nếu bỏ qua `--domain` — nhưng cơ chế tự động nhận diện có thể điều hướng nhầm các thuật ngữ trùng lặp (ví dụ: "font" khớp với cả `typography` và `google-fonts`). Nếu kết quả có vẻ lệch chủ đề, hãy truyền `--domain` một cách tường minh.

### Bước 4: Hướng dẫn theo Stack

```bash
python "<skill-root>/scripts/search.py" "<keyword>" --stack <stack>
```

**Các stack khả dụng:** `react`, `nextjs`, `vue`, `svelte`, `astro`, `nuxtjs`, `nuxt-ui`, `angular`, `laravel`, `swiftui`, `react-native`, `flutter`, `jetpack-compose`, `html-tailwind`, `shadcn`, `threejs`, `javafx`, `wpf`, `winui`, `avalonia`, `uno`, `uwp`. Hãy dùng stack đã được phát hiện ở Bước 1.

---

## Nếu tìm kiếm trả về 0 kết quả

Không được tự bịa ra đầu ra. Thay vào đó:
1. Thử lại một lần với từ khóa rộng hơn hoặc diễn đạt khác đi (thử tách riêng sản phẩm + phong cách thay vì gộp chung).
2. Nếu vẫn trống, quay về bảng ưu tiên ở trên và nói rõ với người dùng rằng đề xuất này lấy từ các giá trị mặc định tích hợp sẵn, không phải kết quả khớp từ cơ sở dữ liệu (ví dụ: "không tìm thấy bảng màu phù hợp cho X, sử dụng mặc định chung cho SaaS").
3. Tuyệt đối không trình bày một lượt tìm kiếm có 0 kết quả như thể nó đã trả về dữ liệu.

## Quy trình ví dụ

**Yêu cầu người dùng:** "Tạo trang chủ cho công cụ tìm kiếm AI." (stack được phát hiện là Next.js từ `package.json`)

```bash
## Step 2: design system
python "<skill-root>/scripts/search.py" "AI search tool modern minimal" --design-system -p "AI Search"

## Step 3: supplement
python "<skill-root>/scripts/search.py" "search loading animation" --domain ux

## Step 4: stack guidelines
python "<skill-root>/scripts/search.py" "suspense streaming bundle" --stack nextjs
```

Sau đó tổng hợp hệ thống thiết kế + các tìm kiếm chi tiết và tiến hành triển khai.

## Định dạng đầu ra

`--design-system` hỗ trợ `-f ascii` (mặc định, hiển thị trên terminal), `-f markdown` (tài liệu) và `--json` (dạng máy đọc được, bao gồm dict hệ thống thiết kế thô cùng trạng thái lưu trữ bền vững).

## Mẹo để có kết quả tốt hơn

- Sử dụng **từ khóa đa chiều** — kết hợp sản phẩm + ngành + sắc thái + mật độ: `"entertainment social vibrant content-dense"`, đừng chỉ dùng `"app"`
- Thử các cách diễn đạt khác nhau cho cùng một nhu cầu: `"playful neon"` → `"vibrant dark"` → `"content-first minimal"`
- Dùng `--design-system` trước để nhận đầy đủ đề xuất, sau đó dùng `--domain` để đi sâu vào bất kỳ khía cạnh nào bạn chưa chắc chắn
- Truyền tường minh stack đã phát hiện để nhận hướng dẫn chi tiết cho việc triển khai

| Vấn đề | Cách xử lý |
|---------|------------|
| Không chọn được phong cách/màu sắc | Chạy lại `--design-system` với các từ khóa khác |
| Vấn đề tương phản ở chế độ tối (dark mode) | `references/quick-reference.md` §6: `color-dark-mode` + `color-accessible-pairs` |
| Hoạt ảnh thiếu tự nhiên | `references/quick-reference.md` §7: `spring-physics` + `easing` + `exit-faster-than-enter` |
| UX biểu mẫu (form) kém | `references/quick-reference.md` §8: `inline-validation` + `error-clarity` + `focus-management` |
| Điều hướng gây rối | `references/quick-reference.md` §9: `nav-hierarchy` + `bottom-nav-limit` + `back-behavior` |
| Bố cục bị vỡ trên màn hình nhỏ | `references/quick-reference.md` §5: `mobile-first` + `breakpoint-consistency` |
| Hiệu năng kém / giật lag | `references/quick-reference.md` §3: `virtualize-lists` + `main-thread-budget` + `debounce-throttle` |

## Trước khi bàn giao giao diện ứng dụng (App UI)

Đọc `references/pro-rules.md` và rà soát qua Danh sách kiểm tra chuẩn trước khi bàn giao (Pre-Delivery Checklist). Tài liệu này bao gồm kỷ luật về biểu tượng/thành phần trực quan, phản hồi tương tác, độ tương phản sáng/tối, bố cục vùng an toàn (safe-area) và khả năng tiếp cận (accessibility) — áp dụng trong phạm vi giao diện ứng dụng native/di động (iOS/Android/React Native/Flutter).

## Cây Thư Mục & Tệp Gốc Đầy Đủ (Từ SkillHub.cn)
- Bản gốc nguyên văn từ SkillHub: [SKILL.upstream.md](./SKILL.upstream.md)
- Thư mục `data/` (**35 tệp giữ nguyên cấu trúc gốc**)
- Thư mục `references/` (**2 tệp giữ nguyên cấu trúc gốc**)
- Thư mục `scripts/` (**4 tệp giữ nguyên cấu trúc gốc**)
- Tệp gốc: [_meta.json](./_meta.json)
