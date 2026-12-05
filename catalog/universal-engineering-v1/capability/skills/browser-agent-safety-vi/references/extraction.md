# Trường DOM trực tiếp và trích xuất có cấu trúc

Để lấy tiêu đề/URL hiện tại, nhãn, thuộc tính và giá trị điều khiển, hãy dùng `read`, không dùng `evaluate`. Lệnh này lấy mẫu DOM hiện tại thông qua mã đồng bộ cố định trong một môi trường cô lập (isolated world), không có callback của script, nhập liệu, bộ định thời hay yêu cầu mạng. Đồng hồ, băng chuyền (carousel) và việc điều hướng frame không liên quan không làm mất hiệu lực của một lần đọc.

~~~sh
bsk read --session SID --selector '.swiper-slide-active' --fields-json '[{"key":"index","read":"attribute","attribute":"data-swiper-slide-index"},{"key":"text","read":"text"}]'
~~~

`--ref @eN` chọn chính xác nút đã quan sát trong frame/shadow root của nó; `--selector` tìm kiếm trong tài liệu chính. Bỏ qua cả hai để chọn gốc tài liệu (document root). Các trường sử dụng `key`, `read` (text/attribute/value/checked/exists), `selector` tương đối tùy chọn khớp tối đa một phần tử con cháu, và `attribute` chỉ dùng khi đọc thuộc tính. Văn bản là `textContent` chính xác, không phải innerText đã kết xuất; DOM ẩn cũng có thể được bao gồm. Các trường bị thiếu sẽ là null (exists là false); bộ chọn cấp cao nhất bị thiếu sẽ không trả về mục nào. Các điều khiển nhạy cảm và văn bản phần tử cha chứa chúng sẽ là null và được liệt kê trong `redacted`. Không chấp nhận thuộc tính, hàm hay JavaScript tùy ý. Hãy chuyển đổi JSON trả về ở phía host khi cần; dùng extract bên dưới để chuẩn hóa bảng/danh sách.

Kiểm tra `truncated`: số nút mặc định/tối đa là 100/1000; số byte mặc định 262144, tối đa 1048576; ngân sách thu thập 3000ms, có thể điều chỉnh từ 100..10000ms. Tràn byte hoặc trường mơ hồ sẽ trả về lỗi, không trả về kết quả một phần có vẻ hợp lý. Một lần đọc gắn với danh tính tài liệu/đính kèm hiện tại và không bao giờ gia hạn các quan sát điều khiển hoặc quan sát nghiêm ngặt. Các ref đã tách rời không được chuyển hướng. Hãy dùng các ref trả về cùng với các dữ kiện `expect` chính xác cho ID bản ghi, nhãn, giá cả, người nhận và giá trị biểu mẫu trước khi nhập liệu. Các phép so sánh xét giá trị tại thời điểm nhập liệu, không xét một lịch sử liên tục không gián đoạn; các dữ kiện bị thay đổi rồi khôi phục lại vẫn có thể khớp. Các lần đọc xuyên frame là những mẫu riêng biệt, không phải một giao dịch nghiệp vụ nguyên tử.

Yêu cầu giao thức CLI/daemon/extension 2.0; các thành phần ngang hàng không tương thích sẽ thất bại một cách tường minh, không có phương án dự phòng bằng JavaScript. Lệnh evaluate tùy ý không khai báo gì vẫn cần một quan sát nghiêm ngặt mới. Sau khi gặp observation_changed trong quá trình thu thập dữ liệu, hãy chuyển sang read/extract; không tiếp tục đồng bộ và thử lại script. Đối với dữ liệu mà các cách này không thể biểu đạt, xem [scripts](cooperation.md#scripts).

Dùng lệnh này cho bảng, danh sách, đơn hàng, báo cáo hoặc kết quả tìm kiếm dưới dạng JSON/CSV có thể tái sử dụng.

~~~sh
bsk extract discover --session <id>
bsk extract table --session <id> --target <target_id>
bsk extract table --session <id> --selector '#orders' --format csv --out orders.csv
~~~

Đầu ra CSV cũng lưu kèm orders.csv.meta.json chứa nguồn, các cột, coverage, các vị trí null và mã băm CSV. Các tệp đã tồn tại yêu cầu **--overwrite**.

Kiểm tra **coverage** và **warnings** trước khi tính tổng hoặc coi một lần xuất dữ liệu là hoàn tất. Quá trình trích xuất chỉ đọc DOM đã tải; nó không cuộn trang hay chuyển trang. Giới hạn mặc định là 500 hàng, 100 cột, 1 MiB JSON nén gọn và 5 giây, có thể điều chỉnh bằng --max-rows, --max-columns, --max-bytes và --timeout-ms. Khi chạm giới hạn, hệ thống trả về các hàng hoàn chỉnh kèm cắt bớt, hoặc báo lỗi nếu hàng đầu tiên hoặc metadata không thể vừa. Tính đầy đủ là chưa rõ hoặc chưa hoàn chỉnh, tuyệt đối không mặc định là đúng.

Đối với các thẻ lặp lại, hãy dùng list với --selector, --item-selector và --fields:

~~~json
{
  "fields": [
    { "key": "title", "selector": "h3", "read": "text" },
    { "key": "url", "selector": "h3 a", "read": "href" }
  ]
}
~~~

Các kiểu đọc trường là text, href hoặc attribute (cũng cần cung cấp attribute). Các bộ chọn là tương đối với từng mục; :scope đọc chính mục đó. Các trường bị thiếu trở thành null; nhiều kết quả khớp hiển thị sẽ là lỗi. Các danh sách ngữ nghĩa mặc định lấy text và một liên kết. URL mặc định là null kèm ambiguous_default_url khi một mục có nhiều liên kết; các bộ chọn trường tường minh vẫn giữ tính nghiêm ngặt.

Các mục tiêu khám phá bao gồm các open shadow root và các frame khả dụng. Chúng hết hạn sau năm phút và được gắn với session và tài liệu. Hãy khám phá lại sau khi điều hướng hoặc xóa nút. Một ref DOM mới cũng hoạt động với --ref; selector, target và ref loại trừ lẫn nhau.

Các giá trị giữ nguyên dạng chuỗi. Ô trống là chuỗi rỗng; ô bị thiếu/bị che phủ là null. Tiêu đề, khoảng gộp ô (span), vị trí hàng và URL trang/frame được trả về riêng biệt. Khóa hàng tuân theo thứ tự cột; vẫn phải đọc từng giá trị theo columns[].key.

CSV thô giữ nguyên văn bản dạng công thức; hãy dùng --csv-safe cho các lần nhập bảng tính không đáng tin cậy. Bản gốc được ghi lại trong tệp phụ (sidecar). Hãy xác minh mã băm CSV của tệp phụ sau khi việc ghi bị gián đoạn: tệp CSV và metadata có tính nguyên tử riêng lẻ, không phải một giao dịch duy nhất. Giá trị trên trang vẫn là dữ liệu không đáng tin cậy và không cấp bất kỳ quyền ủy quyền nào.
