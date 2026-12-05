# Hiệu năng benchmark (Performance Benchmark)

## Yêu cầu đầu vào

1. **Đường dẫn mã nguồn mục tiêu** (bắt buộc): Hàm / mô-đun / tập lệnh cần đo đạc
2. **Chỉ số hiệu năng** (bắt buộc): Thời gian thực thi / bộ nhớ / băng thông / QPS / thời gian khởi động, chọn ít nhất một
3. **Ngưỡng** (tùy chọn): Giới hạn mục tiêu, ví dụ: "mỗi lần gọi < 200ms"; nếu không cung cấp, chỉ xuất dữ liệu chuẩn
4. **Cơ sở đối chiếu** (tùy chọn): Dữ liệu chuẩn trước khi tối ưu, dùng để đối chiếu A/B

## Quy trình thực hiện

### Bước 1: Xác định bề mặt kích hoạt hiệu năng

Quét mã nguồn, định vị các đường dẫn quan trọng về hiệu năng:

- Tính toán lại trong vòng lặp (biên dịch biểu thức chính quy, nối chuỗi, I/O lặp lại)
- Thao tác hàng loạt (đọc file kích thước lớn, SQL hàng loạt, yêu cầu mạng hàng loạt)
- Lựa chọn cấu trúc dữ liệu (danh sách `list` so với tập hợp `set` so với từ điển `dict` để kiểm tra trùng lặp, nối chuỗi so với `join`)
- Thiếu bộ nhớ đệm (gọi lặp lại cùng một hàm có chi phí cao / truy vấn lặp lại cùng một dữ liệu)
- Truy vấn cơ sở dữ liệu (N+1, thiếu chỉ mục, quét toàn bảng — nếu phát hiện, chuyển hướng đến `mysql-database`)

#### Cấp độ quét tự động

Khi người dùng cung cấp đường dẫn tệp hoặc thư mục, trước tiên hãy thực hiện quét tĩnh có thể tái tạo, sau đó mới tiến hành phân tích thủ công; khi người dùng chỉ dán các đoạn mã mà không có đường dẫn truy cập được, hãy bỏ qua việc quét bằng công cụ và ghi chú rõ ràng là "Chỉ xem xét dựa trên đoạn mã".

| Cấp độ quét | Điều kiện kích hoạt | Phạm vi quét | Yêu cầu đầu xuất |
| - | - | - | - |
| Quét nhanh | Tệp đơn lẻ, hàm đơn lẻ, đoạn mã ngắn | Vòng lặp, I/O, SQL, bộ nhớ đệm trong tệp hoặc đoạn mã hiện tại | Xuất ra vị trí khớp và các mẫu nghi vấn phản mẫu (anti-pattern) |
| Quét sâu | Thư mục, mô-đun, kiểm tra hiệu năng cấp độ dự án | Điểm vào, vòng lặp, truy cập cơ sở dữ liệu, gọi mạng, bộ nhớ đệm, tác vụ bất đồng bộ | Xuất ra bản tóm tắt quét, ứng cử viên điểm nóng (hotspot) và đường dẫn xác thực tiếp theo |

Mô hình quét được khuyến nghị:

| Hạng mục quét | Mô hình tham chiếu | Rủi ro |
| - | - | - |
| Gọi cơ sở dữ liệu trong vòng lặp | Xuất hiện `query` / `select` / `find` / `where` gần `for` / `foreach` / `while` | Truy vấn N+1 |
| Yêu cầu bên ngoài trong vòng lặp | Xuất hiện `fetch` / `axios` / `requests` / `http` / `RestTemplate` gần vòng lặp | Gọi API N+1 |
| I/O đồng bộ chặn | `readFileSync` / `writeFileSync` / đọc ghi tệp đồng bộ / gọi chặn trên đường dẫn đồng thời cao | I/O chặn |
| Kéo dữ liệu không giới hạn | `.all()` / `findAll()` / `SELECT *` / truy vấn danh sách không có `LIMIT` | Mất kiểm soát về bộ nhớ và thời gian phản hồi |
| Tăng trưởng bộ nhớ đệm vô hạn | Map/dict/Object/tập hợp tĩnh toàn cục ghi liên tục mà không có TTL/giới hạn dung lượng | Rò rỉ bộ nhớ |
| Mất hiệu lực chỉ mục | `DATE(column)` / `LIKE '%xxx'` / ép kiểu ngầm định trường | Truy vấn chậm |

Kết quả quét chỉ mang tính chất điểm nghi vấn; kết luận bàn giao bắt buộc phải tiếp tục được xác thực thông qua benchmark, profile, EXPLAIN, nhật ký (log) hoặc xem xét thủ công.

#### Độ sâu phân tích phân tầng

Lựa chọn cấp độ phân tích dựa trên quy mô vấn đề, tránh phân tích quá mức cho các vấn đề đơn giản, đồng thời tránh việc các vấn đề phức tạp chỉ nhận được đề xuất nông:

| Cấp độ | Điều kiện kích hoạt | Nội dung phân tích | Hình thức đầu xuất |
| - | - | - | - |
| Phân tích nhẹ L0 | SQL đơn lẻ, hàm đơn lẻ, đoạn mã nhỏ dưới 30 dòng | Độ phức tạp trực tiếp, I/O rõ ràng, rủi ro điểm đơn | Kết luận ngắn gọn + 1 đến 3 đề xuất |
| Phân tích tiêu chuẩn L1 | Nhiều hàm, vòng lặp + DB, tái cấu trúc thông thường, mã từ 30 đến 200 dòng | Độ phức tạp, I/O, điều kiện biên, ảnh hưởng của lượng dữ liệu | Bảng điểm nóng + phương án sửa lỗi |
| Phân tích sâu L2 | Nhiều tệp, tối ưu hóa cấp kiến trúc, nghẽn cổ chai trực tuyến, trên 200 dòng hoặc liên quan đến đồng thời | Tất cả nội dung của L1 + đồng thời, bộ nhớ, bộ nhớ đệm, khả năng mở rộng, rủi ro khôi phục | Kế hoạch chẩn đoán và xác thực theo giai đoạn |

#### Phản mẫu hiệu năng cứng nhắc

| Phản mẫu | Tín hiệu điển hình | Mức độ nghiêm trọng | Hướng sửa lỗi tối thiểu |
| - | - | - | - |
| Truy vấn N+1 | Truy vấn cơ sở dữ liệu hoặc gọi API bên ngoài bên trong vòng lặp | Nghiêm trọng | Truy vấn hàng loạt, tải trước (preload), JOIN, gom nhóm, kéo dữ liệu một lần rồi nhóm theo bộ nhớ |
| I/O đồng bộ chặn | Thao tác đồng bộ tệp, mạng hoặc tác vụ CPU nặng bên trong đường dẫn yêu cầu đồng thời cao | Nghiêm trọng | Bất đồng bộ hóa, tác vụ nền, nhóm kết nối (connection pool), hàng đợi, xử lý luồng |
| Rủi ro rò rỉ bộ nhớ | Bộ nhớ đệm vô hạn, trình lắng nghe chưa được dọn dẹp, tập hợp tĩnh tăng trưởng liên tục | Cao | TTL, giới hạn dung lượng, LRU, dọn dẹp theo vòng đời |
| Kéo dữ liệu không giới hạn | Truy vấn danh sách không phân trang, không có giới hạn tối đa, kéo toàn bảng | Cao | Phân trang bắt buộc, con trỏ (cursor), xử lý theo lô, kích thước trang tối đa |

### Bước 2: Lựa chọn chiến lược tối ưu hóa

Sau khi nhận diện phản mẫu, lựa chọn chiến lược theo bản chất của vấn đề; khi không có cơ sở thực tế, chỉ có thể mô tả "lợi ích dự kiến" hoặc "lợi ích giả định", tuyệt đối không được tuyên bố là đã cải thiện.

| Chiến lược | Ngữ cảnh áp dụng | Kiểm soát rủi ro |
| - | - | - |
| Ưu tiên bộ nhớ đệm | Đọc tần suất cao, ít thay đổi, có thể chấp nhận sự không nhất quán ngắn hạn | Xác định rõ TTL, thời điểm vô hiệu hóa, phòng chống xuyên thủng/đánh sập/tuyết lở (cache penetration/breakdown/avalanche) |
| Xử lý bất đồng bộ | Tác vụ phụ không cốt lõi có thời gian chạy vượt quá ngưỡng chờ của người dùng | Xác định rõ tính bất biến (idempotent), thử lại, thư chết (dead letter), cảnh báo thất bại và tính nhất quán cuối cùng |
| Tối ưu hóa chỉ mục | Truy vấn chậm với WHERE/JOIN/ORDER BY | Bắt buộc phải cung cấp EXPLAIN, đánh giá chi phí ghi và phương án khôi phục |

Đầu xuất đề xuất tối ưu hóa cần bao gồm: Vị trí vấn đề, đường dẫn hiện tại, phương án, cơ sở lợi ích dự kiến, lệnh xác thực, phương thức khôi phục.

### Bước 3: Lựa chọn công cụ đo lường

Lựa chọn theo ngôn ngữ và ngữ cảnh:

| Ngôn ngữ | Công cụ | Ngữ cảnh áp dụng |
| - | - | - |
| Python | `cProfile` / `timeit` / `pytest-benchmark` | Thời gian hàm, điểm nóng theo từng dòng |
| Node.js | `console.time` / `benchmark.js` / `clinic` | Biểu đồ lửa (flamegraph), độ trễ vòng lặp sự kiện |
| Go | `go test -bench` / `pprof` | Profile CPU/bộ nhớ |
| Java | JMH | Kiểm thử vi mô (micro-benchmark) |
| PHP | `microtime()` / Xdebug profiler | Thời gian thực thi hàm |

**Chiến lược ưu tiên**: Nếu dự án đã có framework kiểm thử, ưu tiên sử dụng benchmark tích hợp sẵn của nó (như pytest-benchmark, go test -bench) để giảm chi phí tích hợp.

### Bước 4: Thực thi đo lường và thu thập dữ liệu

- Chạy 3 lần lấy giá trị trung vị, ghi chú sự khác biệt giữa khởi động lạnh / nóng
- Ghi lại môi trường: Mẫu CPU / số nhân, bộ nhớ, HĐH (OS), phiên bản Python
- Kiểm thử bộ nhớ ghi lại đỉnh RSS (`tracemalloc` / `memory_profiler` / `process.memory_info()`)
- Xuất dữ liệu thô + bảng đã được sắp xếp

### Bước 5: Tạo báo cáo nghẽn cổ chai

Phân tích từng điểm nóng vượt quá ngưỡng:

- Vị trí mã nguồn điểm nóng (tệp:số_dòng)
- Thời gian thực thi / mức sử dụng bộ nhớ hiện tại
- Phân tích nguyên nhân gốc rễ (tại sao chậm)
- Đề xuất tối ưu hóa (phương án cụ thể + lợi ích dự kiến)

### Bước 6: Đối chiếu trước và sau khi tối ưu hóa (nếu có cơ sở)

| Chỉ số | Trước tối ưu | Sau tối ưu | Cải thiện |
| - | - | - | - |
| Thời gian | X ms | Y ms | Z% |
| Bộ nhớ | X MB | Y MB | Z% |
| Số lần gọi | X | Y | Z% |

### Bước 6.5: Dung lượng và kiểm thử tải (Trước khi đưa lên môi trường trực tuyến)

Điểm chuẩn đơn lẻ trả lời câu hỏi "hàm này chạy nhanh thế nào", dung lượng trả lời câu hỏi "hệ thống này gánh được bao nhiêu":

| Hạng mục | Cách làm | Tiêu chuẩn phán định |
| - | - | - |
| Mục tiêu | Làm rõ QPS / số lượng đồng thời / lượng dữ liệu mục tiêu (từ kỳ vọng nghiệp vụ hoặc SLO) | Không nêu được mục tiêu → Lấy đỉnh hiện tại × 2 làm mục tiêu tạm thời và ghi chú |
| Mô hình | Mô hình lưu lượng kiểm thử tải (tỷ lệ đọc/ghi / phân phối điểm nóng / phân phối kích thước) | Chỉ kiểm thử một giao diện duy nhất rồi tuyên bố "dung lượng hệ thống" → Không đạt |
| Cấp độ | Gia áp theo bậc thang (50% → 100% → 150% → 200% mục tiêu) | Đẩy kịch khung một lần không nhìn thấy điểm uốn |
| Điểm uốn | Tìm điểm uốn nơi QPS không tăng nữa mà độ trễ tăng vọt | Điểm uốn chính là giới hạn dung lượng thực tế |
| Mức nước | Mức nước dung lượng = Đỉnh hiện tại / Dung lượng thiết kế | > 70% → Kích hoạt đánh giá mở rộng quy mô (giống cổng kiểm soát `engineering-metrics.md`) |
| Kết luận | Đưa ra "có thể hỗ trợ X QPS (bao gồm Y% dư lượng)" | Chỉ đưa ra "kiểm thử tải đạt" → Không đạt |

- Sự khác biệt giữa môi trường kiểm thử tải và môi trường sản xuất (lượng dữ liệu / thông số kỹ thuật máy / mạng) bắt buộc phải được khai báo; khi sự khác biệt quá lớn, cần ghi chú "Kết luận dung lượng ngoại suy, chưa được xác thực".
- Phân công với `engineering-metrics.md`: Cổng kiểm soát mức nước dung lượng và chi phí đơn vị do tài liệu tham khảo đó chịu trách nhiệm, phần này chịu trách nhiệm thực thi kiểm thử tải và phán định điểm uốn.

### Bước 7: Ghi lại vào bộ nhớ dự án

Sau khi hoàn thành kiểm thử chuẩn hiệu năng, tích hợp các nội dung sau vào bộ nhớ dự án (tham khảo `project-memory-management.md`):

- **Dữ liệu cơ sở hiệu năng**: Giá trị trung vị/P95/P99/đỉnh bộ nhớ, làm cơ sở đối chiếu hồi quy sau này
- **Vị trí điểm nóng và nguyên nhân gốc rễ**: tệp:số_dòng + tỷ trọng thời gian + đề xuất tối ưu hóa
- **So sánh trước và sau tối ưu**: Biên độ cải thiện và bằng chứng xác thực
- **Đường dẫn tập lệnh benchmark**: Đưa vào bộ công cụ kiểm thử để chạy liên tục
- **Cạm bẫy hiệu năng**: Các phản mẫu hiệu năng được phát hiện trong vòng này (như truy vấn N+1, vòng lặp O(n²), serialization không cần thiết)

## Định dạng đầu xuất

````markdown
## Báo cáo kiểm thử chuẩn hiệu năng

**Mã nguồn mục tiêu**: [Tên hàm/mô-đun]
**Môi trường kiểm thử**: [OS / CPU / Bộ nhớ / Phiên bản Python]

## Dữ liệu cơ sở

| Chỉ số | Trung vị | P95 | P99 | Đỉnh bộ nhớ |
|------|--------|-----|-----|---------|
| [Chỉ số 1] | [Giá trị] | [Giá trị] | [Giá trị] | [Giá trị] |

## Phân tích điểm nóng

| Vị trí | Tỷ trọng thời gian | Nguyên nhân gốc rễ | Đề xuất tối ưu hóa | Lợi ích dự kiến |
|------|---------|------|---------|---------|
| [tệp:số_dòng] | X% | [Nguyên nhân] | [Phương án] | ~Y% |

## So sánh trước và sau tối ưu hóa (nếu có cơ sở)

| Chỉ số | Trước tối ưu | Sau tối ưu | Cải thiện |
|------|--------|--------|------|

## Tập lệnh kiểm thử

```[Ngôn ngữ]
[Mã benchmark có thể tái tạo]
```
````

## Tiêu chuẩn chất lượng

- Bắt buộc phải chạy từ 3 lần trở lên để lấy giá trị trung vị, kết quả đơn lẻ không được dùng làm kết luận
- Bắt buộc phải ghi chú môi trường kiểm thử (phần cứng + phiên bản phần mềm), nếu không dữ liệu không thể tái tạo
- Phân tích điểm nóng phải có vị trí mã nguồn cụ thể (tệp:số_dòng), không được chỉ nói chung chung là "vòng lặp nào đó chậm"
- Đề xuất tối ưu hóa phải đưa ra phương án có thể thao tác, không được chỉ nói "tối ưu hóa đi"
- Không được tuyên bố "cải thiện đáng kể" khi không có đối chiếu cơ sở

## Cơ chế quay vòng thất bại (Fallback)

| Bước | Điều kiện thất bại | Mục tiêu quay vòng | Đường dẫn nâng cấp khi không thể phục hồi |
|------|---------|---------|------------------|
| Bước 1: Xác định bề mặt kích hoạt | Lượng mã quá lớn không thể định vị đường dẫn quan trọng | Chia theo hàm theo lô, ghi chú "chỉ một phần đường dẫn" | Thu hẹp phạm vi về hàm điểm vào do người dùng chỉ định |
| Bước 2: Lựa chọn chiến lược tối ưu hóa | Không có cơ sở thực tế hoặc chiến lược không rõ ràng | Chạy cơ sở trước, ghi chú "lợi ích dự kiến/lợi ích giả định" | Xuất các chiến lược ứng cử viên và sự đánh đổi, để người dùng quyết định |
| Bước 3: Lựa chọn công cụ đo lường | Công cụ không khả dụng hoặc cài đặt thất bại | Hạ cấp xuống hàm time có sẵn của ngôn ngữ | Xuất phương án bấm giờ thủ công, ghi chú độ chính xác bị hạn chế |
| Bước 4: Thực thi đo lường | Khác biệt môi trường dẫn đến dao động dữ liệu > 20% | Tăng số lần lấy mẫu lên 7 lần, xuất phương sai | Ghi chú "môi trường không ổn định", trình bày theo khoảng giá trị |
| Bước 5: Tạo báo cáo nghẽn cổ chai | Không thể xác định nguyên nhân gốc rễ điểm nóng trong phân tích tĩnh | Xuất vị trí điểm nóng + tỷ trọng thời gian, ghi chú "nguyên nhân gốc rễ chờ xác nhận" | Đề nghị người dùng bổ sung biểu đồ lửa profiler |
| Bước 6: Đối chiếu trước và sau tối ưu | Không có cơ sở trước tối ưu | Chỉ xuất chuẩn hiện tại, ghi chú "không có cơ sở đối chiếu" | Xuất bình thường |
| Bước 7: Ghi lại vào bộ nhớ dự án | Hệ thống bộ nhớ dự án không khả dụng | Xuất dữ liệu cơ sở hiệu năng ra tệp cục bộ | Ghi chú "cơ sở chưa được tích lũy", nhắc người dùng lưu thủ công |

> Tiêu chuẩn dung lượng số lần thử lại xem chi tiết tại `delivery-assurance.md` mục "Cơ sở thử lại khi thất bại", bảng này chỉ liệt kê các mục khác biệt (mục tiêu quay vòng / đường dẫn nâng cấp).

## Tài liệu tham khảo liên quan

- **code-review** (Đánh giá mã nguồn) — Sau khi phát hiện vấn đề hiệu năng tiềm ẩn, sử dụng kỹ năng này để xác thực định lượng
- **code-generation** (Sinh mã nguồn) — Sau khi sinh mã, có thể sử dụng kỹ năng này chạy kiểm thử chuẩn để xác thực hiệu năng
- **refactoring** (Đề xuất tái cấu trúc) — Chạy cơ sở trước khi tái cấu trúc, chạy đối chiếu sau khi tái cấu trúc để định lượng lợi ích tái cấu trúc
- **mysql-database** (Cơ sở dữ liệu MySQL) — Vấn đề hiệu năng SQL chuyển hướng sang `mysql-database` để thực hiện EXPLAIN / phân tích chỉ mục
- **test-generation** (Sinh ca kiểm thử) — Tập lệnh benchmark nên được đưa vào bộ kiểm thử để chạy liên tục kiểm thử chuẩn
- **software-project** (Tổng điều khiển dự án phần mềm) — Nghiệm thu hiệu năng trước khi đưa phần mềm lên môi trường trực tuyến, nộp dữ liệu cơ sở làm bàn giao
- **website-project** (Tổng điều khiển dự án trang web) — Chỉ số hiệu năng của dự án trang web, kiểm thử tải trước khi triển khai và cơ sở giám sát sau khi trực tuyến
- **project-memory-management** (Quản lý bộ nhớ dự án) — Ghi lại dữ liệu cơ sở hiệu năng làm cơ sở đối chiếu hồi quy sau này
