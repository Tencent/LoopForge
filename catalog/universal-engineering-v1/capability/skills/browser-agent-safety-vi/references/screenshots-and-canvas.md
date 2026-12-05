# Ảnh chụp màn hình và Canvas

```sh
bsk screenshot --session <id> --out viewport.png
bsk screenshot --session <id> --ref @e3 --out element.png --json
bsk screenshot --session <id> --full-page --out page.png
bsk screenshot --session <id> --full-page --scope current --out loaded.png
```

Ảnh chụp màn hình trả về đường dẫn tệp PNG cục bộ; hãy xem hình ảnh để diễn giải nội dung. `--out` sẽ ghi đè tệp đã tồn tại; nếu bỏ qua cờ này, hệ thống sẽ dùng đường dẫn tạm thời. `--json` bao gồm kích thước và dung lượng tính theo byte. Không thể kết hợp `--ref` và `--full-page`.

Chế độ chụp toàn trang sẽ cuộn một trang web thông thường rồi khôi phục lại vị trí và style ban đầu của trang. Mặc định `--scope follow` sẽ cuộn theo phần nội dung được tải thêm. Sử dụng `--scope current` khi được yêu cầu chụp phạm vi hiện đã tải: chế độ này dừng ở chiều cao ban đầu của tài liệu, ngay cả khi vẫn còn biểu tượng đang tải. Nội dung xuất hiện sau ở bên dưới ranh giới đó sẽ bị loại trừ; hãy báo cáo đúng phạm vi này thay vì khẳng định toàn bộ các mục trong nguồn cấp (feed) đã được tải. Sử dụng tab do phiên kiểm soát cùng khung nhìn (viewport) ổn định; `--tab-id` nhắm mục tiêu tới một tab mà không chọn tab đó hoặc đưa cửa sổ lên tiêu điểm. Việc chuyển sang tab khác không hủy quá trình chụp; nhưng điều hướng trang, mất quyền kiểm soát hoặc kết nối lại trình gỡ lỗi (debugger) thì có. Các trang nội bộ của trình duyệt, Web Store, các bảng cuộn lồng nhau và danh sách ảo hóa (virtualized list) không được hỗ trợ. Thời gian chụp/mã hóa mặc định là 2m; `--timeout 5m` chỉ gia hạn thời gian này ở chế độ toàn trang. Hãy cấp đủ thời gian chờ cho shell để hoàn tất cả quá trình chụp lẫn truyền dữ liệu. Tuân thủ lệnh hủy; không thử lại một cách mù quáng trên các trang cuộn vô tận hoặc thay thế bằng ảnh chụp khung nhìn khi tiện ích mở rộng phiên bản cũ từ chối chụp toàn trang. Sử dụng các bản dựng CLI và tiện ích mở rộng tương thích với nhau. Tổ hợp Ctrl-C sẽ hủy thao tác; các lần chụp toàn trang thất bại sẽ không lưu ảnh chụp dở dang. Lỗi `loading_stalled` có nghĩa là phần cuối trang vẫn giữ biểu tượng đang tải nhưng chiều cao trang không tăng trong suốt 30s; đừng chỉ tăng thời hạn chờ (deadline). Chỉ chọn `current` khi phạm vi đó đáp ứng được yêu cầu. Lỗi `user_cancelled` có nghĩa là thao tác nhập của người dùng đã làm dừng quá trình chụp. Đối với các lỗi khác, hãy làm theo lý do và gợi ý trả về; không lách lỗi bằng cách chỉnh sửa trang hoặc ghép nhiều ảnh chụp màn hình lại với nhau.

Đối với `@eN canvas [visual:screenshot]`, lệnh observe chỉ trả về văn bản, không trả về điểm ảnh (pixel). Hãy chụp ảnh màn hình của tham chiếu (ref) đó khi nội dung bên trong nó quan trọng; tuyệt đối không suy đoán các điều khiển hay tên gọi trên Canvas từ các nhãn lân cận. Nếu không thể nhận hoặc hiểu hình ảnh, hãy giải thích rõ giới hạn này, yêu cầu mô hình có khả năng xử lý hình ảnh khi cần, và tiếp tục với các thông tin ngữ nghĩa sẵn có.

Đối với thao tác nhấp chuột trên Canvas theo chính sách đích (target-policy), hãy giữ lại `context_id` và `observation_id` từ bước sync, sau đó thực hiện observe và chụp ảnh màn hình của ref trực quan. Giữ lại `capture_id` của ảnh chụp màn hình đó:

```sh
bsk click @e3 --capture <capture-id> --image-x <x> --image-y <y> --session <id> \
  --context <context-id> --observation <sync-observation-id>
```

Sử dụng tọa độ và kích thước của tệp PNG GỐC, không dùng điểm ảnh hiển thị/khung nhìn đã được co giãn. Mốc cơ sở nghiêm ngặt là observation của bước sync, không phải token từ phản hồi observe mới hơn. Các lệnh gọi observe/screenshot bổ sung không thay thế mốc cơ sở đó. Ảnh chụp chỉ dùng một lần, hết hạn sau 2m, và bị vô hiệu hóa bởi một lệnh observe/snapshot/continuation khác hoặc một ảnh chụp mới hơn của ref đó, ngay cả khi các DOM ref vẫn ổn định. Với lỗi `capture_unavailable`, hình ảnh chỉ dùng để xem: hãy observe và chụp ảnh màn hình lại trước khi nhấp. Số lần nhấp 1/2, các nút chuột và phím bổ trợ (modifier) đều hoạt động; điền dữ liệu (fill) trên Canvas, bộ gõ IME, kéo (drag), di chuột (hover) và trích xuất HTML thì không. Việc vẽ lại (repaint) được phép; các thay đổi về danh tính, hình học hoặc vùng trúng đích (hit target) sẽ bị từ chối. Kiểm tra lại kết quả, sử dụng các DOM ref cho những điều khiển mới xuất hiện; kiểm tra kỹ `effect_state=unknown` trước khi thử lại bằng một ảnh chụp mới.
