# Bảng tổng hợp chế độ lỗi JSError

Biên soạn lại từ tài liệu tri thức cùng tên ở thượng nguồn, xem [Nguồn và quy trình chẩn đoán chung](index.md). Phân loại dùng để tổ chức bằng chứng, không coi cấp phân loại là nguyên nhân gốc cấp ba đã được xác nhận.

## Thứ tự đối khớp

Trước tiên đối chiếu tiến trình mục tiêu, bản dựng và thời gian, xác định loại ngoại lệ dựa theo `Reason` / error name, sau đó liên kết với message đầy đủ, code tùy chọn, ngăn xếp ứng dụng và các bước nghiệp vụ. Khi xuất hiện loại mới hoặc chuỗi chưa được ghi nhận, hãy giữ nguyên văn, đọc mã nguồn quanh vị trí lỗi và tra cứu API tương ứng; không ép khớp vào mục gần nhất.

| Manh mối nhật ký | Ứng viên cần xác nhận | Hướng sửa tối thiểu | Kiểm chứng lại |
| --- | --- | --- | --- |
| `super before use 'this'` | Nhánh hàm khởi tạo của lớp con truy cập thực thể trước khi lớp cha khởi tạo | Kiểm tra toàn bộ các nhánh khởi tạo, giữ đúng thứ tự khởi tạo | Bao phủ từng nhánh khởi tạo |
| `super() forbidden re-bind 'this'` | Cùng một nhánh khởi tạo lặp lại lớp cha | Loại bỏ lời gọi lặp trên nhánh đó, không xóa phần khởi tạo bắt buộc | Bao phủ cả nhánh có và không có điều kiện |
| `<name> is not defined` | Khai báo, phạm vi, nhập (import) hoặc sản phẩm đầu ra không khớp | Lần theo ngăn xếp ứng dụng để kiểm tra nguồn thực tế của ký hiệu, sửa lại ranh giới | Điểm vào gốc và sản phẩm phát hành |
| `ArrayBuffer is null or detached` | Chuyển giao liên luồng, giải phóng ở Native hoặc tiếp tục dùng bộ đệm đã mất hiệu lực | Xác định rõ chủ sở hữu duy nhất và điểm kết thúc sử dụng; chỉ sao chép dữ liệu theo nhu cầu nghiệp vụ | Trước/sau khi chuyển giao, truy cập lặp lại và nhánh đóng |
| `ArkTS Map's constructor cannot be directly invoked` | Cách gọi hàm khởi tạo của tập hợp thực tế được nhập không đúng quy ước | Đối chiếu cụ thể loại Map, cách nhập và phương thức khởi tạo của SDK | Tập hợp rỗng, dữ liệu khởi tạo và nhánh gọi |
| `OutOfMemory ... <size> ... <heap-type>` | Cấp phát hiện tại thất bại; rò rỉ bộ nhớ, cấp phát khối lớn hoặc đồng thời đạt đỉnh đều có thể xảy ra | Chuyển sang [Chuyên đề bộ nhớ](outofmemoryerror_patterns.md), ngăn xếp cấp phát thất bại không đồng nghĩa với nguồn rò rỉ | Xu hướng qua nhiều lượt trên cùng tải/thiết bị |
| `Terminate execution!` | Quá trình thực thi bị chấm dứt, bên kích hoạt chưa rõ ràng | Đối chiếu sự kiện hệ thống, ngăn xếp ứng dụng/ngăn xếp hỗn hợp và trạng thái trước khi chấm dứt, xác nhận nguồn kích hoạt rồi mới xử lý | Phát lại luồng kích hoạt, kiểm tra sự kiện hệ thống |
| `AggregateError` | Nhiều ngoại lệ bị gom nhóm, có thể xuất phát từ `Promise.any()`, cũng có thể do nghiệp vụ tự khởi tạo | Đọc chi tiết lỗi gom nhóm được hỗ trợ và điểm gọi, xử lý từng lỗi thực sự | Toàn bộ thất bại, thành công một phần và đầu vào rỗng |

`Promise.any()` sẽ từ chối bằng một lỗi gom nhóm khi toàn bộ đầu vào đều bị từ chối; đầu vào rỗng cũng sẽ bị từ chối. **Không thể** dựa vào `None` hay từ `AggregateError` để khẳng định đã gọi phương thức này, cũng không thể suy đoán chắc chắn có hoặc không sinh ra FaultLog; việc tạo nhật ký phụ thuộc vào môi trường chủ và nhánh xử lý ngoại lệ. Ngữ nghĩa ngôn ngữ xem tại [ECMAScript Promise.any](https://tc39.es/ecma262/multipage/control-abstraction-objects.html#sec-promise.any), mức độ khả dụng cụ thể trong ArkTS lấy theo SDK mục tiêu làm chuẩn.

Các loại khác chỉ đọc tệp tương ứng theo [Chỉ mục](index.md). Định dạng báo cáo: `Loại ngoại lệ / Manh mối khớp / Bằng chứng gốc / Ứng viên cần xác nhận / Kết quả loại trừ hoặc tái hiện`.
