# UIContext và đa thực thể

Khi chạy đa cửa sổ Stage hoặc thực thi bất đồng bộ, giao diện UI toàn cục có thể không xác định được thực thể mong muốn. Khi đã có UIContext hợp lệ, hãy ưu tiên sử dụng nó; không tự ý truy cập `this.getUIContext()` trong mã dịch vụ, mà nên để component/cửa sổ cung cấp ngữ cảnh tương ứng và quản lý vòng đời.

| Thao tác | Điểm vào thực thể (kiểm tra từng mục theo phiên bản API tối thiểu) |
|---|---|
| AlertDialog / ActionSheet | `uiContext.showAlertDialog()` / `showActionSheet()` |
| Router | `uiContext.getRouter()` |
| Toast / Hộp thoại bật lên tùy chỉnh | `uiContext.getPromptAction()` |
| Chuyển đổi pixel | `uiContext.vp2px()` / `px2vp()`, v.v. |
| Hoạt ảnh | `uiContext.animateTo()` / `keyframeAnimateTo()` |
| MediaQuery / Font / Đo lường | `getMediaQuery()` / `getFont()` / `getMeasureUtil()` |
| Observer / Chụp màn hình / Tiêu điểm | `getUIObserver()` / `getComponentSnapshot()` / `getFocusController()` |
| Context của host | `getHostContext()`, kết quả có thể rỗng và không phải mọi host đều là UIAbilityContext |

Bên trong component có thể lấy qua `this.getUIContext()`; ở phía cửa sổ có thể lấy qua `window.getUIContext()`, thời điểm lấy cần kiểm tra theo vòng đời của thực thể. Với các API không có phương thức thực thể, chỉ dùng `runScopedTask` khi tài liệu chính thức ghi rõ có hỗ trợ ràng buộc phạm vi.

Các dự án cũ mà giao diện toàn cục vẫn còn tương thích có thể giữ lại cục bộ. Khi gặp cảnh báo ngừng hỗ trợ, hãy đối chiếu điểm vào thay thế và phiên bản cụ thể của API, không được viết thành lỗi biên dịch trên mọi phiên bản đối với trường hợp chỉ "khuyến nghị gọi qua thực thể".
