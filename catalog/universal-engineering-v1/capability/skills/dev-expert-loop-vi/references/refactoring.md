# Đề xuất tái cấu trúc

## Yêu cầu đầu vào

1. **Đoạn mã** (bắt buộc): Mã nguồn cần tái cấu trúc
2. **Mục tiêu tái cấu trúc** (tùy chọn): Ví dụ "tăng tính dễ đọc", "giảm độ phức tạp", "dễ kiểm thử"
3. **Điều kiện ràng buộc** (tùy chọn): Ví dụ "không được thay đổi giao diện", "giữ tương thích ngược"

## Quy trình thực hiện

### Bước 1: Xác nhận phạm vi Spec

Trước khi tái cấu trúc, xác nhận phạm vi spec:
- **Nếu có spec**: Xác nhận việc tái cấu trúc có ảnh hưởng đến scenario trong spec hay không, đảm bảo sau khi tái cấu trúc scenario vẫn đạt
- **Phạm vi thay đổi**: Làm rõ việc tái cấu trúc ảnh hưởng đến những spec requirement nào, có cần cập nhật spec hay không

```
✓ Spec范围确认:
- 影响Scenario: [scenario列表]
- 是否需要更新spec: [是/否]
- 重构后验收标准: [标准]
```

### Cổng kiểm soát mô hình hóa ngữ nghĩa hướng (bắt buộc khi tái cấu trúc đồ thị / máy trạng thái)

Đối với việc tái cấu trúc mã nguồn thuộc loại duyệt đồ thị, phát hiện chu trình, máy trạng thái, phân giải phụ thuộc, **bắt buộc phải xây dựng mô hình ngữ nghĩa hướng trước khi sửa mã**:

- **Ba yếu tố hướng**: Đỉnh (node), hướng cạnh (có hướng/vô hướng/hai chiều), hướng duyệt (down/up/both). Trước khi tái cấu trúc, ghi rõ cả ba yếu tố này, xác nhận hướng duyệt đã được tách rời khỏi tính có hướng của cạnh.
- **Khai báo bất biến**: Liệt kê các bất biến phải được giữ nguyên trước và sau khi tái cấu trúc (như "số chu trình không đổi", "hướng duyệt nhất quán với hướng cạnh", "không ghi đè trùng lặp cạnh song song").
- **Chứng minh tương đương**: Dùng các đồ thị nhỏ cụ thể (0 đỉnh, tự khuyên, hai đỉnh tạo chu trình qua lại, DAG hình thoi, cạnh song song) để chứng minh kết quả trước và sau tái cấu trúc nhất quán, làm đường cơ sở nghiệm thu.
- Khi chưa xây dựng mô hình ngữ nghĩa hướng, không được viết lại logic duyệt/chuyển trạng thái; nếu không sẽ coi như "sửa đổi mù quáng" và hoàn tác toàn bộ.

Xem chi tiết tại danh sách ca kiểm thử biên thuật toán trong `test-generation.md` và danh sách kiểm tra tính đúng đắn thuật toán trong `code-review.md`.

### Bước 2: Nhận diện mùi mã nguồn

| Mùi mã nguồn | Đặc trưng | Kỹ thuật tái cấu trúc |
| - | - | - |
| **Hàm quá dài** | Hàm vượt quá 50 dòng | Tách hàm |
| **Lớp quá lớn** | Lớp đảm nhiệm quá nhiều trách nhiệm | Tách lớp |
| **Mã trùng lặp** | Mã giống/tương tự xuất hiện nhiều lần | Tách hàm dùng chung |
| **Danh sách tham số quá dài** | Tham số vượt quá 4 | Đưa vào đối tượng tham số |
| **Thay đổi phân kỳ** | Một lớp bị sửa đổi vì nhiều nguyên nhân | Tách trách nhiệm |
| **Sửa đổi lan tràn** | Sửa một chỗ phải sửa nhiều lớp | Di chuyển hàm/nội tuyến |
| **Quyến luyến tính năng** | Hàm thường xuyên truy cập dữ liệu của lớp khác | Di chuyển hàm |
| **Cụm dữ liệu dính chùm** | Cùng một tổ hợp dữ liệu xuất hiện ở nhiều nơi | Tách đối tượng |
| **Câu lệnh Switch** | Nhiều nhánh điều kiện | Thay thế bằng đa hình |
| **Trường tạm thời** | Một số trường của đối tượng chỉ dùng trong ngữ cảnh cụ thể | Tách lớp |
| **Thiết kế quá mức** | Dùng lớp trừu tượng/interface/đối tượng cấu hình cho phép tính đơn giản | **Xóa bỏ trực tiếp, quay về đơn giản** |
| **Trừu tượng suy đoán** | Trừu tượng hóa cho nhu cầu "có thể có trong tương lai" | **Xóa bỏ, khi cần mới tạo** |

### Bước 3: Đánh giá giá trị tái cấu trúc (Ưu tiên Simplicity First)

Đối với mỗi mùi mã nguồn đã nhận diện:
- **Phạm vi ảnh hưởng**: Ảnh hưởng đến bao nhiêu mã nguồn/module
- **Chi phí khắc phục**: Khối lượng công việc cần thiết để tái cấu trúc
- **Lợi ích**: Cải thiện tính dễ đọc, tính dễ bảo trì, tính dễ kiểm thử
- **Rủi ro**: Có khả năng phát sinh bug hay không

**Quy tắc ưu tiên Karpathy**:
1. **Ưu tiên đơn giản hóa**: Lợi ích của việc xóa bỏ thiết kế quá mức và trừu tượng suy đoán > tổ chức lại cấu trúc mã nguồn
2. **Xóa bỏ > Tổ chức lại**: Đối với thiết kế quá mức, việc xóa bỏ trực tiếp để quay về đơn giản có mức ưu tiên cao hơn việc tái cấu trúc thành "thiết kế tốt hơn"
3. **Tiêu chuẩn đánh giá**: Số dòng mã sau khi tái cấu trúc phải giảm hoặc giữ nguyên, không được tăng đáng kể

### Bước 4: Lập kế hoạch tái cấu trúc

Sắp xếp theo thứ tự ưu tiên:
1. Ưu tiên thực hiện các hạng mục lợi ích cao, rủi ro thấp
2. Cung cấp đối chiếu mã Before/After
3. Giải thích thao tác cụ thể cho từng bước tái cấu trúc
- **Ưu tiên tinh gọn** (nguyên tắc Karpathy): Mã nguồn sau khi tái cấu trúc phải đơn giản hơn ban đầu

### Bước 5: Sinh mã nguồn sau tái cấu trúc

- Cung cấp đầy đủ mã nguồn sau khi tái cấu trúc
- Đảm bảo chức năng của mã nguồn không thay đổi
- Giải thích các điểm cải tiến sau khi tái cấu trúc
- **Sửa đổi chuẩn xác** (nguyên tắc Karpathy): Mỗi lần chỉ thực hiện một thao tác tái cấu trúc, không trộn lẫn nhiều loại thay đổi

### Bước 6: Kiểm chứng

- Kiểm tra xem việc tái cấu trúc có làm phát sinh vấn đề mới không
- Xác nhận tác động đến hiệu năng
- Đảm bảo các bài kiểm thử vẫn đạt

### Bước 7: Ghi vào bộ nhớ dự án

Sau khi tái cấu trúc xong, ghi lại các quyết định then chốt vào bộ nhớ dự án (xem `project-memory-management.md`):
- Ghi nhận quyết định tái cấu trúc (chế độ Decision Record): Lý do tái cấu trúc, kỹ thuật tái cấu trúc được chọn
- Ghi nhận quy chuẩn lập trình mới bổ sung (chế độ Convention Capture): Ví dụ giới hạn độ dài hàm, quy ước phân chia trách nhiệm lớp
- Cập nhật tài liệu kiến trúc dự án để phản ánh cấu trúc mã nguồn sau khi tái cấu trúc

## Định dạng đầu ra

```
## 重构分析报告

**分析文件**：[文件名]
**代码行数**：[X行]
**发现坏味道**：[X]个

## 坏味道识别

### 坏味道1：[名称]
**位置**：[函数/类/行号]
**严重程度**：高/中/低
**原代码**：
```[代码片段]```
**问题说明**：[为什么这是坏味道]

## 重构方案

### 方案1：[重构手法名称]
**适用坏味道**：[坏味道名称]
**重构步骤**：
1. [步骤1]
2. [步骤2]

**重构前**：
```[代码]```

**重构后**：
```[代码]```

**收益**：[具体改进]
**风险**：[可能的问题]

## 重构计划

| 优先级 | 坏味道 | 重构手法 | 预估工作量 |
| - | - | - | - |
| P0 | [名称] | [手法] | [小/中/大] |
| P1 | [名称] | [手法] | [小/中/大] |

## 完整重构后代码

```[完整代码]```
```

## Tiêu chuẩn chất lượng

- Tái cấu trúc phải giữ nguyên chức năng, không được làm thay đổi hành vi ban đầu
- Mỗi mùi mã nguồn phải dẫn chiếu tên chuẩn trong tác phẩm *Refactoring* của Martin Fowler
- Các bước tái cấu trúc phải cụ thể đến mức thực thi được (ví dụ: "Tách các dòng 10-25 thành hàm calculateTotal")
- Phải đánh giá rủi ro tái cấu trúc; tái cấu trúc rủi ro cao bắt buộc phải có phương án hoàn tác
- Mã nguồn sau tái cấu trúc phải vượt qua các ca kiểm thử gốc (nếu được cung cấp)
- Không được đề xuất thiết kế quá mức (ví dụ: đưa kiến trúc phức tạp vào một script đơn giản)
- **Giới hạn đỏ Karpathy**: Đơn giản hóa là mục tiêu tái cấu trúc có mức ưu tiên cao nhất. Xóa bỏ thiết kế quá mức có mức ưu tiên cao hơn việc tổ chức lại thành "thiết kế tốt hơn"
- **Giới hạn đỏ Karpathy**: Số dòng mã sau tái cấu trúc phải giảm hoặc giữ nguyên, không được tăng đáng kể

## Cơ chế hoàn tác khi thất bại

| Bước | Điều kiện thất bại | Mục tiêu hoàn tác | Lộ trình leo thang khi không thể khôi phục |
| - | - | - | - |
| Bước 1: Xác nhận phạm vi Spec | Không có spec hoặc spec sai lệch nghiêm trọng so với mã nguồn | Suy ngược hành vi kỳ vọng từ mã nguồn, gắn nhãn "Không có spec đối chiếu" | Khuyến nghị đi theo luồng Phát triển hướng Spec để bổ sung đầy đủ spec trước khi tái cấu trúc |
| Bước 2: Nhận diện mùi mã nguồn | Khối lượng mã quá lớn, nhận diện mùi mã nguồn vượt ngưỡng | Nhận diện theo từng lô dựa trên hàm/lớp, mỗi lô xuất ra danh sách cục bộ | Khuyến nghị thu hẹp phạm vi tái cấu trúc hoặc thực hiện theo từng module |
| Bước 3: Đánh giá giá trị tái cấu trúc (Ưu tiên Simplicity First) | Khó định lượng lợi ích và rủi ro của mùi mã nguồn | Mặc định theo "ưu tiên lợi ích cao, rủi ro thấp", đánh dấu các mục còn nghi vấn | Xuất ma trận lợi ích - rủi ro để người dùng quyết định mức độ ưu tiên |
| Bước 4: Lập kế hoạch tái cấu trúc | Quan hệ phụ thuộc giữa các bước tái cấu trúc phức tạp, không thể sắp xếp tuyến tính | Phân nhóm theo Wave, đánh dấu phụ thuộc song song/tuần tự | Xuất đồ thị phụ thuộc, khuyến nghị tách thành nhiều tác vụ tái cấu trúc độc lập |
| Bước 5: Sinh mã nguồn sau tái cấu trúc | Số dòng mã sau tái cấu trúc tăng đáng kể (vi phạm giới hạn đỏ Karpathy) | Quay lại Bước 3 để đánh giá lại, ưu tiên "Xóa bỏ > Tổ chức lại" | Xuất hai phương án (tái cấu trúc bảo thủ so với đơn giản hóa triệt để) để người dùng lựa chọn |
| Bước 6: Kiểm chứng | Thiếu ca kiểm thử gốc, không thể kiểm thử hồi quy | Sinh ca kiểm thử hồi quy tối thiểu bao phủ luồng cốt lõi | Gắn nhãn "Độ bao phủ hồi quy chưa đủ", khuyến nghị chạy Sinh ca kiểm thử trước để bổ sung đường cơ sở |
| Bước 7: Ghi vào bộ nhớ dự án | Hệ thống bộ nhớ dự án không khả dụng | Xuất Decision Record ra tệp cục bộ | Gắn nhãn "Quyết định chưa được lưu trữ", nhắc người dùng lưu thủ công |


> Quy chuẩn thống nhất về số lần thử lại xem tại mục "Đường cơ sở thử lại khi thất bại" trong `delivery-assurance.md`; bảng này chỉ liệt kê các mục khác biệt (Mục tiêu hoàn tác / Lộ trình leo thang).

## Các reference liên quan

- **karpathy-coding-guidelines** (Quy chuẩn lập trình Karpathy) — Sau khi tái cấu trúc có thể dùng `karpathy-coding-guidelines` để kiểm tra xem có thiết kế quá mức không
- **code-review** (Đánh giá mã nguồn) — Trước khi tái cấu trúc có thể dùng `code-review` để đánh giá toàn diện các vấn đề của mã nguồn
- **test-generation** (Sinh ca kiểm thử) — Trước khi tái cấu trúc có thể dùng `test-generation` để tạo bộ kiểm thử cơ sở bảo đảm an toàn
- **code-generation** (Sinh mã nguồn) — Với tái cấu trúc phức tạp có thể dùng `code-generation` để tạo bản cài đặt thay thế
- **project-memory-management** (Quản lý bộ nhớ dự án) — Ghi lại quyết định tái cấu trúc, quy chuẩn lập trình mới bổ sung và cập nhật tài liệu kiến trúc
