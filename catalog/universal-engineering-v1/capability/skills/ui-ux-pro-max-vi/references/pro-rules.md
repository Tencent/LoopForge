# Quy tắc chung cho UI chuyên nghiệp + Danh sách kiểm tra trước khi bàn giao

Nạp tệp này trước khi bàn giao hoàn chỉnh giao diện ứng dụng native/di động (iOS/Android/React Native/Flutter), hoặc khi người dùng phản hồi rằng UI "trông chưa chuyên nghiệp" mà nguyên nhân không thể hiện rõ từ bảng ưu tiên trong SKILL.md.

**Lưu ý phạm vi:** mọi nội dung bên dưới nhắm đến UI ứng dụng native/di động. Đối với các mẫu tương tác web/desktop, hãy dùng `references/quick-reference.md` (không phụ thuộc stack) để thay thế — các bảng này giả định vùng chạm, vùng an toàn (safe area) và quy ước cử chỉ nền tảng vốn không áp dụng tương ứng 1:1 cho web trên desktop.

Đây là những vấn đề thường bị bỏ sót khiến UI trông thiếu chuyên nghiệp.

## Biểu tượng & Thành phần trực quan

| Quy tắc | Chuẩn mực | Nên tránh | Tại sao quan trọng |
|---------|-----------|-----------|-------------------|
| **Không dùng Emoji làm biểu tượng cấu trúc** | Dùng biểu tượng dạng vector (ví dụ: Lucide, react-native-vector-icons, @expo/vector-icons). | Dùng emoji (hình bảng màu / tên lửa / bánh răng) cho điều hướng, cài đặt hoặc các nút điều khiển hệ thống. | Emoji phụ thuộc vào phông chữ, hiển thị không đồng nhất giữa các nền tảng và không thể kiểm soát thông qua design token. |
| **Chỉ dùng tài nguyên Vector** | Dùng SVG hoặc biểu tượng vector của nền tảng có khả năng co giãn sắc nét và hỗ trợ đổi chủ đề. | Biểu tượng raster PNG dễ bị mờ hoặc vỡ hạt. | Đảm bảo khả năng co giãn, hiển thị sắc nét và thích ứng tốt với chế độ sáng/tối. |
| **Trạng thái tương tác ổn định** | Dùng chuyển đổi màu sắc, độ mờ (opacity) hoặc độ nổi (elevation) cho trạng thái nhấn mà không làm thay đổi kích thước khung bố cục. | Các phép biến đổi làm dịch chuyển bố cục khiến nội dung xung quanh xê dịch hoặc gây giật hình. | Ngăn chặn tương tác thiếu ổn định và giữ chuyển động mượt mà cùng chất lượng cảm nhận tốt trên di động. |
| **Logo thương hiệu chuẩn xác** | Dùng tài nguyên thương hiệu chính thức và tuân thủ hướng dẫn sử dụng (khoảng cách, màu sắc, khoảng trống an toàn). | Tự đoán đường dẫn logo, tự ý đổi màu không chính thức hoặc làm biến dạng tỷ lệ. | Tránh sử dụng sai thương hiệu và đảm bảo tuân thủ quy định pháp lý/nền tảng. |
| **Kích thước biểu tượng đồng nhất** | Định nghĩa kích thước biểu tượng dưới dạng design token (ví dụ: icon-sm, icon-md = 24pt, icon-lg). | Trộn lẫn tùy tiện các giá trị như 20pt / 24pt / 28pt. | Duy trì nhịp điệu và phân cấp thị giác xuyên suốt giao diện. |
| **Nét vẽ đồng nhất** | Dùng độ dày nét nhất quán trong cùng một lớp thị giác (ví dụ: 1.5px hoặc 2px). | Trộn lẫn tùy tiện các kiểu nét dày và mỏng. | Độ dày nét không nhất quán làm giảm độ trau chuốt và tính gắn kết tổng thể. |
| **Kỷ luật giữa biểu tượng đặc và nét viền** | Chỉ dùng một phong cách biểu tượng cho mỗi cấp phân cấp. | Trộn lẫn biểu tượng đặc (filled) và nét viền (outline) ở cùng một cấp phân cấp. | Giữ sự rõ ràng về ngữ nghĩa và tính nhất quán về phong cách. |
| **Kích thước vùng chạm tối thiểu** | Vùng tương tác tối thiểu 44×44pt (dùng hitSlop nếu biểu tượng nhỏ hơn). | Biểu tượng nhỏ mà không mở rộng vùng chạm. | Đáp ứng tiêu chuẩn khả năng tiếp cận và tính khả dụng của nền tảng. |
| **Căn chỉnh biểu tượng** | Căn biểu tượng theo đường cơ sở của văn bản và duy trì khoảng đệm đồng nhất. | Biểu tượng bị lệch hoặc khoảng cách xung quanh không đều. | Ngăn ngừa sự mất cân đối tinh tế làm giảm chất lượng cảm nhận. |
| **Độ tương phản biểu tượng** | Tuân thủ tiêu chuẩn tương phản WCAG: 4.5:1 cho thành phần nhỏ, tối thiểu 3:1 cho ký hiệu UI lớn hơn. | Biểu tượng có độ tương phản thấp bị hòa lẫn vào nền. | Đảm bảo khả năng tiếp cận ở cả chế độ sáng và chế độ tối. |

## Tương tác (Ứng dụng)

| Quy tắc | Nên làm | Không nên |
|---------|---------|-----------|
| **Phản hồi khi chạm** | Cung cấp phản hồi nhấn rõ ràng (ripple/opacity/elevation) trong vòng 80-150ms | Không có phản hồi trực quan khi chạm |
| **Thời lượng hoạt ảnh** | Giữ các vi tương tác khoảng 150-300ms với đường cong gia tốc tự nhiên của nền tảng | Chuyển cảnh tức thời hoặc hoạt ảnh chậm (>500ms) |
| **Tiêu điểm trợ năng** | Đảm bảo thứ tự tiêu điểm của trình đọc màn hình khớp với thứ tự hiển thị và nhãn mô tả rõ ràng | Các nút điều khiển không có nhãn hoặc thứ tự di chuyển tiêu điểm gây rối |
| **Trạng thái vô hiệu hóa rõ ràng** | Dùng ngữ nghĩa vô hiệu hóa (`disabled`/thuộc tính disabled gốc của nền tảng), giảm độ nhấn mạnh và không có hành động chạm | Các nút điều khiển trông như có thể chạm nhưng không làm gì cả |
| **Kích thước vùng chạm tối thiểu** | Giữ vùng chạm >=44x44pt (iOS) hoặc >=48x48dp (Android), mở rộng vùng nhận chạm khi biểu tượng nhỏ hơn | Vùng chạm quá nhỏ hoặc vùng nhận chạm chỉ bằng kích thước biểu tượng mà không có khoảng đệm |
| **Phòng tránh xung đột cử chỉ** | Giữ một cử chỉ chính cho mỗi vùng và tránh xung đột giữa thao tác chạm/kéo lồng nhau | Các cử chỉ chồng chéo gây ra hành động ngoài ý muốn |
| **Thành phần điều khiển gốc có ngữ nghĩa** | Ưu tiên các thành phần tương tác gốc (`Button`, `Pressable`, thành phần tương đương của nền tảng) kèm vai trò trợ năng phù hợp | Dùng khung chứa chung làm nút điều khiển chính mà không có ngữ nghĩa |

## Độ tương phản chế độ Sáng/Tối

| Quy tắc | Nên làm | Không nên |
|---------|---------|-----------|
| **Khả năng đọc của bề mặt (chế độ sáng)** | Giữ các thẻ/bề mặt tách biệt rõ ràng với nền bằng độ mờ/độ nổi đủ lớn | Bề mặt quá trong suốt làm mờ nhạt phân cấp |
| **Độ tương phản văn bản (chế độ sáng)** | Duy trì độ tương phản văn bản chính >=4.5:1 trên nền sáng | Văn bản chính màu xám có độ tương phản thấp |
| **Độ tương phản văn bản (chế độ tối)** | Duy trì độ tương phản văn bản chính >=4.5:1 và văn bản phụ >=3:1 trên nền tối | Văn bản ở chế độ tối bị hòa lẫn vào nền |
| **Độ rõ của viền và đường phân cách** | Đảm bảo các đường phân cách hiển thị rõ ở cả hai chủ đề (không chỉ chế độ sáng) | Đường viền theo chủ đề bị biến mất ở một trong hai chế độ |
| **Tương đồng độ tương phản giữa các trạng thái** | Giữ trạng thái nhấn/tiêu điểm/vô hiệu hóa dễ phân biệt như nhau ở cả chủ đề sáng và tối | Chỉ định nghĩa trạng thái tương tác cho một chủ đề duy nhất |
| **Quản lý chủ đề bằng token** | Dùng token màu ngữ nghĩa ánh xạ theo từng chủ đề trên toàn bộ bề mặt/văn bản/biểu tượng của ứng dụng | Gán cứng mã màu hex riêng lẻ cho từng màn hình |
| **Lớp phủ nền và khả năng đọc của modal** | Dùng lớp phủ modal (scrim) đủ đậm để tách biệt nội dung tiền cảnh (thường là đen 40-60%) | Lớp phủ quá nhạt khiến phần nền phía sau vẫn tranh chấp thị giác |

## Bố cục & Khoảng cách

| Quy tắc | Nên làm | Không nên |
|---------|---------|-----------|
| **Tuân thủ vùng an toàn** | Tôn trọng vùng an toàn (safe area) trên/dưới cho mọi thanh tiêu đề cố định, thanh tab và thanh CTA | Đặt UI cố định đè dưới tai thỏ, thanh trạng thái hoặc vùng cử chỉ |
| **Khoảng hở thanh hệ thống** | Thêm khoảng đệm cho thanh trạng thái/điều hướng và thanh chỉ báo cử chỉ trang chủ | Để nội dung có thể chạm đụng vào giao diện hệ thống của OS |
| **Độ rộng nội dung đồng nhất** | Duy trì độ rộng nội dung nhất quán theo từng nhóm thiết bị (điện thoại/máy tính bảng) | Trộn lẫn các độ rộng tùy tiện giữa các màn hình |
| **Nhịp khoảng cách 8dp** | Dùng hệ thống khoảng cách 4/8dp nhất quán cho padding/khoảng hở/khoảng cách giữa các phần | Các bước tăng khoảng cách ngẫu nhiên, thiếu nhịp điệu |
| **Độ dài dòng văn bản dễ đọc** | Giữ văn bản dài dễ đọc trên thiết bị lớn (tránh đoạn văn tràn sát hai cạnh trên máy tính bảng) | Văn bản dài chiếm toàn bộ chiều rộng gây khó đọc |
| **Phân cấp khoảng cách giữa các phần** | Định nghĩa rõ các tầng nhịp dọc (ví dụ: 16/24/32/48) theo cấp bậc | Các cấp UI tương đồng lại có khoảng cách không nhất quán |
| **Lề ngang thích ứng theo điểm ngắt** | Tăng khoảng đệm ngang trên màn hình rộng hơn và ở chế độ xoay ngang | Dùng cùng một lề hẹp cho mọi kích thước thiết bị và hướng xoay |
| **Tương thích giữa vùng cuộn và thành phần cố định** | Thêm khoảng đệm nội dung trên/dưới để danh sách không bị che khuất sau các thanh cố định | Nội dung cuộn bị che mất bởi thanh tiêu đề/chân trang ghim cố định |

---

## Danh sách kiểm tra trước khi bàn giao (bản chuẩn — duy nhất)

Trước khi bàn giao mã UI ứng dụng, hãy kiểm tra từng mục bên dưới. Bắt đầu từ các bước quy trình, sau đó đến các hộp kiểm theo từng mảng.

### Quy trình
- [ ] Đã chạy `--domain ux "animation accessibility z-index loading"` như một lượt xác thực trước khi triển khai
- [ ] Đã rà soát `quick-reference.md` §1–§3 (CRITICAL + HIGH) như một lượt kiểm tra cuối cùng
- [ ] Đã kiểm thử trên màn hình 375px (điện thoại nhỏ) và ở chế độ xoay ngang
- [ ] Đã xác minh hành vi khi bật **reduced-motion** và **Dynamic Type**/cỡ chữ hệ thống lớn nhất
- [ ] Đã kiểm tra độ tương phản chế độ tối một cách độc lập (tuyệt đối không giả định các giá trị ở chế độ sáng sẽ áp dụng nguyên vẹn sang)
- [ ] Đã xác nhận mọi vùng chạm ≥44pt và không có nội dung nào bị che khuất sau vùng an toàn

### Chất lượng trực quan
- [ ] Không dùng emoji làm biểu tượng (dùng SVG để thay thế)
- [ ] Mọi biểu tượng đều thuộc một bộ biểu tượng và phong cách nhất quán
- [ ] Tài nguyên thương hiệu chính thức được dùng đúng tỷ lệ và khoảng trống an toàn
- [ ] Hiệu ứng trực quan của trạng thái nhấn không làm dịch chuyển khung bố cục hoặc gây giật hình
- [ ] Các token chủ đề ngữ nghĩa được dùng nhất quán (không gán cứng màu tùy hứng theo từng màn hình)

### Tương tác
- [ ] Mọi phần tử có thể chạm đều có phản hồi nhấn rõ ràng (ripple/opacity/elevation)
- [ ] Vùng chạm đạt kích thước tối thiểu (>=44x44pt trên iOS, >=48x48dp trên Android)
- [ ] Thời lượng vi tương tác nằm trong khoảng 150-300ms với đường cong gia tốc tự nhiên của nền tảng
- [ ] Trạng thái vô hiệu hóa rõ ràng về mặt thị giác và không thể tương tác
- [ ] Thứ tự tiêu điểm của trình đọc màn hình khớp với thứ tự hiển thị và nhãn tương tác mô tả rõ ràng
- [ ] Các vùng cử chỉ tránh tương tác lồng nhau/xung đột (xung đột chạm/kéo/vuốt quay lại)

### Chế độ Sáng/Tối
- [ ] Độ tương phản văn bản chính >=4.5:1 ở cả chế độ sáng và chế độ tối
- [ ] Độ tương phản văn bản phụ >=3:1 ở cả chế độ sáng và chế độ tối
- [ ] Đường phân cách/viền và các trạng thái tương tác dễ phân biệt ở cả hai chế độ
- [ ] Độ mờ của lớp phủ (scrim) modal/ngăn kéo đủ đậm để giữ khả năng đọc ở tiền cảnh (thường là đen 40-60%)
- [ ] Cả hai chủ đề đều được kiểm thử trước khi bàn giao (không suy luận từ một chủ đề duy nhất)

### Bố cục
- [ ] Vùng an toàn được tuân thủ cho thanh tiêu đề, thanh tab và thanh CTA dưới đáy
- [ ] Nội dung cuộn không bị che khuất sau các thanh cố định/ghim
- [ ] Đã xác minh trên điện thoại nhỏ, điện thoại lớn và máy tính bảng (chiều dọc + chiều ngang)
- [ ] Khoảng đệm/lề ngang thích ứng chính xác theo kích thước thiết bị và hướng xoay
- [ ] Nhịp khoảng cách 4/8dp được duy trì ở cấp thành phần, cấp phần và cấp trang
- [ ] Độ dài dòng của văn bản dài vẫn dễ đọc trên thiết bị lớn (không để đoạn văn tràn sát hai cạnh)

### Khả năng tiếp cận
- [ ] Mọi hình ảnh/biểu tượng mang ý nghĩa đều có nhãn trợ năng
- [ ] Các trường biểu mẫu có nhãn, gợi ý và thông báo lỗi rõ ràng
- [ ] Màu sắc không phải là chỉ báo duy nhất
- [ ] Hỗ trợ reduced motion và cỡ chữ động mà không làm vỡ bố cục
