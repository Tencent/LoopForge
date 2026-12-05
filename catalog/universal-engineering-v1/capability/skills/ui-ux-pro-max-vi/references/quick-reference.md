# Tham chiếu nhanh — Bộ quy tắc đầy đủ (tất cả 10 danh mục)

Nạp tệp này khi thực hiện rà soát/kiểm tra (audit) UI, hoặc khi cần danh sách kiểm tra đầy đủ cho một danh mục ngoài bảng ưu tiên trong SKILL.md. Mỗi quy tắc cũng có nguyên văn trong `data/ux-guidelines.csv` / `data/app-interface.csv` và có thể tìm thấy qua tìm kiếm `--domain ux` / `--domain web` — tệp này là một chỉ mục tĩnh để quét nhanh mà không cần thực hiện lượt tìm kiếm.

## Tham chiếu nhanh

### 1. Khả năng tiếp cận (NGHIÊM TRỌNG)

- `color-contrast` - Tỷ lệ tối thiểu 4.5:1 cho văn bản thường (văn bản lớn 3:1); Material Design
- `focus-states` - Vòng tiêu điểm (focus ring) hiển thị rõ trên các phần tử tương tác (2–4px; Apple HIG, MD)
- `alt-text` - Văn bản thay thế (alt text) mô tả rõ ràng cho hình ảnh mang ý nghĩa
- `aria-labels` - aria-label cho nút chỉ có biểu tượng; accessibilityLabel trên native (Apple HIG)
- `keyboard-nav` - Thứ tự Tab khớp với thứ tự hiển thị; hỗ trợ bàn phím đầy đủ (Apple HIG)
- `form-labels` - Sử dụng label kèm thuộc tính for
- `skip-links` - Liên kết bỏ qua để nhảy tới nội dung chính cho người dùng bàn phím
- `heading-hierarchy` - Thứ tự tiêu đề tuần tự h1→h6, không nhảy cóc cấp
- `color-not-only` - Không truyền đạt thông tin chỉ bằng màu sắc (thêm biểu tượng/văn bản)
- `dynamic-type` - Hỗ trợ co giãn cỡ chữ hệ thống; tránh cắt xén văn bản khi chữ phóng to (Apple Dynamic Type, MD)
- `reduced-motion` - Tôn trọng prefers-reduced-motion; giảm/tắt hoạt ảnh khi có yêu cầu (Apple Reduced Motion API, MD)
- `voiceover-sr` - accessibilityLabel/accessibilityHint có ý nghĩa; thứ tự đọc hợp lý cho VoiceOver/trình đọc màn hình (Apple HIG, MD)
- `escape-routes` - Cung cấp nút hủy/quay lại trong modal và luồng nhiều bước (Apple HIG)
- `keyboard-shortcuts` - Giữ nguyên phím tắt hệ thống và phím tắt hỗ trợ tiếp cận (a11y); cung cấp phương án thay thế bằng bàn phím cho kéo-thả (Apple HIG)

### 2. Chạm & Tương tác (NGHIÊM TRỌNG)

- `touch-target-size` - Tối thiểu 44×44pt (Apple) / 48×48dp (Material); mở rộng vùng chạm vượt ra ngoài khung hiển thị nếu cần
- `touch-spacing` - Khoảng cách tối thiểu 8px/8dp giữa các vùng chạm (Apple HIG, MD)
- `hover-vs-tap` - Dùng nhấp/chạm cho tương tác chính; không phụ thuộc hoàn toàn vào hover
- `loading-buttons` - Vô hiệu hóa nút trong khi xử lý bất đồng bộ; hiển thị vòng xoay tải hoặc tiến trình
- `error-feedback` - Thông báo lỗi rõ ràng ngay gần vị trí xảy ra vấn đề
- `cursor-pointer` - Thêm cursor-pointer cho các phần tử có thể nhấp (Web)
- `gesture-conflicts` - Tránh vuốt ngang trên nội dung chính; ưu tiên cuộn dọc
- `tap-delay` - Dùng touch-action: manipulation để giảm độ trễ 300ms (Web)
- `standard-gestures` - Sử dụng nhất quán các cử chỉ chuẩn của nền tảng; không định nghĩa lại (ví dụ: vuốt quay lại, chụm để thu phóng) (Apple HIG)
- `system-gestures` - Không chặn cử chỉ hệ thống (Control Center, vuốt quay lại và các cử chỉ tương tự) (Apple HIG)
- `press-feedback` - Phản hồi trực quan khi nhấn (hiệu ứng gợn sóng/tô sáng; lớp trạng thái MD)
- `haptic-feedback` - Dùng phản hồi rung (haptic) cho xác nhận và hành động quan trọng; tránh lạm dụng (Apple HIG)
- `gesture-alternative` - Không phụ thuộc hoàn toàn vào tương tác cử chỉ; luôn cung cấp điều khiển hiển thị rõ cho các hành động quan trọng
- `safe-area-awareness` - Giữ các vùng chạm chính cách xa phần tai thỏ (notch), Dynamic Island, thanh cử chỉ và mép màn hình
- `no-precision-required` - Tránh yêu cầu chạm chính xác từng pixel vào biểu tượng nhỏ hoặc cạnh mảnh
- `swipe-clarity` - Hành động vuốt phải có dấu hiệu nhận biết hoặc gợi ý rõ ràng (mũi tên chevron, nhãn, hướng dẫn)
- `drag-threshold` - Sử dụng ngưỡng dịch chuyển trước khi bắt đầu kéo để tránh kéo nhầm

### 3. Hiệu năng (CAO)

- `image-optimization` - Dùng WebP/AVIF, ảnh đáp ứng (srcset/sizes), tải lười (lazy load) các tài nguyên không thiết yếu
- `image-dimension` - Khai báo width/height hoặc dùng aspect-ratio để tránh xê dịch bố cục (Core Web Vitals: CLS)
- `font-loading` - Dùng font-display: swap/optional để tránh chữ bị ẩn (FOIT); chừa sẵn không gian để giảm xê dịch bố cục (MD)
- `font-preload` - Chỉ preload các phông chữ thiết yếu; tránh lạm dụng preload cho mọi biến thể
- `critical-css` - Ưu tiên CSS cho phần hiển thị đầu tiên (above-the-fold) (nhúng nội tuyến CSS thiết yếu hoặc nạp stylesheet sớm)
- `lazy-loading` - Tải lười (lazy load) các thành phần ngoài vùng hero thông qua dynamic import / tách theo tuyến đường (route-level splitting)
- `bundle-splitting` - Tách mã theo tuyến đường/tính năng (React Suspense / Next.js dynamic) để giảm tải ban đầu và thời gian sẵn sàng tương tác (TTI)
- `third-party-scripts` - Tải các script bên thứ ba bằng async/defer; rà soát và loại bỏ những script không cần thiết (MD)
- `reduce-reflows` - Tránh đọc/ghi bố cục (layout) liên tục; gom nhóm các thao tác đọc DOM rồi mới ghi
- `content-jumping` - Chừa sẵn không gian cho nội dung bất đồng bộ để tránh nhảy bố cục (Core Web Vitals: CLS)
- `lazy-load-below-fold` - Dùng loading="lazy" cho hình ảnh và đa phương tiện nặng nằm dưới nếp gấp màn hình (below-the-fold)
- `virtualize-lists` - Ảo hóa (virtualize) danh sách có từ 50+ mục để cải thiện hiệu quả bộ nhớ và hiệu năng cuộn
- `main-thread-budget` - Giữ tác vụ mỗi khung hình dưới ~16ms để đạt 60fps; chuyển tác vụ nặng ra khỏi luồng chính (HIG, MD)
- `progressive-loading` - Dùng màn hình khung xương (skeleton) / hiệu ứng ánh sáng lướt (shimmer) thay cho vòng xoay chặn màn hình kéo dài đối với tác vụ >1s (Apple HIG)
- `input-latency` - Giữ độ trễ đầu vào dưới ~100ms cho thao tác chạm/cuộn (chuẩn độ nhạy Material)
- `tap-feedback-speed` - Cung cấp phản hồi trực quan trong vòng 100ms sau khi chạm (Apple HIG)
- `debounce-throttle` - Dùng debounce/throttle cho các sự kiện tần suất cao (scroll, resize, input)
- `offline-support` - Cung cấp thông báo trạng thái ngoại tuyến và phương án dự phòng cơ bản (PWA / di động)
- `network-fallback` - Cung cấp chế độ giảm tải cho mạng chậm (ảnh độ phân giải thấp hơn, ít hoạt ảnh hơn)

### 4. Lựa chọn phong cách (CAO)

- `style-match` - Khớp phong cách với loại sản phẩm (dùng `--design-system` để nhận gợi ý)
- `consistency` - Sử dụng cùng một phong cách xuyên suốt mọi trang
- `no-emoji-icons` - Dùng biểu tượng SVG (Heroicons, Lucide), không dùng emoji
- `color-palette-from-product` - Chọn bảng màu theo sản phẩm/ngành nghề (tìm với `--domain color`)
- `effects-match-style` - Đổ bóng, làm mờ, bo góc nhất quán với phong cách đã chọn (glass / flat / clay và các phong cách tương tự)
- `platform-adaptive` - Tôn trọng quy chuẩn đặc trưng của nền tảng (iOS HIG so với Material): điều hướng, điều khiển, kiểu chữ, chuyển động
- `state-clarity` - Làm cho các trạng thái hover/pressed/disabled phân biệt rõ về mặt thị giác mà vẫn giữ đúng phong cách (lớp trạng thái Material)
- `elevation-consistent` - Dùng thang đo độ nổi/đổ bóng nhất quán cho thẻ (card), sheet, modal; tránh giá trị bóng đổ tùy tiện
- `dark-mode-pairing` - Thiết kế song song hai biến thể sáng/tối để giữ nhất quán thương hiệu, độ tương phản và phong cách
- `icon-style-consistent` - Dùng một bộ biểu tượng/ngôn ngữ thị giác thống nhất (độ dày nét, độ bo góc) xuyên suốt sản phẩm
- `system-controls` - Ưu tiên điều khiển gốc/hệ thống thay vì tự thiết kế hoàn toàn mới; chỉ tùy biến khi nhận diện thương hiệu yêu cầu (Apple HIG)
- `blur-purpose` - Dùng hiệu ứng làm mờ để thể hiện việc lùi nền khi mở lớp phủ (modal, sheet), không dùng chỉ để trang trí (Apple HIG)
- `primary-action` - Mỗi màn hình chỉ nên có một CTA chính; các hành động phụ đặt ở cấp độ thị giác thấp hơn (Apple HIG)

### 5. Bố cục & Đáp ứng (CAO)

- `viewport-meta` - width=device-width initial-scale=1 (không bao giờ vô hiệu hóa khả năng thu phóng)
- `mobile-first` - Thiết kế ưu tiên di động (mobile-first), sau đó mở rộng lên máy tính bảng và máy tính để bàn
- `breakpoint-consistency` - Dùng các điểm ngắt (breakpoint) có hệ thống (ví dụ: 375 / 768 / 1024 / 1440)
- `readable-font-size` - Cỡ chữ nội dung tối thiểu 16px trên di động (tránh iOS tự động phóng to)
- `line-length-control` - Di động 35–60 ký tự mỗi dòng; máy tính để bàn 60–75 ký tự
- `horizontal-scroll` - Không cuộn ngang trên di động; đảm bảo nội dung vừa khít chiều rộng khung nhìn (viewport)
- `spacing-scale` - Dùng hệ thống khoảng cách tăng dần theo bội số 4pt/8dp (Material Design)
- `touch-density` - Giữ khoảng cách giữa các thành phần thoải mái cho thao tác chạm: không chật chội, không gây chạm nhầm
- `container-width` - Chiều rộng tối đa (max-width) nhất quán trên máy tính để bàn (max-w-6xl / 7xl)
- `z-index-management` - Định nghĩa thang z-index phân tầng (ví dụ: 0 / 10 / 20 / 40 / 100 / 1000)
- `fixed-element-offset` - Thanh điều hướng cố định / thanh dưới cùng phải chừa khoảng đệm an toàn cho nội dung nằm bên dưới
- `scroll-behavior` - Tránh các vùng cuộn lồng nhau gây cản trở trải nghiệm cuộn chính
- `viewport-units` - Ưu tiên min-h-dvh thay cho 100vh trên di động
- `orientation-support` - Giữ bố cục dễ đọc và thao tác được ở chế độ màn hình ngang (landscape)
- `content-priority` - Hiển thị nội dung cốt lõi trước trên di động; thu gọn hoặc ẩn nội dung phụ
- `visual-hierarchy` - Thiết lập phân cấp thị giác qua kích thước, khoảng cách, độ tương phản — không chỉ bằng màu sắc

### 6. Kiểu chữ & Màu sắc (TRUNG BÌNH)

- `line-height` - Dùng tỷ lệ chiều cao dòng 1.5-1.75 cho văn bản nội dung
- `line-length` - Giới hạn 65-75 ký tự mỗi dòng
- `font-pairing` - Phối hợp phông chữ tiêu đề và nội dung có cá tính hài hòa
- `font-scale` - Thang cỡ chữ nhất quán (ví dụ: 12 14 16 18 24 32)
- `contrast-readability` - Chữ sẫm màu trên nền sáng (ví dụ: slate-900 trên nền trắng)
- `text-styles-system` - Dùng hệ thống kiểu chữ của nền tảng: 11 kiểu Dynamic Type của iOS / 5 vai trò chữ của Material (display, headline, title, body, label) (HIG, MD)
- `weight-hierarchy` - Dùng độ đậm nét chữ (font-weight) để củng cố phân cấp: Tiêu đề đậm (600–700), Nội dung thường (400), Nhãn trung bình (500) (MD)
- `color-semantic` - Định nghĩa token màu ngữ nghĩa (primary, secondary, error, surface, on-surface) thay vì dùng mã hex thô trong thành phần (hệ thống màu Material)
- `color-dark-mode` - Chế độ tối sử dụng các biến thể sắc độ giảm bão hòa / sáng hơn chứ không đảo ngược màu; kiểm tra độ tương phản riêng biệt (HIG, MD)
- `color-accessible-pairs` - Cặp màu chữ/nền phải đạt chuẩn 4.5:1 (AA) hoặc 7:1 (AAA); dùng công cụ để kiểm chứng (WCAG, MD)
- `color-not-decorative-only` - Màu mang chức năng (đỏ báo lỗi, xanh thành công) phải kèm biểu tượng/văn bản; tránh biểu đạt ý nghĩa chỉ bằng màu sắc (HIG, MD)
- `truncation-strategy` - Ưu tiên xuống dòng thay vì cắt bớt; khi cắt bớt phải dùng dấu ba chấm và cung cấp toàn văn qua tooltip/mở rộng (Apple HIG)
- `letter-spacing` - Tôn trọng giãn cách chữ mặc định theo từng nền tảng; tránh siết chặt khoảng cách chữ ở văn bản nội dung (HIG, MD)
- `number-tabular` - Dùng chữ số dạng bảng/đơn cách (tabular/monospaced) cho cột dữ liệu, giá tiền và bộ đếm thời gian để tránh xê dịch bố cục
- `whitespace-balance` - Sử dụng khoảng trắng có chủ đích để nhóm các mục liên quan và phân tách từng phần; tránh rối mắt (Apple HIG)

### 7. Hoạt ảnh (TRUNG BÌNH)

- `duration-timing` - Dùng 150–300ms cho vi tương tác; chuyển tiếp phức tạp ≤400ms; tránh >500ms (MD)
- `transform-performance` - Chỉ dùng transform/opacity; tránh tạo hoạt ảnh trên width/height/top/left
- `loading-states` - Hiển thị khung xương (skeleton) hoặc chỉ báo tiến trình khi thời gian tải vượt quá 300ms
- `excessive-motion` - Chỉ tạo hoạt ảnh cho tối đa 1-2 phần tử chính trên mỗi khung nhìn
- `easing` - Dùng ease-out khi đi vào, ease-in khi đi ra; tránh dùng linear cho chuyển tiếp UI
- `motion-meaning` - Mọi hoạt ảnh phải thể hiện mối quan hệ nhân-quả, không chỉ để trang trí (Apple HIG)
- `state-transition` - Các thay đổi trạng thái (hover / active / expanded / collapsed / modal) nên chuyển động mượt mà, không giật cục
- `continuity` - Chuyển tiếp trang/màn hình cần duy trì tính liên tục không gian (phần tử dùng chung, trượt theo hướng) (Apple HIG)
- `parallax-subtle` - Dùng hiệu ứng thị sai (parallax) tiết chế; phải tuân thủ reduced-motion và không gây mất phương hướng (Apple HIG)
- `spring-physics` - Ưu tiên đường cong lò xo/vật lý thay cho linear hoặc cubic-bezier để tạo cảm giác tự nhiên (hoạt ảnh mượt mà của Apple HIG)
- `exit-faster-than-enter` - Hoạt ảnh đi ra ngắn hơn đi vào (~60–70% thời lượng đi vào) để tạo cảm giác nhạy bén (chuyển động MD)
- `stagger-sequence` - Xếp lệch nhịp xuất hiện của các mục trong danh sách/lưới khoảng 30–50ms mỗi mục; tránh hiện đồng loạt hoặc quá chậm (MD)
- `shared-element-transition` - Dùng chuyển tiếp phần tử dùng chung / hero để giữ mạch liền lạc thị giác giữa các màn hình (MD, HIG)
- `interruptible` - Hoạt ảnh phải ngắt được giữa chừng; thao tác chạm/cử chỉ của người dùng lập tức hủy hoạt ảnh đang chạy (Apple HIG)
- `no-blocking-animation` - Không bao giờ chặn tương tác người dùng trong lúc chạy hoạt ảnh; UI phải luôn phản hồi được (Apple HIG)
- `fade-crossfade` - Dùng hiệu ứng mờ chéo (crossfade) khi thay thế nội dung trong cùng một vùng chứa (MD)
- `scale-feedback` - Thu phóng nhẹ (0.95–1.05) khi nhấn thẻ/nút có thể chạm; phục hồi khi thả ra (HIG, MD)
- `gesture-feedback` - Thao tác kéo, vuốt và chụm phải phản hồi trực quan theo thời gian thực bám sát ngón tay (MD Motion)
- `hierarchy-motion` - Dùng hướng tịnh tiến/thu phóng để thể hiện phân cấp: đi vào từ dưới lên = đi sâu hơn, thoát lên trên = quay lại (MD)
- `motion-consistency` - Thống nhất các token thời lượng/easing trên toàn hệ thống; mọi hoạt ảnh chia sẻ cùng nhịp điệu và cảm giác
- `opacity-threshold` - Phần tử đang mờ dần không nên nán lại dưới ngưỡng opacity 0.2; hoặc mờ hẳn hoặc giữ hiển thị
- `modal-motion` - Modal/sheet nên xuất hiện từ vị trí kích hoạt (thu phóng+mờ hoặc trượt vào) để giữ ngữ cảnh không gian (HIG, MD)
- `navigation-direction` - Điều hướng tiến tới tạo hoạt ảnh sang trái/lên trên; quay lại tạo hoạt ảnh sang phải/xuống dưới — giữ hướng nhất quán về mặt logic (HIG)
- `layout-shift-avoid` - Hoạt ảnh không được gây tính lại bố cục (layout reflow) hoặc CLS; dùng transform cho các thay đổi vị trí
### 8. Biểu mẫu & Phản hồi (TRUNG BÌNH)

- `input-labels` - Hiển thị nhãn rõ ràng cho mỗi ô nhập liệu (không chỉ dùng placeholder)
- `error-placement` - Hiển thị lỗi ngay bên dưới trường liên quan
- `submit-feedback` - Hiển thị trạng thái đang tải rồi đến thành công/lỗi khi gửi biểu mẫu
- `required-indicators` - Đánh dấu các trường bắt buộc (ví dụ: dấu hoa thị)
- `empty-states` - Hiển thị thông điệp hữu ích và hành động gợi ý khi chưa có nội dung
- `toast-dismiss` - Tự động đóng thông báo toast sau 3-5 giây
- `confirmation-dialogs` - Yêu cầu xác nhận trước khi thực hiện các hành động phá hủy
- `input-helper-text` - Cung cấp văn bản hướng dẫn cố định bên dưới các ô nhập phức tạp, không chỉ dùng placeholder (Material Design)
- `disabled-states` - Phần tử bị vô hiệu hóa dùng độ mờ giảm (0.38–0.5) + đổi con trỏ chuột + thuộc tính ngữ nghĩa (MD)
- `progressive-disclosure` - Hé lộ dần các tùy chọn phức tạp; không làm người dùng choáng ngợp ngay từ đầu (Apple HIG)
- `inline-validation` - Kiểm tra hợp lệ khi rời khỏi ô nhập (không kiểm tra theo từng phím gõ); chỉ hiển thị lỗi sau khi người dùng nhập xong (MD)
- `input-type-keyboard` - Dùng đúng kiểu input ngữ nghĩa (email, tel, number) để kích hoạt bàn phím di động phù hợp (HIG, MD)
- `password-toggle` - Cung cấp nút bật/tắt hiển thị cho các trường mật khẩu (MD)
- `autofill-support` - Sử dụng thuộc tính autocomplete / textContentType để hệ thống có thể tự động điền (HIG, MD)
- `undo-support` - Cho phép hoàn tác đối với các hành động phá hủy hoặc hàng loạt (ví dụ: toast "Hoàn tác xóa") (Apple HIG)
- `success-feedback` - Xác nhận hành động đã hoàn tất bằng phản hồi trực quan ngắn gọn (dấu tích, toast, nháy màu) (MD)
- `error-recovery` - Thông báo lỗi phải kèm hướng khắc phục rõ ràng (thử lại, chỉnh sửa, liên kết trợ giúp) (HIG, MD)
- `multi-step-progress` - Luồng nhiều bước phải hiển thị chỉ báo bước hoặc thanh tiến trình; cho phép điều hướng quay lại (MD)
- `form-autosave` - Biểu mẫu dài nên tự động lưu bản nháp để tránh mất dữ liệu khi vô tình đóng nhầm (Apple HIG)
- `sheet-dismiss-confirm` - Xác nhận trước khi đóng sheet/modal đang có thay đổi chưa lưu (Apple HIG)
- `error-clarity` - Thông báo lỗi phải nêu rõ nguyên nhân + cách sửa (không chỉ ghi "Dữ liệu không hợp lệ") (HIG, MD)
- `field-grouping` - Nhóm các trường liên quan một cách logic (fieldset/legend hoặc phân nhóm trực quan) (MD)
- `read-only-distinction` - Trạng thái chỉ đọc phải khác biệt cả về trực quan lẫn ngữ nghĩa so với trạng thái vô hiệu hóa (MD)
- `focus-management` - Sau khi gửi gặp lỗi, tự động đặt tiêu điểm vào trường không hợp lệ đầu tiên (WCAG, MD)
- `error-summary` - Khi có nhiều lỗi, hiển thị bản tóm tắt ở đầu biểu mẫu kèm liên kết neo tới từng trường (WCAG)
- `touch-friendly-input` - Chiều cao ô nhập trên di động ≥44px để đáp ứng yêu cầu vùng chạm (Apple HIG)
- `destructive-emphasis` - Hành động phá hủy dùng màu cảnh báo nguy hiểm theo ngữ nghĩa (đỏ) và được tách biệt trực quan khỏi các hành động chính (HIG, MD)
- `toast-accessibility` - Toast không được chiếm tiêu điểm; dùng aria-live="polite" để trình đọc màn hình thông báo (WCAG)
- `aria-live-errors` - Lỗi biểu mẫu dùng vùng aria-live hoặc role="alert" để thông báo cho trình đọc màn hình (WCAG)
- `contrast-feedback` - Màu sắc trạng thái lỗi và thành công phải đạt tỷ lệ tương phản 4.5:1 (WCAG, MD)
- `timeout-feedback` - Hết thời gian chờ yêu cầu phải hiển thị phản hồi rõ ràng kèm tùy chọn thử lại (MD)

### 9. Mẫu điều hướng (CAO)

- `bottom-nav-limit` - Điều hướng dưới cùng tối đa 5 mục; dùng nhãn đi kèm biểu tượng (Material Design)
- `drawer-usage` - Dùng ngăn kéo/thanh bên cho điều hướng phụ, không dùng cho hành động chính (Material Design)
- `back-behavior` - Điều hướng quay lại phải dễ đoán và nhất quán; giữ nguyên vị trí cuộn/trạng thái (Apple HIG, MD)
- `deep-linking` - Mọi màn hình chính đều phải truy cập được qua deep link / URL để chia sẻ và mở từ thông báo (Apple HIG, MD)
- `tab-bar-ios` - iOS: dùng Tab Bar ở dưới cùng cho điều hướng cấp cao nhất (Apple HIG)
- `top-app-bar-android` - Android: dùng Top App Bar kèm biểu tượng điều hướng cho cấu trúc chính (Material Design)
- `nav-label-icon` - Mục điều hướng phải có cả biểu tượng và nhãn chữ; điều hướng chỉ có biểu tượng làm giảm khả năng khám phá (MD)
- `nav-state-active` - Vị trí hiện tại phải được làm nổi bật trực quan (màu sắc, độ đậm, chỉ báo) trong thanh điều hướng (HIG, MD)
- `nav-hierarchy` - Điều hướng chính (tab/thanh dưới cùng) và điều hướng phụ (ngăn kéo/cài đặt) phải được tách biệt rõ ràng (MD)
- `modal-escape` - Modal và sheet phải cung cấp cách đóng/hủy rõ ràng; hỗ trợ vuốt xuống để đóng trên di động (Apple HIG)
- `search-accessible` - Tìm kiếm phải dễ tiếp cận (thanh trên cùng hoặc tab); cung cấp truy vấn gần đây/gợi ý (MD)
- `breadcrumb-web` - Web: dùng breadcrumb cho cấu trúc phân cấp sâu từ 3 cấp trở lên để hỗ trợ định hướng (MD)
- `state-preservation` - Điều hướng quay lại phải khôi phục vị trí cuộn, trạng thái bộ lọc và dữ liệu đã nhập trước đó (HIG, MD)
- `gesture-nav-support` - Hỗ trợ cử chỉ điều hướng hệ thống (vuốt quay lại trên iOS, quay lại dự đoán trên Android) mà không xung đột (HIG, MD)
- `tab-badge` - Dùng huy hiệu trên mục điều hướng một cách tiết chế để báo chưa đọc/đang chờ; xóa sau khi người dùng truy cập (HIG, MD)
- `overflow-menu` - Khi số hành động vượt quá không gian sẵn có, dùng menu tràn/xem thêm thay vì nhồi nhét (MD)
- `bottom-nav-top-level` - Điều hướng dưới cùng chỉ dành cho màn hình cấp cao nhất; không bao giờ lồng điều hướng con vào trong đó (MD)
- `adaptive-navigation` - Màn hình lớn (≥1024px) ưu tiên thanh bên; màn hình nhỏ dùng điều hướng dưới cùng/trên cùng (Material Adaptive)
- `back-stack-integrity` - Không bao giờ âm thầm đặt lại ngăn xếp điều hướng hoặc đột ngột nhảy về trang chủ (HIG, MD)
- `navigation-consistency` - Vị trí điều hướng phải giữ nguyên trên mọi trang; không thay đổi theo loại trang
- `avoid-mixed-patterns` - Không trộn lẫn Tab + Sidebar + Bottom Nav ở cùng một cấp độ phân cấp
- `modal-vs-navigation` - Không được dùng modal cho các luồng điều hướng chính; chúng làm gián đoạn lộ trình của người dùng (HIG)
- `focus-on-route-change` - Sau khi chuyển trang, di chuyển tiêu điểm đến vùng nội dung chính cho người dùng trình đọc màn hình (WCAG)
- `persistent-nav` - Điều hướng cốt lõi phải luôn tiếp cận được từ các trang sâu; không ẩn hoàn toàn trong các luồng phụ (HIG, MD)
- `destructive-nav-separation` - Hành động nguy hiểm (xóa tài khoản, đăng xuất) phải được tách biệt trực quan và không gian khỏi các mục điều hướng thông thường (HIG, MD)
- `empty-nav-state` - Khi một đích điều hướng không khả dụng, hãy giải thích lý do thay vì âm thầm ẩn đi (MD)

### 10. Biểu đồ & Dữ liệu (THẤP)

- `chart-type` - Chọn loại biểu đồ khớp với loại dữ liệu (xu hướng → biểu đồ đường, so sánh → biểu đồ cột, tỷ trọng → biểu đồ tròn/donut)
- `color-guidance` - Dùng bảng màu đảm bảo khả năng tiếp cận; tránh cặp chỉ có đỏ/xanh lá cho người mù màu (WCAG, MD)
- `data-table` - Cung cấp bảng dữ liệu thay thế cho khả năng tiếp cận; chỉ dùng biểu đồ sẽ không thân thiện với trình đọc màn hình (WCAG)
- `pattern-texture` - Bổ sung hoa văn, họa tiết hoặc hình dạng cho màu sắc để dữ liệu phân biệt được mà không cần dựa vào màu (WCAG, MD)
- `legend-visible` - Luôn hiển thị chú giải; đặt gần biểu đồ, không tách rời xuống dưới phần phải cuộn mới thấy (MD)
- `tooltip-on-interact` - Cung cấp tooltip/nhãn dữ liệu hiển thị giá trị chính xác khi di chuột (Web) hoặc chạm (di động) (HIG, MD)
- `axis-labels` - Gắn nhãn các trục kèm đơn vị và thang đo dễ đọc; tránh nhãn bị cắt xén hoặc xoay nghiêng trên di động
- `responsive-chart` - Biểu đồ phải tự sắp xếp lại bố cục hoặc đơn giản hóa trên màn hình nhỏ (ví dụ: cột ngang thay cho cột dọc, ít vạch chia hơn)
- `empty-data-state` - Hiển thị trạng thái trống có ý nghĩa khi không có dữ liệu ("Chưa có dữ liệu" + hướng dẫn), không để biểu đồ trắng trơn (MD)
- `loading-chart` - Dùng khung xương hoặc hiệu ứng shimmer giữ chỗ trong khi tải dữ liệu biểu đồ; không hiển thị khung trục trống rỗng
- `animation-optional` - Hoạt ảnh xuất hiện biểu đồ phải tôn trọng prefers-reduced-motion; dữ liệu phải đọc được ngay lập tức (HIG)
- `large-dataset` - Với hơn 1000 điểm dữ liệu, hãy tổng hợp hoặc lấy mẫu; cung cấp thao tác đi sâu để xem chi tiết thay vì kết xuất toàn bộ (MD)
- `number-formatting` - Dùng định dạng theo ngôn ngữ/khu vực cho số, ngày tháng, tiền tệ trên các trục và nhãn (HIG, MD)
- `touch-target-chart` - Thành phần tương tác trên biểu đồ (điểm, phân đoạn) phải có vùng chạm ≥44pt hoặc tự mở rộng khi chạm (Apple HIG)
- `no-pie-overuse` - Tránh biểu đồ tròn/donut cho >5 danh mục; chuyển sang biểu đồ cột để rõ ràng hơn
- `contrast-data` - Đường/cột dữ liệu so với nền ≥3:1; nhãn chữ dữ liệu ≥4.5:1 (WCAG)
- `legend-interactive` - Chú giải nên bấm được để bật/tắt hiển thị từng chuỗi dữ liệu (MD)
- `direct-labeling` - Với tập dữ liệu nhỏ, gắn nhãn giá trị trực tiếp trên biểu đồ để giảm thao tác đảo mắt
- `tooltip-keyboard` - Nội dung tooltip phải truy cập được bằng bàn phím và không chỉ dựa vào di chuột (WCAG)
- `sortable-table` - Bảng dữ liệu phải hỗ trợ sắp xếp với aria-sort biểu thị trạng thái sắp xếp hiện tại (WCAG)
- `axis-readability` - Các vạch chia trục không được chen chúc; duy trì khoảng cách dễ đọc, tự động bỏ bớt trên màn hình nhỏ
- `data-density` - Giới hạn mật độ thông tin trên mỗi biểu đồ để tránh quá tải nhận thức; tách thành nhiều biểu đồ nếu cần
- `trend-emphasis` - Làm nổi bật xu hướng dữ liệu hơn là trang trí; tránh gradient/đổ bóng nặng làm che mờ dữ liệu
- `gridline-subtle` - Đường lưới nên có độ tương phản thấp (ví dụ: gray-200) để không cạnh tranh với dữ liệu
- `focusable-elements` - Thành phần tương tác trên biểu đồ (điểm, cột, lát cắt) phải điều hướng được bằng bàn phím (WCAG)
- `screen-reader-summary` - Cung cấp bản tóm tắt văn bản hoặc aria-label mô tả thông tin chính của biểu đồ cho trình đọc màn hình (WCAG)
- `error-state-chart` - Tải dữ liệu thất bại phải hiển thị thông báo lỗi kèm hành động thử lại, không để biểu đồ lỗi/trống
- `export-option` - Với sản phẩm nhiều dữ liệu, cung cấp tùy chọn xuất dữ liệu biểu đồ ra CSV/hình ảnh
- `drill-down-consistency` - Tương tác đi sâu phải duy trì đường dẫn quay lại rõ ràng và breadcrumb phân cấp
- `time-scale-clarity` - Biểu đồ chuỗi thời gian phải gắn nhãn rõ độ chi tiết thời gian (ngày/tuần/tháng) và cho phép chuyển đổi
