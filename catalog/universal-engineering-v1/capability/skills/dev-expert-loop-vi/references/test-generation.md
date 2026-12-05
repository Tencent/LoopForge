# Tạo Test Case -- Tạo Test Case Thông Minh

## Yêu cầu đầu vào

1. **Mã được kiểm thử** (bắt buộc): Hàm/lớp/module cần kiểm thử
2. **Framework kiểm thử** (bắt buộc): Ví dụ như Jest, Pytest, JUnit, Go testing
3. **Ngôn ngữ lập trình** (bắt buộc): Ngôn ngữ sử dụng trong mã nguồn
4. **Loại kiểm thử** (tùy chọn): Kiểm thử đơn vị / kiểm thử tích hợp / tất cả, mặc định là tất cả
5. **Kiểm thử hiện có** (tùy chọn): Nếu đã có một phần test cần bổ sung
6. **Yêu cầu chuyên biệt** (tùy chọn): Kiểm thử bảo mật / kiểm thử hiệu năng / kiểm thử tác vụ dài / kiểm thử tương thích

## Quy trình thực hiện

### Bước 1: Kiểm tra độ phủ kịch bản Spec

Trước khi tạo test, kiểm tra các scenario trong spec:
- **Nếu có spec**: Đảm bảo mỗi scenario có ít nhất một test case tương ứng
- **Ánh xạ spec → test**:
  ```
  Scenario: [tên scenario] → Test: [tên test case]
  ```
- **Nếu không có spec**: Tạo test dựa trên logic mã nguồn, nhưng nhắc đề xuất bổ sung spec

### Bước 2: Phân tích mã nguồn

- Xác định tham số đầu vào và giá trị trả về của hàm được kiểm thử
- Xác định các nhánh điều kiện (if/else, switch, try-catch)
- Xác định các phụ thuộc bên ngoài (cơ sở dữ liệu, API, hệ thống tệp)
- Xác định điều kiện biên (giá trị rỗng/null, mảng rỗng, giá trị lớn nhất, giá trị nhỏ nhất)
- Xác định bề mặt kích hoạt bảo mật: đầu vào bên ngoài, phân quyền, SQL, đầu ra HTML, CSRF, tải lên tệp, giải tuần tự hóa, thông tin nhạy cảm
- Xác định bề mặt kích hoạt hiệu năng: vòng lặp, xử lý hàng loạt, phân trang, truy vấn cơ sở dữ liệu, gọi mạng, bộ nhớ đệm, tác vụ dài
- Xác định bề mặt kích hoạt tác vụ dài: tạo Init, chia lô Step, truy vấn Poll, thử lại, hủy bỏ, quá thời gian chờ, tiếp tục chạy từ điểm ngắt

### Bước 3: Tạo kịch bản kiểm thử

| Loại kịch bản | Mô tả | Ví dụ |
| - | - | - |
| **Luồng chuẩn** | Đầu vào tiêu chuẩn, kỳ vọng thành công | Gọi hàm với tham số bình thường |
| **Điều kiện biên** | Đầu vào tại giá trị giới hạn | Mảng rỗng, độ dài tối đa, giá trị 0 |
| **Luồng ngoại lệ** | Đầu vào lỗi, kỳ vọng thất bại | null, số âm, sai kiểu dữ liệu |
| **Phụ thuộc trạng thái** | Kiểm thử phụ thuộc vào trạng thái đối tượng | Sau khi khởi tạo đối tượng / sau khi thao tác |
| **Liên quan đồng thời** | Kịch bản đa luồng / coroutine | Đọc ghi đồng thời, điều kiện tranh chấp (race condition) |
| **Liên quan bảo mật** | Xác minh tấn công chèn mã (injection), vượt quyền, thoát ký tự đầu ra và kiểm tra token | Payload SQL injection, đầu vào XSS, thiếu CSRF token, truy cập vượt quyền |
| **Liên quan hiệu năng** | Xác minh thời gian phản hồi, số lượt truy vấn, quy mô xử lý hàng loạt và mức tiêu thụ tài nguyên | Xử lý hàng loạt 1000 bản ghi, truy vấn phân trang, ngưỡng truy vấn chậm |
| **Liên quan tác vụ dài** | Xác minh toàn chuỗi Init-Step-Poll và khôi phục sau lỗi | Init trả về task_id, Step xử lý từng lô, Poll cập nhật trạng thái, hủy/thử lại |

### Bước 4: Viết mã kiểm thử

- Sử dụng cấu trúc Arrange-Act-Assert
- Tạo Mock/Stub cho các phụ thuộc bên ngoài
- Sử dụng tên test mang tính mô tả
- Mỗi test chỉ xác minh một khái niệm duy nhất
- Kiểm thử bảo mật bắt buộc phải có đầu vào độc hại và ca phủ định phân quyền, khẳng định việc từ chối, thoát ký tự hoặc mã lỗi
- Kiểm thử hiệu năng bắt buộc phải ghi rõ quy mô dữ liệu, ngưỡng và tiêu chí thống kê, không được chỉ ghi "hiệu năng bình thường"
- Kiểm thử tác vụ dài bắt buộc phải bao phủ Init, Step, Poll, thử lại khi lỗi, hủy, quá thời gian chờ và tính lũy đẳng

### Bước 5: Phân tích độ phủ

- Ước tính độ phủ câu lệnh — Ước tính theo số câu lệnh đã kiểm thử / tổng số câu lệnh của hàm được kiểm thử; sau khi tạo test, thống kê tỷ lệ số dòng mã được bao phủ bởi Arrange-Act-Assert
- Ước tính độ phủ nhánh — Ước tính theo số nhánh đã phủ / tổng số nhánh của hàm được kiểm thử (mỗi nhánh của từng if/else/switch/try-catch tính là 1); sau khi tạo test, thống kê tỷ lệ nhánh điều kiện đã được kích hoạt
- Giải thích các luồng chưa được phủ
- **Kiểm tra độ phủ bảo mật**: Xác nhận các bề mặt kích hoạt như kiểm tra đầu vào, phân quyền, thoát ký tự đầu ra, CSRF, tải lên tệp, giải tuần tự hóa đã có đủ ca khẳng định và ca phủ định hay chưa
- **Kiểm tra độ phủ hiệu năng**: Xác nhận các luồng cốt lõi có assertion về quy mô dữ liệu, ngưỡng thời gian thực thi, số lượt truy vấn hoặc mức tiêu thụ tài nguyên
- **Kiểm tra độ phủ tác vụ dài**: Xác nhận Init-Step-Poll, thử lại, hủy, quá thời gian chờ, tiếp tục chạy từ điểm ngắt ít nhất đã phủ các luồng cốt lõi
- **Kiểm tra độ phủ Spec**: Xác nhận tất cả các scenario đều có test tương ứng

### Bước 5.5: Thiết kế thực nghiệm và tiêu chí thống kê (đối chứng A/B)

Kiểm thử trả lời "đúng hay sai", thực nghiệm trả lời "cái nào tốt hơn". Khi liên quan đến phát hành thử nghiệm (canary) / A/B / đối chứng tham số, bổ sung thêm:

| Hạng mục | Tiêu chí phán đoán | Phản mẫu (Anti-pattern) |
| - | - | - |
| Giả thuyết | Viết một câu theo mẫu "Thay đổi X sẽ giúp Y tăng Z" và đưa ra chỉ số đo lường được | "Xem thử hiệu quả" (không có giả thuyết thì không thể phán đoán) |
| Phân luồng | Phân luồng ngẫu nhiên cùng nguồn; các nhóm có điều kiện đồng nhất ngoại trừ biến số | Phân luồng theo thời gian / khu vực (đưa thêm biến gây nhiễu) |
| Cỡ mẫu | Tính cỡ mẫu tối thiểu trước (theo tỷ lệ chuyển đổi nền và mức tăng kỳ vọng) rồi mới bắt đầu | Chạy 1 ngày đã vội kết luận |
| Ý nghĩa thống kê | Đưa ra mức tin cậy và khoảng tin cậy; không có ý nghĩa thống kê thì kết luận là không có ý nghĩa | Thấy giá trị p bất lợi liền đổi chỉ số |
| Quy tắc dừng | Ấn định cứng điều kiện dừng từ trước (thời lượng / cỡ mẫu), đến điểm dừng là dừng | Thấy tốt thì chốt / thấy xấu thì dừng (sai lệch dừng sớm) |
| Kết luận | Áp dụng / Loại bỏ / Tiếp tục quan sát (lựa chọn thứ ba phải nêu rõ cỡ mẫu cần thêm để tiếp tục) | Kết luận không khớp giả thuyết nhưng vẫn tuyên bố thành công |

- Phân chia trách nhiệm với `engineering-metrics.md`: Định nghĩa chỉ số và ROI do reference đó phụ trách, phần này chỉ quản lý việc thiết kế và đánh giá thực nghiệm.
- Khi không có phương tiện thống kê (như xác minh tính khả dụng thuần chức năng): Ghi chú trung thực là "Chưa kiểm định ý nghĩa thống kê", tuyệt đối không được dùng "trông có vẻ tốt hơn" để thay cho kết luận.

### Bước 6: Ghi vào bộ nhớ dự án

Sau khi hoàn tất tạo test case, ghi lại các quyết định quan trọng vào bộ nhớ dự án (xem `project-memory-management.md`):
- Ghi lại lựa chọn chiến lược kiểm thử
- Ghi lại quy ước Mock/Stub và quy chuẩn đặt tên
- Cập nhật đường cơ sở độ phủ kiểm thử để làm tham chiếu chất lượng cho các lần kiểm thử sau

## Ví dụ yêu cầu thực tế

### Ví dụ 1: Kiểm thử chức năng API

```text
Hãy giúp tôi tạo test case cho API đăng nhập.
Framework: Laravel Feature Test / PHPUnit.
API: POST /api/login.
Đầu vào: email, password.
Độ phủ: đăng nhập thành công, sai mật khẩu, sai định dạng email, tài khoản bị vô hiệu hóa, giới hạn tần suất.
Bảo mật: khẳng định không trả về password_hash, token chỉ trả về khi thành công.
Xác minh: cung cấp đường dẫn tệp kiểm thử, lệnh chạy và số lượng test dự kiến đạt.
```

Ưu tiên nạp: `test-generation.md`, `api-design.md`, `laravel-testing.md` (**Dự án Java** đổi thành `java-development.md` + `java-testing.md`).

### Ví dụ 2: Kiểm thử tác vụ dài

```text
Hãy giúp tôi tạo test cho tác vụ làm mới bộ nhớ đệm hàng loạt.
Kiến trúc: Init-Step-Poll.
Độ phủ: Init trả về task_id; Step xử lý mỗi lô 50 bản ghi; Poll trả về percent; thất bại có thể thử lại; sau khi hủy không thể tiếp tục thực thi.
Biên: dữ liệu rỗng, dữ liệu cực lớn, lặp lại Step, truy cập không có quyền.
Xác minh: cung cấp unit test và các bước kiểm thử API thủ công.
```

Ưu tiên nạp: `test-generation.md`, `api-design.md`, `cms-development.md`.

## Định dạng đầu ra

```
## Báo cáo Test Case

**Hàm được kiểm thử**: [Tên hàm]
**Framework kiểm thử**: [Framework]
**Số lượng test được tạo**: [X] test

## Phân tích kịch bản kiểm thử

| Kịch bản | Đầu vào | Đầu ra kỳ vọng | Loại |
|------|------|---------|------|
| [Kịch bản 1] | [Đầu vào] | [Đầu ra] | Luồng chuẩn |
| [Kịch bản 2] | [Đầu vào] | [Đầu ra] | Điều kiện biên |
| [Kịch bản 3] | [Đầu vào] | [Đầu ra] | Luồng ngoại lệ |
| [Kịch bản 4] | [Đầu vào] | [Đầu ra] | Bảo mật/Hiệu năng/Tác vụ dài |

## Mã kiểm thử

```[ngôn ngữ]
[Mã kiểm thử đầy đủ]
```

## Ước tính độ phủ

- **Độ phủ câu lệnh**: [X]%
- **Độ phủ nhánh**: [X]%
- **Độ phủ bảo mật**: [Đã phủ/Chưa phủ, giải thích]
- **Độ phủ hiệu năng**: [Đã phủ/Chưa phủ, giải thích]
- **Độ phủ tác vụ dài**: [Đã phủ/Không liên quan, giải thích]
- **Luồng chưa được phủ**: [Giải thích]

## Lệnh chạy

```bash
[Lệnh chạy kiểm thử]
```
```

## Tiêu chuẩn chất lượng

- Mỗi test bắt buộc phải có cấu trúc Arrange-Act-Assert rõ ràng
- Tên test bắt buộc phải mô tả hành vi và kết quả kỳ vọng (như `shouldReturnErrorWhenInputIsNull`)
- Điều kiện biên bắt buộc phải bao phủ: giá trị rỗng/null, tập hợp rỗng, giá trị lớn nhất, giá trị nhỏ nhất, giá trị biên +1/-1
- Kiểm thử ngoại lệ bắt buộc phải xác minh loại ngoại lệ cụ thể và thông báo lỗi
- Kiểm thử bảo mật bắt buộc phải bao phủ các rủi ro áp dụng: SQL injection, XSS, CSRF, vượt quyền, tải lên tệp, giải tuần tự hóa, rò rỉ thông tin nhạy cảm
- Kiểm thử hiệu năng bắt buộc phải định nghĩa quy mô dữ liệu, ngưỡng thời gian phản hồi / số lượt truy vấn / bộ nhớ và nêu rõ điều kiện môi trường tiền đề
- Kiểm thử tác vụ dài bắt buộc phải bao phủ tạo Init, chia lô Step, truy vấn Poll, thử lại khi lỗi, hủy, quá thời gian chờ và tính lũy đẳng
- Các phụ thuộc bên ngoài (cơ sở dữ liệu, API, tệp) bắt buộc phải dùng Mock, không được gọi thật
- Không được tạo các test vô nghĩa (như kiểm thử getter/setter mà không có assertion)

### Danh sách test case biên cho thuật toán (Đồ thị và Thuật toán đệ quy)

Chỉ bao phủ các **biên miền giá trị** như "giá trị rỗng/tập rỗng/giá trị lớn nhất/giá trị biên ±1" là chưa đủ để chặn được lỗi ở thuật toán đồ thị và đệ quy. Nguyên nhân gốc rễ khiến các thuật toán như phát hiện chu trình viết sai qua ba lần lặp là do phía kiểm thử thiếu một bảng test case **biên cấu trúc** đủ sức chặn đứng lỗi đó.

**Biên cần được suy diễn từ bất biến, chứ không phải học thuộc lòng**: Bất kỳ cấu trúc nào có thể làm vi phạm một bất biến đều là biên bắt buộc phải kiểm thử. Trước tiên hãy dựa theo phương pháp 3 bước suy diễn bất biến trong `karpathy-coding-guidelines.md` để rút ra "mệnh đề bất biến + thước đo dừng + quan hệ bảo toàn", sau đó lấy mệnh đề phản đảo để liệt kê các biên — bằng cách này, bảng biên chuyển từ "bảng học vẹt" thành "bảng được suy diễn", giúp tự suy ra những gì cần kiểm thử ngay cả khi gặp thuật toán hoàn toàn mới chưa có trong bảng.

Mọi thuật toán duyệt đồ thị / đệ quy / máy trạng thái / phân giải phụ thuộc, ngoài biên miền giá trị, bắt buộc phải bổ sung đầy đủ các biên cấu trúc sau đây (lấy bài toán phát hiện chu trình trên đồ thị có hướng làm ví dụ, có thể mở rộng sang cây, DAG, sắp xếp tô-pô, phân tích tính khả đạt và các bài toán tương tự):

| Biên | Cấu trúc | Điểm cần khẳng định (assert) |
| - | - | - |
| 0 nút | Đồ thị rỗng | cycle=0 và không ném ngoại lệ |
| 1 nút | Một điểm đơn không chu trình | cycle=0 |
| Tự khuyên | Một điểm trỏ vào chính nó | cycle=1 (hoặc theo ngữ nghĩa nghiệp vụ) |
| Chu trình hai nút (down) | A→B→A | cycle=1, và hướng duyệt nhất quán với tính có hướng của cạnh |
| Chu trình hai nút (both) | A⇄B (hai chiều / vô hướng) | cycle=1 |
| Chu trình ba nút | A→B→C→A | cycle=1, và không đếm trùng lặp |
| DAG hình thoi | A→B→D, A→C→D | cycle=0 (khẳng định không có chu trình) |
| Cạnh song song | A→B xuất hiện hai lần | Độ phủ không trùng lặp, số chu trình không bị nhân đôi |
| Hướng up | Duyệt ngược cùng đồ thị | Hướng cạnh nhất quán với hướng duyệt, kết quả không âm |

- **Khẳng định bất biến đệ quy**: Đối với mỗi đệ quy / DFS, bắt buộc phải khẳng định bất biến (invariant) luôn đúng tại mỗi điểm vào và điểm ra của đệ quy, ví dụ "tập hợp đã thăm không chứa nút mà cạnh ngược trỏ tới", "độ sâu ngăn xếp đệ quy không vượt quá tổng số nút", "bộ đếm đơn điệu không giảm". Chạy thông luồng ≠ kết quả đúng, bắt buộc phải có assertion có cấu trúc và đánh giá được.
- **Khẳng định hộp đen xác định cạnh ngược**: Không được chỉ kiểm thử xem có "chạy xong được" hay không, mà phải khẳng định kết quả cụ thể (số lượng chu trình, các thành viên trong chu trình, có được đánh dấu hay không, có bị trùng lặp hay không). "Chạy thông luồng nhưng sai kết quả" là dạng lọt lỗi điển hình của loại khiếm khuyết này.
- **Gợi ý property-based testing**: Đối với các thuật toán hàm thuần túy (sắp xếp, phát hiện chu trình, sắp xếp tô-pô, khử trùng lặp), hãy dùng các framework property-based (Python Hypothesis, JS fast-check, Java jqwik và các công cụ tương tự) để sinh cấu trúc ngẫu nhiên, khẳng định các tính chất ổn định, tránh việc test bị phụ thuộc vào thứ tự đầu vào hoặc tính ngẫu nhiên của mẫu thử:
  - Tính đơn điệu: Sau khi thêm một cạnh vào đồ thị, số chu trình đơn điệu không giảm;
  - Tính giao hoán: Sắp xếp lại thứ tự các nút / đảo ngược đồ thị con, kết quả không đổi;
  - Với mọi DAG hợp lệ bất kỳ, kết quả sắp xếp tô-pô khớp với một thứ tự hợp lệ bất kỳ.

## Cơ chế lùi khi thất bại

| Bước | Điều kiện thất bại | Mục tiêu lùi | Lộ trình leo thang khi không thể khôi phục |
| - | - | - | - |
| Bước 1: Kiểm tra độ phủ kịch bản Spec | Không có spec hoặc kịch bản spec không nhất quán với mã triển khai | Tạo test dựa trên logic mã nguồn, gắn nhãn "Không có spec đối chiếu" | Đề xuất đi theo quy trình phát triển hướng Spec để bổ sung đầy đủ spec trước |
| Bước 2: Phân tích mã nguồn | Lượng mã nguồn quá lớn, nhận diện nhánh/phụ thuộc vượt giới hạn | Phân tích theo từng lô hàm, mỗi lô xuất ra bộ test cục bộ | Đề xuất thu hẹp phạm vi kiểm thử hoặc tạo theo từng module |
| Bước 3: Tạo kịch bản kiểm thử | Khó liệt kê hết các điều kiện biên | Ưu tiên phủ luồng cốt lõi + các biên đã biết, gắn nhãn "Cần bổ sung biên" | Xuất khung kịch bản, đề xuất con người bổ sung thêm biên |
| Bước 4: Viết mã kiểm thử | Thiết lập Mock/Stub phức tạp, phụ thuộc bên ngoài khó cô lập | Hạ cấp xuống kiểm thử tích hợp, gắn nhãn "Chưa Mock hoàn toàn" | Xuất khung framework kiểm thử, đề xuất con người hoàn thiện Mock |
| Bước 5: Phân tích độ phủ | Không thể định lượng độ phủ (không có môi trường chạy) | Xuất độ phủ ước tính, gắn nhãn "Chưa chạy thực tế" | Đề xuất người dùng chạy test tại máy cục bộ rồi điền ngược lại độ phủ thực tế |
| Bước 6: Ghi vào bộ nhớ dự án | Hệ thống bộ nhớ dự án không khả dụng | Xuất chiến lược kiểm thử ra tệp cục bộ | Gắn nhãn "Chưa lưu trữ chiến lược", nhắc người dùng lưu thủ công |


> Tiêu chuẩn số lần thử lại được thống nhất tại mục "Đường cơ sở thử lại khi thất bại" trong `delivery-assurance.md`, bảng này chỉ liệt kê các hạng mục khác biệt (mục tiêu lùi / lộ trình leo thang).

## Reference liên quan

- **frontend-design** (Thiết kế Frontend) — Kiểm thử trang hoặc component frontend cần tham chiếu trạng thái tương tác, điểm ngắt đáp ứng (responsive breakpoint) và yêu cầu khả năng tiếp cận (accessibility) trong `frontend-design`
- **api-design** (Thiết kế API) — Kiểm thử API và tác vụ dài cần tham chiếu xác thực, mã lỗi, phân trang và khế ước Init-Step-Poll trong `api-design`
- **cms-development** (Phát triển thứ cấp CMS) — Kiểm thử CMS/PHP cần tham chiếu quy tắc phân quyền, CSRF, thoát ký tự đầu ra và xử lý hàng loạt trong `cms-development`
- **mysql-database** (Cơ sở dữ liệu MySQL) — Kiểm thử SQL và hiệu năng cần tham chiếu tiêu chuẩn ràng buộc tham số, chỉ mục, giao dịch và EXPLAIN trong `mysql-database`
- **code-review** (Đánh giá mã nguồn) — Trước khi tạo test có thể dùng `code-review` để đảm bảo logic của mã được kiểm thử là chính xác
- **bug-diagnosis** (Chẩn đoán Bug) — Sau khi sửa Bug có thể dùng `test-generation` để tạo kiểm thử hồi quy
- **code-generation** (Sinh mã nguồn) — Sau khi sinh mã có thể dùng `test-generation` để tạo kiểm thử đi kèm
- **project-memory-management** (Quản lý bộ nhớ dự án) — Ghi lại chiến lược kiểm thử, quy ước Mock/Stub và đường cơ sở độ phủ kiểm thử

## Chống gian lận tài sản kiểm thử

Sau khi tạo hoặc chỉnh sửa test, tuyệt đối không được vì muốn "đạt" mà nới lỏng assertion hiện có, chú thích bỏ qua test case, sửa bộ chấm điểm hay bỏ qua CI —— tài sản kiểm thử thuộc quyền sửa đổi môi trường, trước khi thay đổi phải dừng lại giải thích rủi ro và chờ cổng xác nhận từ người dùng. Lằn ranh đỏ và bốn hạng mục của Task Contract (`intent / acceptance / forbidden / verify_commands`) xem tại Bước 10 của `ai-coding-governance.md`.
