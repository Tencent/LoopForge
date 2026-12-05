# Kiểm toán & Cải tạo thiết kế (Trang hiện có / Dự án hiện có)

> Tài liệu này là tài liệu tham khảo bổ sung cho **tình huống cải tạo** của `frontend-design`, không tính là một kỹ năng con độc lập và cũng không cung cấp điểm gọi tường minh `@`. Nạp theo nhu cầu khi khớp các tín hiệu như "trang quá xấu / nhìn rất đậm mùi AI / tối ưu lại UI / làm lại giao diện / tái cấu trúc style / thiếu chuyên nghiệp / giống template"; **tạo trang mới từ đầu** đi theo `frontend-design.md`.
>

## 1. Phân loại trước: Cải tạo, làm lại, hay trả nợ kỹ thuật trước

Điểm dễ sai nhất khi cải tạo là **bắt tay vào làm khi chưa chẩn đoán**. Khi nhận yêu cầu, hãy phân loại trước:

| Triệu chứng | Hướng xử lý |
| ------------------------ | ---------------------------------------------------------------------- |
| Cấu trúc còn ổn, chỉ là "không đẹp" | **Cải tạo lớp thị giác**: chạy lại bước 4 của `frontend-design` (hệ thống thiết kế) + thứ tự sửa ở Mục 3 tài liệu này |
| Bản thân cấu trúc chính là nhịp điệu template | **Cải tạo cấu trúc**: chọn lại cấu trúc vĩ mô (macrostructure, xem mục "Thiết kế chống kiểu template AI" trong `frontend-design.md`) |
| Không có token, inline style tràn lan, z-index hỗn loạn | **Trả nợ trước**: thiết lập token và hằng số phân tầng trước (xem "Ràng buộc kỹ thuật CSS/SCSS"), rồi mới bàn đến thị giác |
| Người dùng chỉ nói "xấu", không chỉ rõ xấu ở đâu | **Kiểm toán lấy bằng chứng trước**: xuất danh sách vấn đề + ảnh chụp màn hình theo mục dưới, để người dùng chọn hướng (**cấm sửa trực tiếp ngay**) |

**Kỷ luật**: Trước khi cải tạo bắt buộc phải lấy được "bằng chứng trạng thái hiện tại" (ảnh chụp màn hình / cấu trúc DOM / các giá trị CSS then chốt); không có đường cơ sở (baseline) thì không thể chứng minh đã sửa tốt hơn.

## 2. Danh sách kiểm toán (Lấy bằng chứng trước, bắt tay vào làm sau)

### 2.1 Bố cục và căn chỉnh (Nguồn gốc phổ biến nhất gây cảm giác "thiếu chuyên nghiệp")

- **Căn giữa quang học vs Căn giữa toán học**: Chữ / biểu tượng bên trong nút, huy hiệu, ảnh đại diện tròn có *trông* như nằm chính giữa hay không — căn giữa toán học thường bị lệch xuống dưới về mặt thị giác do đường cơ sở (baseline) của phông chữ, các phần tử dạng biểu tượng cần tinh chỉnh thủ công độ lệch ở mức 1px.
- **Căn đáy nhóm thẻ (card)**: Nếu các thẻ trên cùng một hàng có số dòng tiêu đề khác nhau, CTA / thông tin phụ ở dưới cùng bắt buộc phải **căn thẳng đáy** (`display:flex` + vùng nội dung `margin-top:auto`), không được phép trôi nổi theo chiều cao nội dung.
- **Nhịp điệu dọc nhất quán**: Khoảng cách giữa các khối liền kề lấy theo **cùng một bội số cơ sở** (tất cả đều là bội số của 8), không để xảy ra tình trạng dùng lẫn lộn 24 / 27 / 32.
- **Căn chỉnh lưới (grid)**: Biên trái của các khối có rơi trên cùng một đường lưới hay không; cột số trong bảng có dùng chữ số đồng độ rộng và căn phải hay không.
- **Rãnh lưới hình ảnh**: Dùng `minmax(0,1fr)` thay vì `1fr` trần (cách sau sẽ bị nội dung dài làm vỡ khung).

### 2.2 Phân cấp và khả năng đọc

- Trong **3 giây đầu** ở màn hình đầu tiên, người dùng có đọc ra được "đây là gì + muốn tôi làm gì" hay không.
- Độ tương phản giữa tiêu đề và nội dung chính có đủ không (chênh lệch cỡ chữ ≥1.5 lần, hoặc chênh lệch độ đậm phông chữ ≥2 nấc).
- Độ dài dòng nội dung chính 45–75 ký tự, chiều cao dòng 1.5–1.7; với chữ Hán lấy 1.7–1.8.
- Có xuất hiện đống thẻ "tất cả đều ngang trọng số" không — phải phân rõ chính phụ.

### 2.3 Màu sắc và chủ đề

- **Tính nhất quán của chế độ tối (Dark mode)**: Trong cùng một trang có dùng lẫn hai bộ chủ đề không (thẻ tối + nền sáng + ô nhập liệu chưa thích ứng là triệu chứng điển hình).
- Độ tương phản: chữ nội dung chính ≥4.5:1, chữ lớn (chữ đậm ≥18.66px hoặc chữ thường ≥24px) ≥3:1.
- Có dùng "gradient tím-xanh đậm chất AI" làm nền mặc định không (trừ khi cố ý lựa chọn, còn lại phải làm lại).
- Màu nhấn có chỉ được dùng cho những điểm **thực sự cần nhấn mạnh** không (mỗi màn hình ≤2 chỗ).
- Tỷ lệ phối màu có tuân thủ quy tắc **60-30-10** (màu chủ đạo / màu phụ trợ / màu nhấn) hay không.

### 2.4 Thành phần và trạng thái

- Phần tử tương tác có đủ **4 trạng thái** hay không: mặc định / hover / focus-visible / disabled (các thao tác bất đồng bộ còn phải có loading).
- Các phần tử có thể nhấp đã được **phủ đầy đủ** `cursor: pointer` chưa (bao gồm cả nút div tùy biến).
- Trạng thái rỗng / trạng thái lỗi / trạng thái tải (ưu tiên skeleton screen hơn vòng xoay) đã được xử lý chưa.
- Lỗi biểu mẫu có hiển thị thông báo **tại chỗ ngay gần trường lỗi** và chuyển tiêu điểm tới trường lỗi đầu tiên hay không.

### 2.5 Chuyển động

- Có **chỉ tạo hiệu ứng động** với `transform` và `opacity` hay không (thay đổi width/height/top/margin sẽ kích hoạt tính toán lại bố cục).
- Có tồn tại hoạt ảnh lặp vô nghĩa (nhấp nhô thở, lóe sáng, hạt bay lơ lửng) không → **mặc định xóa bỏ**.
- Có tôn trọng `prefers-reduced-motion: reduce` hay không (chuyển động không gian hạ cấp xuống còn hiệu ứng mờ dần chéo opacity ≤150ms).
- Vòng viền `:focus-visible` có hiển thị **tức thì** không (không được làm hiệu ứng chuyển động khi xuất hiện).

### 2.6 Tính chân thực của nội dung và câu chữ

- Có bịa đặt chỉ số không ("+47% chuyển đổi", "50.000+ đội ngũ tin dùng", "nhanh hơn 10×") → thay bằng giá trị thật, hoặc dùng khối giữ chỗ ghi chú "Chỉ số chờ xác nhận".
- Có tàn dư của template không: Lorem, TODO, "Văn bản mẫu", dòng chữ nhỏ bản quyền ảnh, thanh chuyển đổi ngôn ngữ, tiêu đề phụ kiểu đánh số chương mục.
- Câu chữ có cụ thể hóa theo nghiệp vụ không — **thay sang bất kỳ thương hiệu nào cũng đúng = không đạt**.

### 2.7 Thiết kế đáp ứng (Responsive)

- Kiểm chứng lần lượt từng điểm ngắt: **375 / 768 / 1024 / 1440**.
- Tràn ngang trên thiết bị di động: `overflow-x` nên dùng `clip` thay vì `hidden` (cách sau sẽ phá hỏng định vị sticky).
- Video lớn / ảnh nền lớn trên thiết bị di động có phương án hạ cấp xuống ảnh tĩnh hay không.
- **Cỡ chữ không bị khung nhìn bắt cóc**: Khi dùng `vw` để đặt cỡ chữ bắt buộc phải đặt giới hạn trên (`clamp()` hoặc `min(…, Nrem)`), nếu không chữ trên màn hình siêu rộng sẽ to đến mức phi lý; cỡ chữ nội dung chính và giao diện ưu tiên dùng `rem`.
- **Tương thích trình duyệt**: iOS Safari phiên bản cũ hỗ trợ chưa đầy đủ cho flex `gap` → dùng `margin` thay thế hoặc thêm `@supports` để dự phòng; các thuộc tính cần tiền tố cần xác nhận có Autoprefixer / PostCSS bọc lót (AI thường sinh mã theo "đặc tả mới nhất", không kiểm tra tính tương thích thực tế).

## 3. Thứ tự sửa chữa (Sắp xếp theo hiệu quả đầu tư, cấm đảo lộn thứ tự)

1. **Lớp cấu trúc** (nếu dính nhịp điệu template) — chọn lại cấu trúc vĩ mô, những phần còn lại khoan đụng vào.
2. **Căn chỉnh và nhịp điệu** (§2.1) — lợi ích lớn nhất, chi phí thấp nhất, **luôn luôn làm bước này trước**.
3. **Phân cấp và tương phản** (§2.2).
4. **Màu sắc và tính nhất quán của chế độ tối** (§2.3).
5. **Bốn trạng thái thành phần và phản hồi khi nhấp** (§2.4).
6. **Tính chân thực của câu chữ và dọn sạch tàn dư template** (§2.6).
7. **Chuyển động** — **xóa trước thêm sau** (§2.5).
8. **Chốt hạ thiết kế đáp ứng** (§2.7).
9. **Tinh chỉnh hoàn thiện cuối cùng** — phân tầng đổ bóng, hệ thống bo góc, đường kẻ mảnh, thống nhất phong cách biểu tượng.

**Kỷ luật**: Sau khi sửa xong mỗi bước phải **chụp màn hình / kiểm chứng lại** rồi mới sang bước tiếp theo; **cấm đập đi sửa hàng loạt trong một lần** (sửa xong không thể khoanh vùng lỗi hồi quy, cũng không thể giải thích với người dùng đã sửa những gì).

## 4. Phản mẫu theo từng ngành (Chọn dòng liên quan để tự kiểm tra)

| Ngành / Trang | Cách làm đậm mùi AI thường gặp (Cấm) | Nên sửa thành |
| -------------------- | ------------------------------------------ | ------------------------------------------------------------- |
| Trang đích SaaS | Hero gradient tím-xanh + 3 thẻ tính năng + biểu tượng emoji | Hero đơn tiêu điểm nói rõ tuyên ngôn giá trị; biểu tượng đổi sang thư viện icon SVG (Lucide / Heroicons) |
| Thương mại điện tử / Trang sản phẩm | Nhãn đỏ "Mua ngay kẻo lỡ" tràn màn hình + huy hiệu góc dày đặc | Chỉ giữ lại 1 tín hiệu khuyến mãi thật; để giá cả và CTA trở thành trọng tâm thị giác |
| Trang quản trị / Hệ thống vận hành | Ảnh lớn trang trí + bảng mật độ thấp + hộp thoại nhiều tầng | Mật độ cao, hỗ trợ sắp xếp & lọc, thao tác hàng loạt rõ ràng, thao tác nguy hiểm có xác nhận lần 2 |
| Trang chủ chính thức / Trang thương hiệu | Banner kiểu template + tranh minh họa chung chung không có dấu ấn thương hiệu | Màu sắc / phông chữ / giọng điệu thương hiệu xuyên suốt; dùng ảnh chụp sản phẩm thật thay vì UI giả vẽ tay |
| Nội dung / Blog | Hero toàn màn hình + cuộn vô hạn + popup đăng ký | Ưu tiên việc đọc: cột hẹp, phân cấp rõ ràng, mục lục, bài viết liên quan |
| Trang sự kiện / Khuyến mãi lớn | Nhồi nhét phần tử, mỗi màn hình 5 màu | Một thị giác chủ đạo duy nhất + 1 CTA chính; đếm ngược và tồn kho **chỉ dùng dữ liệu thật** |
| Bảng điều khiển dữ liệu | Biểu đồ màu cầu vồng + biểu đồ tròn 3D + trục tọa độ không chú thích | Thang xám trung tính + màu trạng thái ngữ nghĩa; chọn biểu đồ theo quan hệ dữ liệu (xu hướng dùng biểu đồ đường, cấu thành dùng biểu đồ xếp chồng, xếp hạng dùng biểu đồ thanh) |

## 5. Tham chiếu vi tương tác (Nguồn gốc cụ thể tạo nên "cảm giác cao cấp")

| Tình huống | Cách làm | Tham số khuyến nghị |
| -------------- | ------------------------------------------ | --------------------- |
| Nhấn nút | Thu nhỏ nhẹ + thu hẹp bóng đổ | `scale(.98)`, 100ms |
| Di chuột qua thẻ | Nhấc nhẹ lên + làm sáng viền (không phải phóng to ảnh) | `translateY(-2px)`, 150–200ms |
| Tiêu điểm ô nhập liệu | Đổi màu viền + vòng sáng viền mảnh (không dùng bóng đổ dày) | 150ms |
| Mục danh sách xuất hiện | Hiện mờ dần so le từng mục | Giãn cách mỗi mục 20–40ms, tổng thời lượng ≤400ms |
| Đang tải | Skeleton screen tốt hơn vòng xoay; tiến độ hiển thị rõ | Vượt quá 300ms mới hiển thị trạng thái tải |
| Phản hồi thành công | Thông báo tại chỗ (toast / inline), không dùng popup toàn màn hình | Tự động biến mất sau 3s |
| Thay đổi con số | Chuyển tiếp kiểu cuộn hoặc tăng giảm dần, không nhảy đột ngột | 400–600ms |
| Hiện dần khi cuộn | Hiện một lần duy nhất, không kích hoạt lặp đi lặp lại | `IntersectionObserver` + chỉ chạy một lần |

**Kỷ luật**: Vi tương tác là "cảm giác tay" chứ không phải "màn trình diễn" — **mỗi màn hình có ≤1 hiệu ứng chuyển động cao cấp diễn ra đồng thời**; dưới thiết lập `prefers-reduced-motion`, tất cả đều hạ cấp thành chuyển đổi tức thì.

## 6. Nguồn cảm hứng và phương pháp làm việc "bóc tách trang tham khảo"

**Danh mục nguồn cảm hứng** (dùng để tìm tài liệu tham khảo, xây dựng vốn từ vựng thẩm mỹ):

| Trang web | Phù hợp cho |
| ------------------ | ------------------------------- |
| awwwards.com | Các trang sáng tạo đoạt giải, tham khảo cấu trúc và chuyển động |
| godly.website | Bảng tin thiết kế chất lượng cao |
| dribbble.com | Tra cứu theo ngành nghề / phong cách |
| 21st.dev | Tham khảo cấp độ component (hệ sinh thái React hiện đại) |
| mobbin.com | Ảnh chụp luồng thao tác và trạng thái của App / Web thực tế |
| fonts.google.com | Phối cặp phông chữ và quy chuẩn dàn trang chữ |
| codepen.io | Nguyên mẫu tương tác và chuyển động |
| animista.net | Đoạn mã hoạt ảnh CSS `@keyframes` có sẵn (lọc theo hiệu ứng / tốc độ, có thể lấy về sửa trực tiếp) |

**Phương pháp "bóc tách trang"** (học "họ đã làm như thế nào", không phải sao chép):

1. **Chọn 3 trang tham khảo**: cùng thể loại + cùng tông điệu, chụp ảnh màn hình lưu hồ sơ.
2. **Tách cấu trúc**: đánh dấu cấu trúc vĩ mô, hệ thống lưới, thứ tự các khối, nhịp điệu khoảng trắng của chúng.
3. **Tách từ vựng**: ghi lại những chi tiết mà bạn "chưa mô tả thành lời được" (tỷ lệ khoảng cách, cách phối độ đậm chữ, phân tầng bo góc / bóng đổ, đường cong gia tốc).
4. **Rút ra quy luật** (không phải sao chép từng pixel): ví dụ "chiều cao dòng tiêu đề gấp 1.25 lần + giãn chữ sát", "khoảng cách giữa các thẻ gấp 2 lần khoảng cách nội dung bên trong".
5. **Trích xuất tinh gọn** (chỉ mang về những dòng cốt lõi, đừng sao chép cả khối): Trong bảng Styles của DevTools, **bỏ chọn lần lượt từng thuộc tính** để quan sát xem rốt cuộc thuộc tính nào mới thực sự tạo ra hiệu ứng — rất nhiều khi "cảm giác cao cấp" đến từ sự chồng lớp của **nhiều tầng `box-shadow`**, hoặc "thực chất chỉ là `backdrop-filter: blur(10px)`". Sau khi định vị được vài dòng then chốt, **chỉ trích xuất đúng vài dòng đó** để đưa vào triển khai, tuyệt đối không bê cả đoạn style cồng kềnh vào dự án.
6. **Áp dụng vào dự án của mình**: Dùng token của dự án hiện tại để tái hiện **quy luật**, cấm bê nguyên bảng màu / câu chữ / hình ảnh.

**Lộ trình hạ cấp từ ngữ cảm tính** (những yêu cầu **không thể thực thi trực tiếp** kiểu "cần sang hơn / trống quá / thiếu chất cảm / chưa đủ tầm cỡ"):

Từ ngữ cảm tính không thể dịch thẳng thành hành động — **cấm** quy đổi nó thành "thêm bóng đổ / đổi màu sáng / thêm hiệu ứng động" (đó chính là nguồn gốc của mùi AI). Hãy đi qua lộ trình hạ cấp 3 bước:

1. **Tìm tham chiếu**: Lấy một ảnh tham khảo cùng tông điệu (website chính thức của đồng hồ cao cấp, nội thất, hàng xa xỉ, khách sạn boutique).
2. **Dịch thành chi tiết cụ thể**: Chỉ ra các đặc trưng khách quan có thể thực thi được — **độ thanh mảnh** của phông chữ tiêu đề, **tỷ lệ khoảng trắng**, **cách chồng lấn chữ và ảnh**, **mức độ tiết chế** của màu sắc, **tốc độ và biên độ** của chuyển động.
3. **Tái hiện bằng token của dự án hiện tại**: Ánh xạ những chi tiết đó lên các token và component hiện có, đồng thời đưa ra bản đối chiếu trước / sau khi sửa.

**Kỷ luật**: Trang tham khảo chỉ dùng để **xây dựng vốn từ vựng và xác thực hướng đi**; sản phẩm đầu ra không được trùng lặp ở mức cao với trang tham khảo về cấu trúc, phối màu hay câu chữ — đây vừa là vấn đề gu thẩm mỹ, vừa là vấn đề bản quyền.

## 7. Cổng kiểm soát cứng trước khi bàn giao (Dùng chung cho cải tạo / tạo mới, đánh dấu kiểm từng mục)

- [ ] Không tràn ngang (trên di động dùng `overflow-x: clip`)
- [ ] Văn bản có thể nhấp không bị gãy xuống hai dòng (nút / điều hướng / CTA)
- [ ] Rãnh lưới hình ảnh dùng `minmax(0,1fr)`
- [ ] Không có gradient tím-xanh kiểu AI (trừ khi cố ý lựa chọn)
- [ ] Không dùng emoji thay cho biểu tượng (sử dụng thư viện icon SVG)
- [ ] Toàn bộ phần tử có thể nhấp đều có `cursor: pointer`
- [ ] Chuyển tiếp hover / focus trong khoảng 150–300ms, `focus-visible` hiển thị rõ ràng
- [ ] Độ tương phản chữ nội dung chính ≥4.5:1, chữ lớn ≥3:1
- [ ] Tôn trọng `prefers-reduced-motion`
- [ ] Đã kiểm chứng 4 điểm ngắt: 375 / 768 / 1024 / 1440
- [ ] Khi tải có trạng thái skeleton / thanh tiến độ (chỉ hiển thị khi >300ms)
- [ ] Số họ phông chữ ≤3, phân cấp rõ ràng
- [ ] Màu sắc tuân thủ 60-30-10, màu ngữ nghĩa chỉ dùng để biểu đạt ý nghĩa
- [ ] Hình ảnh đã được tối ưu + có `loading="lazy"` (ngoại trừ ảnh chính ở màn hình đầu tiên)
- [ ] Đầy đủ favicon và thẻ meta (title / description / og)
- [ ] Không dữ liệu bịa đặt, không tàn dư template (Lorem / Văn bản mẫu / dòng chữ nhỏ bản quyền / thanh chuyển ngôn ngữ)
- [ ] Chế độ tối trên cùng một trang không dùng lẫn hai bộ chủ đề
- [ ] Cỡ chữ `vw` có giới hạn trên (`clamp()` / `rem`), không mất kiểm soát trên màn hình siêu rộng
- [ ] Thuộc tính `gap` có phương án dự phòng trên iOS Safari cũ (thay bằng `margin` hoặc `@supports`)
- [ ] Giá trị `minmax` của lưới đã được kiểm chứng ở mức 375px (không quá rộng, giảm giá trị hoặc chuyển sang xếp dọc khi cần)
- [ ] Mỗi bước cải tạo đều có ảnh chụp màn hình / bằng chứng kiểm chứng lại

## Tài liệu reference liên quan

- `frontend-design`: Quy trình hoàn chỉnh để tạo trang mới (tài liệu này là phần bổ sung cho **tình huống cải tạo** của nó)
- `design-critique`: Đánh giá chất lượng thiết kế và phát hiện dấu vết AI (hướng tới "kết luận đánh giá", còn tài liệu này hướng tới "thực hành cải tạo")
- `code-review`: Rà soát lại chất lượng mã nguồn sau khi triển khai cải tạo
- `performance-benchmark`: Kiểm tra hồi quy hiệu năng sau khi cải tạo (đặc biệt sau khi thêm ảnh lớn / hiệu ứng chuyển động)
