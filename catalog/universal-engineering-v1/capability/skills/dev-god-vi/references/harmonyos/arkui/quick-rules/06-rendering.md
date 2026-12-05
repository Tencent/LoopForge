# Danh sách và render có điều kiện

- Tham số key của ForEach/LazyForEach là tùy chọn trong API; với danh sách động, khuyến nghị dùng tường minh ID nghiệp vụ ổn định và duy nhất. Không báo nhầm khuyến nghị thành bắt buộc về mặt cú pháp.
- key theo chỉ mục không ổn định đối với thao tác chèn, xóa và sắp xếp. key định danh phần tử, trạng thái bên trong phần tử vẫn cần được theo dõi bình thường; không tạo key ngẫu nhiên mỗi lần làm mới để ép dựng lại.
- ForEach/LazyForEach/Repeat không phải là container bố cục thực tế, không nối chuỗi các thuộc tính của container như `.width()` cho chúng.
- LazyForEach sử dụng component cha hỗ trợ tải lười và thông báo thay đổi thông qua IDataSource/DataChangeListener đã triển khai. Đừng kỳ vọng chỉ thay thế trường dataSource thông thường là sẽ tự động thông báo cho framework; đối chiếu từng tên phương thức thông báo với SDK, không đoán các tên như `onDataReload`.
- Mức độ hỗ trợ của các container như List/Grid/WaterFlow/Swiper đối với tải lười, kích thước phần tử con và việc dùng lẫn nhiều bộ sinh phụ thuộc vào từng container cụ thể và phiên bản API. Hãy đảm bảo kích thước đo được và có cuộn thực tế, không cấm đồng loạt các bố cục kết hợp hợp lệ.
- Phạm vi tương thích giữa render thông thường và virtualScroll của Repeat là khác nhau. Cần đối chiếu riêng phiên bản API, hệ thống trạng thái và chiến lược tái sử dụng template; `totalCount` không nhất thiết bắt buộc khi đã biết độ dài dữ liệu.
- `cachedCount` có thể cấu hình trên các container cuộn được hỗ trợ; options của `.template()` trong Repeat cũng có thể chứa tùy chọn bộ nhớ đệm. Khi không có chuỗi gọi `.cachedCount()`/`.totalCount()` độc lập thì không tự ý thêm vào.
- Chuyển đổi điều kiện có thể hủy component nhánh; khi cần giữ trạng thái xuyên qua các nhánh, hãy đưa chủ sở hữu trạng thái lên cấp cao hơn. Nhánh rỗng không tự động là mã không hợp lệ, nhưng cần xác định rõ trải nghiệm trạng thái rỗng.

[Thẻ API](../quick-apis/13-rendering.md) · [Ràng buộc container](12-layout.md)
