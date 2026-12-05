# OutOfMemoryError: Lỗi cấp phát và xu hướng bộ nhớ

Được biên soạn lại từ tệp tri thức cùng tên ở thượng nguồn; trước tiên cần tuân thủ [Quy ước bằng chứng và nguồn](index.md). Không áp dụng giới hạn heap cố định theo thiết bị; giới hạn phụ thuộc vào thiết bị, runtime, bản build, loại heap và cấu hình, phải xác nhận từ môi trường thực tế hoặc tài liệu chính thức tương ứng.

| Manh mối | Ứng viên và bằng chứng bổ sung | Hướng sửa tối thiểu | Kiểm chứng lại |
| --- | --- | --- | --- |
| `OutOfMemory when trying to allocate` | Cấp phát thất bại; ghi nhận kích thước yêu cầu, loại heap, tài nguyên còn lại, tải trước đó và xu hướng thu hồi bộ nhớ; stack tại điểm cấp phát thất bại chưa chắc là nơi đang giữ bộ nhớ | Sửa rò rỉ hoặc đỉnh tải dựa trên snapshot/chuỗi giữ tham chiếu, tránh viết lại mã khi chưa có bằng chứng | Xu hướng khi lặp lại cùng một thao tác với cùng dữ liệu trên cùng thiết bị |
| `AllocateHugeObject` | Cấp phát đơn lẻ kích thước lớn, áp lực vùng nhớ liên tục hoặc thiếu hụt tổng thể | Kiểm tra các mảng lớn, ảnh giải mã, bản sao chuỗi/cache; áp dụng xử lý theo lô có giới hạn/giảm mẫu (downsampling)/giải phóng bộ nhớ | Đầu vào tối đa dự kiến, mức độ đồng thời và chất lượng hình ảnh/tính toàn vẹn dữ liệu |
| `AllocateYoungOrHugeObject` | Nhánh cấp phát này thất bại, không thể chỉ dựa vào tên để kết luận kích thước đối tượng hoặc tình trạng rò rỉ | Kiểm tra các tham chiếu giữ lâu dài, closure, cache, đăng ký sự kiện và tài nguyên Native; khi cần thiết hãy kết hợp theo dõi bộ nhớ ở cả hai phía | Nhiều vòng vào/thoát, hủy tác vụ và chuyển đổi tiền cảnh/hậu cảnh |

Cần phân biệt trước lỗi heap ArkTS, sự cố bộ nhớ Native và việc hệ thống chấm dứt tiến trình do bộ nhớ thấp rồi mới chọn công cụ. Stack ổn định giúp xác định điểm cấp phát; stack không ổn định cũng cần đối chiếu snapshot và dòng thời gian. Thu thập snapshot ở cùng một trạng thái bằng các công cụ hiệu năng/bộ nhớ hiện có của dự án, đồng thời lưu ý chi phí tài nguyên của chính công cụ đó.

Không dùng việc ép buộc GC toàn cục, tùy tiện tăng kích thước heap, nuốt OOM hay thử lại sau mỗi lần thất bại để thay thế cho việc khắc phục nguyên nhân gốc. Mọi tuyên bố cải thiện đều cần dữ liệu trước và sau có thể so sánh được, không dựa vào một lần không bị sập để khẳng định rò rỉ đã biến mất. Mẫu nhật ký đầy đủ xem tại [Bảng tổng hợp](fault-mode-library.md).
