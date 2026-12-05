# Chiến lược và tiến hóa kỹ thuật (technical-strategy)

> Chuyên mục tầng kỷ luật kỹ thuật: biến các câu hỏi "có nên làm không / khi nào trả nợ / khi nào trừu tượng hóa thành nền tảng / khi nào ngừng vận hành" từ trực giác thành hành động có thể phán đoán. Không thay thế `architecture-decision` (đánh đổi phương án đơn lẻ) và `engineering-metrics` (chuẩn đo lường và hạch toán chi phí).

**Kích hoạt**: lộ trình kỹ thuật, quy hoạch kỹ thuật, nợ kỹ thuật, sổ theo dõi nợ kỹ thuật, nhịp độ trả nợ, nền tảng hóa (platformization), trung đài (middle platform), thời điểm trừu tượng hóa, ngừng hỗ trợ (deprecation), ngừng vận hành (sunset), deprecated, cửa sổ tương thích, tiến hóa phiên bản.

## Phạm vi áp dụng

- **Nạp**: quy hoạch kỹ thuật liên kỳ, đăng ký và sắp xếp thứ tự nợ kỹ thuật, đánh giá nền tảng hóa, ngừng hỗ trợ và di chuyển tính năng hoặc giao diện (interface), thiết lập cửa sổ tương thích.
- **Bỏ qua**: triển khai tính năng đơn lẻ (đi theo `code-generation`); đánh đổi phương án cho một tác vụ đơn lẻ (đi theo `architecture-decision`); chuẩn đo lường và hạch toán chi phí (đi theo `engineering-metrics`); lập lịch trình và ước lượng giờ công (ngoài phạm vi kỹ năng này).
- **Tuyên bố phạm vi**: tài liệu reference này tạo ra **tiêu chí phán đoán và biểu mẫu**; các quyết định chiến lược cấp tổ chức, điều phối nguồn lực và thúc đẩy liên nhóm không nằm trong phạm vi — thông báo ra bên ngoài và thúc đẩy trong giai đoạn di chuyển do phương tiện của `tech-influence.md` đảm nhận, quyền quyết định vẫn thuộc về tổ chức.

**Thiết luật**: mọi mục "Bước tiếp theo" không viết ra được điều kiện kích hoạt đều phải chuyển sang mục "Dứt khoát không làm".

## Quy trình thực thi

### Bước 1: Lộ trình kỹ thuật (phương pháp ba cột)

| Cột | Phải trả lời | Tiêu chí (trả lời thế nào mới đạt) |
| - | - | - |
| **Làm ngay** | Đang giải quyết vấn đề **đã xảy ra** nào | Mỗi mục trỏ tới một điểm neo sự thật: phiếu yêu cầu (ticket) / mã sự cố / bất thường chỉ số |
| **Bước tiếp theo** | **Xuất hiện điều kiện gì thì khởi động** | Điều kiện phải quan sát được, phán đoán được (ví dụ: "DAU > 100 nghìn và P95 danh sách > 800ms"); không viết được → chuyển sang "Dứt khoát không làm" |
| **Dứt khoát không làm** | Lý do từ chối + **Điều kiện đánh giá lại** | Lý do lấy từ một trong các "Tín hiệu đưa vào bắt buộc phải từ chối" trong `architecture-decision.md` (thì tương lai / chạy theo số đông / thuần túy thanh lịch / kỹ thuật vị kỹ thuật / che giấu độ phức tạp) |

- Lộ trình **ghi điều kiện, không ghi mốc thời gian**: lập lịch trình thuộc về quản lý dự án, không nằm trong phạm vi kỹ năng này.
- Số lượng mục "Bước tiếp theo" không giới hạn, nhưng mỗi mục đều phải có điều kiện kích hoạt độc lập, nghiêm cấm nhiều mục dùng chung một câu "khởi động khi nguồn lực cho phép".

### Bước 2: Sổ theo dõi nợ kỹ thuật

Các trường của bảng (bảy cột, thiếu cột là không đạt):

`ID | Mô tả khoản nợ | Nguồn gốc | Lãi suất (chi phí hằng tháng) | Chi phí trả nợ | Điều kiện kích hoạt | Trạng thái`

Quy tắc:

1. **Không có lãi suất thì không tính là nợ**: khoản nào chưa tính được lãi suất thì tạm xếp hạng định tính theo "Phạm vi ảnh hưởng × Tần suất"; khoản nào ngay cả phạm vi ảnh hưởng cũng không nêu ra được (thuần túy sở thích phong cách) → **không ghi sổ**.
2. **Chỉ thêm không xóa**: sau khi trả nợ xong thì đổi trạng thái thành `closed`, giữ nguyên mục ghi (lưu lịch sử để hỗ trợ phán đoán "nợ cùng loại có tái phát hay không").
3. Chuẩn tính lãi suất thống nhất với mục "Định lượng nợ kỹ thuật" trong `engineering-metrics.md` (phương pháp lãi suất), nghiêm cấm tồn tại song song hai cách tính.

### Bước 3: Nhịp độ trả nợ (hạn mức 20%)

- Mỗi kỳ dành sẵn **20%** năng lực kỹ thuật (engineering capacity) cho việc trả nợ; **không cộng dồn qua kỳ sau** (phần chưa dùng hết ở kỳ trước không chuyển tiếp).
- Ngoại lệ (được phép vượt quá 20%) chỉ có ba trường hợp: ① Mức tăng lãi suất theo quý > 50%; ② Khoản nợ đã làm tắc nghẽn việc bàn giao yêu cầu mới; ③ Nợ thuộc nhóm bảo mật / tuân thủ (**không giới hạn hạn mức**, có thể xử lý ngay lập tức).
- Hành vi bị cấm: đẩy toàn bộ việc trả nợ sang "đợt chỉnh đốn chuyên đề" — điều này tương đương với trì hoãn vô thời hạn, phải chỉ rõ hành vi đó và sửa lại thành hạn mức thường kỳ trong lộ trình.

#### Cảnh báo và tuần tra nợ kỹ thuật (gắn vào Bước 3, tách biệt với hạn mức 20%)

Hạn mức quản lý việc "mỗi kỳ trả bao nhiêu", mục này quản lý việc "khi nào bắt buộc phải ra tay". Thời điểm tuần tra thống nhất với mục "Vòng đời sản phẩm công việc" trong `project-memory-management.md` (rút kinh nghiệm tại Step 6).

**Ngưỡng cảnh báo** (chạm bất kỳ ngưỡng nào là phải xuất ra một mục cảnh báo, không phụ thuộc vào trí nhớ thủ công):

| # | Loại cảnh báo | Tiêu chí (phán đoán nhị phân) | Hành động đề xuất |
| --- | --- | --- | --- |
| 1 | Lãi suất tăng tốc | Mức tăng lãi suất theo quý của một khoản nợ đơn lẻ > 50% | Nâng cấp ưu tiên trả nợ, có thể vượt hạn mức 20% (tái sử dụng ngoại lệ ① ở Bước 3) |
| 2 | Tổng lượng vượt ngưỡng | Tổng lãi suất của các khoản nợ chưa trả > Năng lực kỹ thuật kỳ hiện tại × 20% | Đưa vào kế hoạch trả nợ kỳ sau; nếu vẫn vượt thì sắp xếp lại mức ưu tiên yêu cầu |
| 3 | Điều kiện kích hoạt đã thỏa mãn | Tiêu chí ở cột `Điều kiện kích hoạt` trong sổ theo dõi đã thành lập nhưng trạng thái vẫn là `open` | Xử lý ngay lập tức, hoặc hạ cấp tường minh thành "Chấp nhận và ghi nhận" kèm điều kiện đánh giá lại |
| 4 | Quá hạn chưa trả | Cùng một ID liên tiếp 2 kỳ không được đưa vào kế hoạch trả nợ | Phát cảnh báo và nêu rõ lý do tắc nghẽn; đến kỳ thứ ba vẫn không có hành động → chuyển sang "Dứt khoát không làm" và ghi điều kiện đánh giá lại |

**Đầu vào ghi sổ (bắt buộc)**: trong quá trình bàn giao nếu xuất hiện bất kỳ tình huống nào dưới đây, phải ghi vào sổ theo dõi khi kết thúc (`ID | Mô tả khoản nợ | Nguồn gốc | Lãi suất | Chi phí trả nợ | Điều kiện kích hoạt | Trạng thái`):

- Sử dụng workaround thay vì proper fix (nguồn gốc ghi `workaround`, đồng thời nêu rõ lý do chưa làm proper fix);
- Khoảng trống còn sót lại sau khi hạ cấp tính năng / thu hẹp phạm vi;
- Khiếm khuyết phát hiện khi rà soát hoặc rút kinh nghiệm nhưng chưa sửa trong lượt này;
- Khoản nợ sẵn có bị bỏ qua do đánh giá miễn trừ.

**Đầu ra**: danh sách cảnh báo `ID | Loại cảnh báo | Căn cứ | Hành động đề xuất`, ghi vào Decision Record trong bộ nhớ dự án; khi không có cảnh báo phải tuyên bố tường minh "Kỳ này không có cảnh báo nợ kỹ thuật", nghiêm cấm im lặng bỏ qua.

### Bước 4: Đánh giá nền tảng hóa (chỉ làm khi đồng thời thỏa mãn cả ba điều kiện)

| Điều kiện | Tiêu chí | Khi không thỏa mãn |
| - | - | - |
| Nhu cầu lặp lại | Có ≥3 bên nghiệp vụ tồn tại cùng một nhu cầu, và liệt kê được **tên từng bên + điểm lặp lại** | Xây dựng nền tảng cho 2 bên nghiệp vụ = trừu tượng hóa quá mức |
| Ranh giới ổn định | Liệt kê lịch sử thay đổi trong N kỳ gần nhất, xác nhận không có biến động mang tính cấu trúc | Ranh giới chưa định hình đã trừu tượng hóa = nguồn gốc của việc làm lại |
| Lợi ích thấy rõ ngay trong kỳ | Nhân lực / sự cố / chi phí tiết kiệm được **có thể định lượng** | Lợi ích không định lượng được → ghi vào "Dứt khoát không làm" |

- Bất kỳ điều kiện nào không thỏa mãn → **không làm**, ghi vào mục "Dứt khoát không làm" trong lộ trình và ghi rõ điều kiện đánh giá lại (đồng bộ với mục "Phán đoán không làm" trong `architecture-decision.md`).
- Phản mẫu (anti-pattern): "sau này sẽ có nhiều bên nghiệp vụ hơn" thuộc **tín hiệu thì tương lai**, không dùng làm căn cứ.

### Bước 5: Ngừng hỗ trợ và tiến hóa (ba giai đoạn)

| Giai đoạn | Hành động | Tiêu chí đầu ra |
| - | - | - |
| **Thông báo** | Gắn nhãn deprecated + đưa ra phương án thay thế và lộ trình thời gian | Danh sách bên sử dụng đã được liệt kê và đã thông báo tới từng cá nhân / từng nhóm |
| **Chạy song song** | Bản mới và cũ cùng tồn tại, gắn đo đếm (telemetry) thống kê lưu lượng gọi ở luồng cũ | Lưu lượng gọi luồng cũ = 0, hoặc chỉ còn lại **danh sách miễn trừ bằng văn bản** |
| **Gỡ bỏ** | Xóa luồng cũ và dọn dẹp các tham chiếu | Kết quả `grep` dấu vết định danh cũ = **0** |

**Xác định cửa sổ tương thích** (độ dài cửa sổ = f(số lượng bên sử dụng, chi phí di chuyển)):

| Số lượng bên sử dụng | Chi phí di chuyển | Cửa sổ tối thiểu |
| - | - | - |
| 1–2 bên (trong phạm vi kiểm soát được) | Thấp | 1 chu kỳ phát hành |
| 3–10 bên | Trung bình | 2 chu kỳ phát hành |
| >10 bên, hoặc có bên gọi từ bên ngoài | Cao | Thông báo + chạy song song ≥ 1 quý |

- **Khi có bên gọi từ bên ngoài, không được đơn phương quyết định cửa sổ** — bắt buộc dùng RFC của `tech-influence.md` để truyền tải thông báo và giai đoạn di chuyển.
- Các giá trị trong bảng là mức sàn; không được thấp hơn, có thể cao hơn kèm giải thích lý do.

### Bước 6: Kiểm chứng và kết tinh

- Mỗi lần thay đổi lộ trình / sổ theo dõi / kế hoạch ngừng hỗ trợ đều ghi vào Decision Record trong bộ nhớ dự án (kèm điều kiện thu hồi).
- Sau khi trả nợ phải kiểm chứng hồi quy (tham chiếu `performance-benchmark.md` hoặc bộ kiểm thử tương ứng), đồng thời đính kèm vị trí bằng chứng (`tệp:số dòng` hoặc câu lệnh) tại dòng `closed` trong sổ theo dõi.

## Định dạng đầu ra

```
## Lộ trình kỹ thuật
| Làm ngay (điểm neo sự thật) | Bước tiếp theo (điều kiện khởi động) | Dứt khoát không làm (lý do + điều kiện đánh giá lại) |

## Sổ theo dõi nợ kỹ thuật
| ID | Mô tả | Nguồn gốc | Lãi suất | Chi phí trả nợ | Điều kiện kích hoạt | Trạng thái |

## Kết luận nền tảng hóa
Phán đoán: Làm / Không làm; Căn cứ: kết luận từng điều kiện trong ba điều kiện (Nhu cầu lặp lại / Ranh giới ổn định / Lợi ích thấy rõ ngay trong kỳ)

## Kế hoạch ngừng hỗ trợ
Giai đoạn: Thông báo / Chạy song song / Gỡ bỏ; Cửa sổ tương thích: X; Danh sách bên sử dụng: …; Danh sách miễn trừ: …
```

## Tiêu chuẩn chất lượng

- "Bước tiếp theo" không có điều kiện khởi động là không đạt, không được thay thế bằng "khi nguồn lực cho phép".
- Mục nợ kỹ thuật phải có lãi suất; khoản nào không có lãi suất thì không được ghi sổ là nợ.
- Ba điều kiện nền tảng hóa phải đưa ra kết luận cho từng điều kiện một, nghiêm cấm chỉ viết "quyết định sau khi đánh giá".
- Ngừng hỗ trợ bắt buộc phải có danh sách bên sử dụng và danh sách miễn trừ, nghiêm cấm cách diễn đạt không có danh sách kiểu "ngừng vận hành hàng loạt".
- Đầu ra không được chứa lịch trình / ước lượng giờ công (ngoài phạm vi kỹ năng này, phải chuyển cho quản lý dự án tiếp nhận).

## Cơ chế dự phòng khi thất bại

| Bước | Điều kiện thất bại | Mục tiêu lùi dự phòng | Đường leo thang khi không thể khôi phục |
| - | - | - | - |
| Bước 1: Lộ trình kỹ thuật | Điều kiện "Bước tiếp theo" không thể định lượng | Đổi sang điều kiện nhị phân quan sát được (ví dụ "xuất hiện bên nghiệp vụ thứ 3") | Gắn nhãn "Chờ xác định điều kiện", chuyển người dùng xác nhận |
| Bước 2: Sổ theo dõi nợ kỹ thuật | Không thể ước lượng lãi suất | Lùi về xếp hạng định tính theo "Phạm vi ảnh hưởng × Tần suất" | Gắn nhãn "Chờ định lượng lãi suất", đưa vào yêu cầu gắn đo đếm của `engineering-metrics` |
| Bước 3: Nhịp độ trả nợ | Không có dữ liệu năng lực kỹ thuật | Xuất quy tắc hạn mức và danh sách dữ liệu cần thiết | Gắn nhãn "Chưa áp dụng được hạn mức", nhắc thu thập bổ sung |
| Bước 4: Đánh giá nền tảng hóa | Không xác định được số lượng bên nghiệp vụ | Liệt kê danh sách các bên nghiệp vụ ứng viên để xác nhận | Mặc định "Không làm" và ghi điều kiện đánh giá lại |
| Bước 5: Ngừng hỗ trợ | Không lấy được danh sách bên sử dụng | Quét các điểm gọi trước để tạo danh sách | Gắn nhãn "Danh sách chưa đầy đủ", nghiêm cấm chuyển sang chạy song song |
| Bước 6: Kiểm chứng và kết tinh | Bộ nhớ dự án không khả dụng | Xuất thành tệp cục bộ và đánh dấu chưa kết tinh | Nhắc người dùng lưu thủ công |

> Chuẩn số lần thử lại xem thống nhất tại mục "Đường cơ sở thử lại khi thất bại" trong `delivery-assurance.md`, bảng này chỉ liệt kê các hạng mục khác biệt (mục tiêu lùi dự phòng / đường leo thang).

## Reference liên quan

- **architecture-decision** (Quyết định kiến trúc) — đánh đổi phương án đơn lẻ đi theo quy trình quyết định; reference này quản lý liên kỳ và tiến hóa
- **engineering-metrics** (Đo lường hiệu năng và chi phí) — chuẩn tính lãi suất nợ kỹ thuật, nguồn dữ liệu năng lực và chi phí
- **tech-influence** (Phương tiện tạo ảnh hưởng kỹ thuật) — thông báo ngừng hỗ trợ / thúc đẩy giai đoạn di chuyển được truyền tải bằng RFC
- **incident-review** (Rút kinh nghiệm sự cố và SLO) — các khoản nợ mang tính cấu trúc lộ ra từ sự cố sẽ được đưa vào sổ theo dõi
- **production-readiness** (Sẵn sàng cho môi trường production) — gỡ bỏ khi ngừng hỗ trợ là hành động phát hành, đi theo lộ trình cuốn chiếu từng bước
- **project-memory-management** (Quản lý bộ nhớ dự án) — các thay đổi của lộ trình và sổ theo dõi được kết tinh thành Decision Record
