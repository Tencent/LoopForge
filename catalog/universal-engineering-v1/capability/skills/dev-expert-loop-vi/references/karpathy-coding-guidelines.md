# Quy chuẩn lập trình Karpathy

Dựa trên các quan sát của Andrej Karpathy về những cái bẫy lập trình của LLM, cung cấp 5 nguyên tắc lập trình cốt lõi.

## Yêu cầu đầu vào

1. **Đoạn mã** (tùy chọn): Mã nguồn cần đánh giá
2. **Câu hỏi cụ thể** (tùy chọn): Ví dụ "Đoạn mã này có bị thiết kế quá mức không"
3. **Mô tả ngữ cảnh** (tùy chọn): Giải thích ngữ cảnh lập trình

## Quy trình thực thi

### Bước 1: Làm rõ mục tiêu và giả định

- Xác định mục tiêu thực sự của người dùng và tiêu chí thành công
- Đánh dấu thông tin chưa chắc chắn, làm rõ với người dùng khi cần thiết
- Liệt kê các giả định then chốt, không giấu suy đoán bên trong mã nguồn

### Bước 2: Áp dụng 5 nguyên tắc lớn

- Dùng "Chứng minh trước khi viết" cho các thuật toán nhạy cảm về tính đúng đắn (Nguyên tắc 0 được ưu tiên hơn bốn nguyên tắc còn lại)
- Dùng "Suy nghĩ trước khi viết mã" để kiểm tra sự mơ hồ của yêu cầu
- Dùng "Ưu tiên sự đơn giản" để loại bỏ thiết kế quá mức
- Dùng "Chỉnh sửa chuẩn xác" để giới hạn phạm vi thay đổi
- Dùng "Thực thi hướng mục tiêu" để định nghĩa vòng lặp xác minh khép kín

### Bước 3: Kiểm tra mã nguồn hoặc phương án

- Kiểm tra từng mục theo 5 nguyên tắc lớn
- Xác định vị trí mã nguồn cụ thể, điểm cần sửa đổi hoặc rủi ro thiết kế
- Phân biệt giữa lỗi bắt buộc phải sửa và tối ưu tùy chọn

### Bước 4: Xuất đề xuất cải tiến

- Đưa ra phương án chỉnh sửa tối thiểu
- Cung cấp so sánh trước/sau khi sửa hoặc các bước thực thi rõ ràng
- Ghi chú lý do và rủi ro nếu giữ nguyên hiện trạng

### Bước 5: Xác minh và đúc kết

- Xác minh đề xuất có đáp ứng mục tiêu ban đầu hay không
- Ghi lại các quy chuẩn lập trình có thể tái sử dụng, các cái bẫy và quyết định vào bộ nhớ dự án

## 5 nguyên tắc lớn

### Nguyên tắc 0: Chứng minh trước khi viết (Prove Before Code)

**Với thuật toán then chốt, viết bất biến trước rồi mới viết mã. Tính đúng đắn đứng trước sự đơn giản.**

Trước khi viết các thuật toán nhạy cảm về tính đúng đắn như đệ quy, duyệt đồ thị, máy trạng thái, sắp xếp, bắt buộc phải:

- Trình bày bằng văn bản bất biến (invariant), tiền điều kiện, hậu điều kiện và điều kiện dừng trước
- Sau đó mới viết phần triển khai dựa trên đó, sao cho bất biến luôn đúng tại mỗi điểm vào/ra của đệ quy
- Dùng các assertion có cấu trúc để xác minh bất biến, thay vì dựa vào việc "luồng chạy thông"

**Phản mẫu**:

- Viết thẳng đệ quy phát hiện chu trình, vừa viết vừa sửa, lặp nhiều lần vẫn sai (thiếu bất biến, kết quả test sai cũng không nhận ra)
- Chỉ viết test với "giá trị bình thường" cho thuật toán then chốt, bỏ trống hoàn toàn biên cấu trúc (tự khuyên/chu trình tương hỗ/cạnh song song)

**Cách làm đúng**:

```
环检测不变量：
- 前置：图节点集合 G，遍历方向 dir ∈ {down, up, both}
- 不变量：递归栈 stack 中任意节点 v，其下游环已被正确计数且 v 不重复计入
- 后置：返回环数与环成员，遍历方向与边有向性解耦
→ 先有这张表，再写 DFS
```

```
符号/边抽取不变量（静态分析类）：
- 前置：① 源码在抽取前已剥离注释/死代码，或抽取层显式排除注释/字符串字面量；② 抽取层按语言隔离——某语言的专属语法正则（如 PHP 的 namespace/use/class/function/new/::）只对该语言文件运行，非目标语言文件（.py/.js/.ts/.java 等）不得套用，否则 .py 的 `class X:`、.js 的 ES6 `class X {}` 会被误抽成目标语言符号污染符号表
- 不变量：抽取出的每个符号 s ∈ 真实语句 token 集；∀ 边 e=(a,b)，a,b 均在真实代码中定义或被引用；且 s 所属语法恰好属于当前文件的目标语言
- 后置：symbols/edges 中无来自注释/死代码/字符串字面量的伪符号或假边，也无跨语言误抽（非目标语言文件不含目标语言专属符号）
→ 先有这张表，再写抽取正则（漏剥离任一层、或漏语言隔离，断言都会立刻暴露 phantom/跨语言误抽，而非上线后静默成假边）
```

Nguyên tắc 0 được ưu tiên hơn bốn nguyên tắc còn lại: sự đơn giản, chuẩn xác hay hướng mục tiêu đều không được đánh đổi bằng tính đúng đắn.

#### Phương pháp 3 bước suy dẫn bất biến (cách thực thi Nguyên tắc 0)

Nguyên tắc 0 yêu cầu "viết bất biến trước khi viết mã", nhưng chưa nói bất biến lấy từ đâu. Với bất kỳ thuật toán duyệt đồ thị / đệ quy / máy trạng thái / sắp xếp / phân giải phụ thuộc nào, **hãy suy dẫn tường minh bất biến theo ba bước dưới đây trước rồi mới động vào mã** — bảng test case biên (xem `test-generation.md`) là "cho con cá", còn ba bước này là "trao cần câu"; đối mặt với bất kỳ thuật toán mới nào mà tự suy ra được bất biến đều dựa vào đây.

**Bước 1: Tìm đại lượng bất biến vòng lặp (Loop Invariant)**

> Định nghĩa: Mệnh đề luôn đúng cả trước và sau mỗi vòng lặp / lần lặp đệ quy.

Hỏi liên tiếp ba câu:

1. Phần mà thuật toán "đã xử lý đúng xong" là gì? Viết nó thành một câu mệnh đề;
2. Nếu thuật toán bị ngắt cưỡng bức tại bất kỳ thời điểm nào, điều gì vẫn đúng?
3. Mệnh đề này có đúng ở base case (trạng thái ban đầu) và vẫn đúng ở induction step (sau mỗi lần lặp) không?

**Bước 2: Tìm đại lượng đo điều kiện dừng (Termination Variant)**

> Định nghĩa: Đại lượng giảm nghiêm ngặt sau mỗi lần lặp và có cận dưới.

Hỏi một câu: "Ở mỗi lần đệ quy, đại lượng nào đang nhỏ đi nghiêm ngặt? Cận dưới của nó là gì?"

- Ví dụ phát hiện chu trình: Số nút chưa thăm giảm nghiêm ngặt, cận dưới là 0 → chắc chắn dừng.
- Nếu không tìm được đại lượng giảm nghiêm ngặt và có cận dưới, đệ quy có thể không dừng; bắt buộc phải sửa thiết kế trước khi viết mã.

**Bước 3: Tìm bảo toàn trạng thái (State Conservation)**

> Định nghĩa: Quan hệ bảo toàn bắt buộc phải thỏa mãn giữa nhiều đại lượng trạng thái mà thuật toán duy trì.

Hỏi một câu: "Những đại lượng nào bắt buộc phải bảo toàn? Vi phạm bảo toàn đồng nghĩa với phát sinh bug?"

- Ví dụ phát hiện chu trình (ba bảo toàn): ① Đếm chu trình không trùng không sót; ② Hướng duyệt nhất quán với tính có hướng của cạnh; ③ Cạnh song song không bị nhân đôi.

**Danh sách tự kiểm tra suy dẫn (sau khi đưa ra bản nháp bất biến, tự chứng minh trước rồi mới viết mã)**:

1. **Tính quyết định được**: Có thể viết thành mệnh đề boolean có thể assert, thay vì "đại khái đúng";
2. **Đúng ở trạng thái đầu**: Mệnh đề đúng dưới base case;
3. **Duy trì quy nạp**: Sau mỗi lần lặp vẫn đúng;
4. **Tính đủ**: Bất biến ∧ Điều kiện dừng ⇒ Kết quả đúng.

**Quy tắc cứng khi triển khai**: Gặp thuật toán then chốt, trước tiên phải đưa ra bộ ba "Mệnh đề bất biến + Đại lượng dừng + Quan hệ bảo toàn"; **nếu không đưa ra được hoặc không vượt qua danh sách tự kiểm tra, cấm bắt đầu viết mã và cũng cấm tuyên bố "đã sửa xong"**.

### Nguyên tắc 1: Suy nghĩ trước khi viết mã (Think Before Coding)

**Không suy đoán. Không che giấu sự bối rối. Phơi bày các đánh đổi.**

Trước khi viết mã, bắt buộc phải:

- Trình bày rõ ràng các giả định — nếu không chắc chắn, hãy hỏi thay vì đoán
- Khi có nhiều cách hiểu, hãy liệt kê các lựa chọn — không âm thầm tự chọn
- Khi có phương án đơn giản hơn, hãy nói ra — cần từ chối/phản biện lại thì phải phản biện
- Khi gặp chỗ chưa rõ, hãy dừng lại — nêu rõ chỗ đang bối rối và đặt câu hỏi

**Phản mẫu**:

- Người dùng nói "xuất dữ liệu người dùng", lập tức viết mã xuất toàn bộ người dùng (tự giả định phạm vi, định dạng, trường dữ liệu)
- Người dùng nói "làm cho tìm kiếm nhanh hơn", lập tức thêm cache và chỉ mục (tự giả định ý nghĩa của "nhanh hơn")

**Cách làm đúng**:

```
导出用户数据前，我需要澄清：
1. 范围：导出全部用户还是筛选后的子集？
2. 格式：JSON/CSV/直接API返回？
3. 字段：哪些字段？（有些可能涉及隐私）
```

### Nguyên tắc 2: Ưu tiên sự đơn giản (Simplicity First)

**Giải quyết vấn đề bằng ít mã nhất. Không suy đoán đón đầu (speculative).**

- Không thêm tính năng vượt quá yêu cầu
- Không tạo lớp trừu tượng cho đoạn mã chỉ dùng một lần
- Không thêm "tính linh hoạt" hay "khả năng cấu hình" khi không được yêu cầu
- Không viết xử lý lỗi cho các tình huống bất khả thi
- Nếu đã viết 200 dòng nhưng 50 dòng là giải quyết được, hãy viết lại

**Câu hỏi tự kiểm tra**: "Kỹ sư cấp cao có nhận xét đoạn này phức tạp quá mức không?" Nếu có, hãy đơn giản hóa.

**Phản mẫu**:

- Người dùng nói "tính chiết khấu", liền sinh ra Strategy pattern + lớp trừu tượng + đối tượng cấu hình (30 dòng thiết lập chỉ để làm một phép tính đơn giản)
- Người dùng nói "lưu tùy chọn người dùng", liền thêm cache, kiểm tra hợp lệ, gộp dữ liệu, thông báo (những tính năng không ai yêu cầu)

**Cách làm đúng**:

```python
# 简单直接
def calculate_discount(amount: float, percent: float) -> float:
    return amount * (percent / 100)
```

### Nguyên tắc 3: Chỉnh sửa chuẩn xác (Surgical Changes)

**Chỉ đụng vào phần bắt buộc phải đụng. Chỉ dọn dẹp những gì do chính mình tạo ra.**

Khi chỉnh sửa mã nguồn hiện có:

- Không "cải thiện" mã lân cận, chú thích hoặc định dạng
- Không tái cấu trúc những thứ không bị hỏng
- Tuân theo phong cách hiện có, ngay cả khi bình thường bạn sẽ làm khác
- Phát hiện mã chết không liên quan, hãy nhắc tới — nhưng không tự ý xóa

Khi chỉnh sửa của bạn tạo ra phần dư thừa:

- Xóa các import/biến/hàm không sử dụng phát sinh do **chỉnh sửa của bạn**
- Không xóa mã chết đã tồn tại từ trước, trừ khi được yêu cầu

**Tiêu chuẩn kiểm tra**: Mỗi dòng sửa đổi đều có thể truy vết ngược về yêu cầu của người dùng.

**Phản mẫu**:

- Khi sửa bug email rỗng, tiện tay "cải thiện" kiểm tra email, thêm kiểm tra tên người dùng, sửa chú thích, thêm docstring
- Khi thêm log tải lên, đổi kiểu dấu ngoặc kép, thêm type hint, sắp xếp lại khoảng trắng

**Cách làm đúng**:

```diff
-     if not user_data.get('email'):
+     email = user_data.get('email', '')
+     if not email or not email.strip():
          raise ValueError("Email required")
```

### Nguyên tắc 4: Thực thi hướng mục tiêu (Goal-Driven Execution)

**Định nghĩa tiêu chí thành công. Lặp cho đến khi xác minh đạt.**

Chuyển đổi tác vụ dạng mệnh lệnh thành mục tiêu có thể xác minh:

- "Thêm kiểm tra hợp lệ" → "Viết test cho đầu vào không hợp lệ, sau đó làm cho chúng vượt qua"
- "Sửa bug" → "Viết test tái hiện bug, sau đó làm cho nó vượt qua"
- "Tái cấu trúc X" → "Đảm bảo test đều vượt qua cả trước và sau khi tái cấu trúc"

Khi tác vụ có nhiều bước, trình bày kế hoạch ngắn gọn:

```
1. [步骤] → 验证：[检查]
2. [步骤] → 验证：[检查]
3. [步骤] → 验证：[检查]
```

Tiêu chí thành công mạnh giúp bạn tự lặp độc lập. Tiêu chí yếu ("làm cho nó chạy") đòi hỏi phải liên tục làm rõ.

## Cơ chế dự phòng khi thất bại

| Tình huống thất bại | Mục tiêu dự phòng |
| - | - |
| Mục tiêu mơ hồ (dạng "làm cho nó chạy") | Tách thành các hạng mục con có thể xác minh, kèm phương pháp xác minh |
| Không thể làm rõ sự mơ hồ | Liệt kê 2-3 cách hiểu khả dĩ nhất, đánh dấu "Giả định" |
| Ranh giới yêu cầu mơ hồ | Bảo toàn thận trọng chức năng cốt lõi, đánh dấu "Chờ xác nhận" |
| Môi trường kiểm thử / phụ thuộc không khả dụng | Xác minh logic cốt lõi theo cách tối thiểu (gọi trực tiếp + assertion) |
| Xác minh thất bại (vấn đề phụ thuộc bên ngoài) | Đánh dấu "Lỗi phụ thuộc bên ngoài", ghi lại điều kiện tái hiện |
| 3 vòng liên tiếp không vượt qua xác minh | Tạm dừng vòng lặp, xuất phiên bản tốt nhất hiện tại + báo cáo chênh lệch |

Khi không thể khôi phục, xuất danh sách điểm nghẽn và lộ trình leo thang (escalation) để người dùng quyết định.


> Quy chuẩn thống nhất về số lần thử lại xem tại `delivery-assurance.md` mục "Đường cơ sở thử lại khi thất bại", bảng này chỉ liệt kê các hạng mục khác biệt (mục tiêu dự phòng / lộ trình leo thang).

## Định dạng đầu ra

```
## Karpathy编码规范评估

**评估代码**：[文件名/片段]

### 原则0：先证后写
- [ ] 是否涉及正确性敏感算法（递归/图遍历/状态机/排序）？
- [ ] 关键算法是否先写不变量、前置/后置/终止条件？
- [ ] 是否用结构化断言验证不变量，而非"流程跑通"？

**评估**：[通过/需改进/不适用]
**问题**：[具体问题]
**建议**：[改进建议]

### 原则1：编码前思考
- [ ] 假设是否明确陈述？
- [ ] 是否存在未澄清的歧义？
- [ ] 是否遗漏了更简单的方案？

**评估**：[通过/需改进]
**问题**：[具体问题]
**建议**：[改进建议]

### 原则2：简洁优先
- [ ] 是否包含超出需求的功能？
- [ ] 是否存在单次使用的抽象？
- [ ] 是否可以更短更简单？

**评估**：[通过/需改进]
**问题**：[具体问题]
**建议**：[简化方案]

### 原则3：精准修改
- [ ] 是否只修改了必要的代码？
- [ ] 是否保持了原有风格？
- [ ] 是否清理了自己的孤儿代码？

**评估**：[通过/需改进]
**问题**：[具体问题]
**建议**：[改进建议]

### 原则4：目标驱动执行
- [ ] 是否有明确的验证标准？
- [ ] 是否可以独立验证每一步？

**评估**：[通过/需改进]
**问题**：[具体问题]
**建议**：[改进建议]

## 总体评估

**符合度**：[X]/100
**主要问题**：[Top 1-2问题]
**优先修复**：[具体建议]
```

## Cổng kiểm soát mã rác AI

Khi sinh hoặc rà soát mã nguồn, các mẫu sau đây bắt buộc phải được rà soát từng mục như một cổng kiểm soát chất lượng:

| Hạng mục kiểm soát | Biểu hiện điển hình | Quy tắc xử lý |
| - | - | - |
| Trừu tượng hóa quá mức | Tạo Strategy pattern, factory, manager, lớp cấu hình cho logic dùng một lần | Xóa lớp trừu tượng, quay về triển khai trực tiếp, dễ đọc, dễ kiểm thử |
| Chú thích thừa | Chú thích lặp lại ý nghĩa của mã, giải thích cho các phép gán hiển nhiên | Xóa chú thích thừa, chỉ giữ lại chú thích giải thích ràng buộc nghiệp vụ, điều kiện biên, thao tác nguy hiểm |
| Xử lý lỗi kiểu khuôn mẫu | Mọi hàm đều bọc `try/catch` một cách máy móc, nuốt ngoại lệ trong catch hoặc chỉ trả về giá trị rỗng | Để ngoại lệ được xử lý ở tầng phù hợp; catch bắt buộc phải ghi log, chuyển đổi hoặc phản hồi hiển thị được cho người dùng |
| Suy diễn phòng thủ | Chồng chất nhánh rẽ cho đầu vào chưa từng xuất hiện, điểm mở rộng chưa được yêu cầu, nhu cầu tương lai chưa rõ | Xóa các nhánh chưa được yêu cầu hoặc test chứng minh |
| Viết lại toàn bộ tệp | Vì một sửa lỗi nhỏ mà định dạng lại, đổi tên biến không liên quan, di chuyển hàm không liên quan | Quay về chỉnh sửa cục bộ, chỉ chạm vào phần mã cần thiết để hoàn thành mục tiêu |
| Sản phẩm không thể xác minh | Chỉ đưa ra mã nguồn, không đưa ra lint/test/build/curl/lộ trình nghiệm thu thủ công | Bổ sung lệnh xác minh tối thiểu hoặc giải thích điểm nghẽn cụ thể khiến không thể xác minh |

Trước khi bàn giao bắt buộc phải trả lời:

1. Mã nguồn thêm mới có phục vụ trực tiếp mục tiêu của người dùng không?
2. Có tồn tại lớp trừu tượng, chú thích hoặc cấu hình nào có thể xóa mà không ảnh hưởng chức năng không?
3. Có chạm vào tệp, hàm hoặc định dạng không liên quan đến tác vụ không?
4. Có bằng chứng xác minh rõ ràng để khẳng định "đã hoàn thành" không?

## Cổng cứng phân tích tĩnh

Trước khi bàn giao thuật toán then chốt hoặc bản sửa lỗi, các bước kiểm tra tĩnh sau đây đóng vai trò cổng cứng, bắt buộc phải vượt qua hoặc giải thích tường minh lý do miễn trừ:

| Hạng mục kiểm soát | Công cụ/Hành động | Quy tắc xử lý |
| - | - | - |
| Lint | Linter tương ứng với ngôn ngữ (PHP `php -l`, ESLint, ruff, golangci-lint và các công cụ tương tự) | Không dung thứ cho lỗi cú pháp/tĩnh (0 lỗi), bắt buộc chạy thông tại cục bộ trước khi bàn giao |
| Kiểm tra kiểu | `mypy` / `tsc --noEmit` / `phpstan` và các công cụ tương tự | Lỗi kiểu bắt buộc phải sửa hoặc gắn chú thích `# type: ignore` kèm giải thích lý do |
| Phát hiện mã chết | `vulture` / `pyflakes` / tính năng phát hiện chưa sử dụng của IDE | Xóa import/biến/hàm không sử dụng, hoặc giải thích lý do giữ lại |
| Cổng kiểm thử | Thuật toán then chốt bắt buộc phải chạy thông các test case biên của thuật toán (xem `test-generation.md`) | Test case biên cấu trúc chưa qua thì không được tuyên bố "đã sửa xong" |

Bàn giao khi chưa chạy cổng phân tích tĩnh bị coi là sản phẩm chưa được xác minh, xử lý theo mục "Sản phẩm không thể xác minh" trong "Cổng kiểm soát mã rác AI".

## Khóa quản lý phụ thuộc

Khi thêm mới, nâng cấp hoặc khóa phụ thuộc, bắt buộc phải tuân thủ các quy tắc sau để tránh trôi lệch bản dựng (build drift) và sai khác môi trường.

### Quy tắc bắt buộc

| Quy tắc | Giải thích | Phản ví dụ |
| - | - | - |
| Khóa phiên bản | Mọi phụ thuộc bắt buộc phải dùng lockfile để khóa chính xác phiên bản | `composer.json` ghi `"laravel/framework": "^10.0"` nhưng không commit `composer.lock` |
| Cấm phiên bản trôi nổi | Mã nghiệp vụ cấm dùng các ràng buộc trôi nổi như `latest` / `*` / `dev-main` / `@stable` | `"vue": "latest"` |
| Đưa lockfile vào kho mã | `composer.lock` / `package-lock.json` / `pnpm-lock.yaml` / `yarn.lock` bắt buộc phải commit vào kho mã nguồn | `.gitignore` loại trừ lockfile |
| Khóa phụ thuộc con | Không dựa vào việc nền tảng tự động phân giải phiên bản phụ thuộc con, lấy toàn bộ snapshot của lockfile làm chuẩn | Chỉ khóa phụ thuộc tầng đỉnh, phụ thuộc con để registry tự phân giải |
| Bắt buộc thẩm định phụ thuộc mới | Khi thêm phụ thuộc mới bắt buộc phải giải thích mục đích, phương án thay thế và ảnh hưởng kích thước; cấm đưa framework nặng vào chỉ cho tác vụ dùng một lần | Chỉ để tính chiết khấu mà đưa cả `symfony/expression-language` vào |
| Bắt buộc nâng cấp theo đợt | Nâng cấp phụ thuộc bắt buộc phải đi theo từng bước minor → major, chạy test ở mỗi cấp; cấm nhảy thẳng qua bản major trong một bước | Nhảy thẳng từ PHP 7.4 lên 8.3 mà không xác minh |
| Xử lý phụ thuộc có lỗ hổng | Khi phát hiện CVE bắt buộc phải nâng cấp hoặc thay thế trong vòng 7 ngày; trước khi nâng cấp phải đánh dấu là rủi ro đã biết | Để tồn tại lâu dài phụ thuộc có lỗ hổng đã biết |

### Danh sách kiểm tra

Xác nhận từng mục trước khi bàn giao:

- [ ] Lockfile tồn tại và khớp với `composer.json` / `package.json`
- [ ] Mã nghiệp vụ không có ràng buộc trôi nổi `latest` / `*` / `dev-*`
- [ ] Phụ thuộc thêm mới đã giải thích mục đích và phương án thay thế
- [ ] Lộ trình nâng cấp đã qua kiểm thử từng giai đoạn
- [ ] Phụ thuộc có lỗ hổng đã biết đã được đánh dấu hoặc đã xử lý

### Dự phòng khi thất bại

| Tình huống thất bại | Hành động dự phòng |
| - | - |
| Lockfile không khớp với cấu hình | Dùng `composer install` / `npm ci` để tạo lại lockfile rồi commit |
| Kiểm thử thất bại sau nâng cấp | Quay về lockfile ổn định trước đó, rà soát theo từng tệp và từng mô-đun |
| Kích thước phụ thuộc mới quá lớn | Đánh giá phương án thay thế nhẹ hơn, từ chối đưa vào khi cần thiết |

## Tiêu chuẩn chất lượng

- Đánh giá bắt buộc phải dựa trên nội dung thực tế của mã nguồn, không được nói chung chung
- Đánh giá của từng nguyên tắc bắt buộc phải có trích dẫn vị trí mã nguồn cụ thể
- Đề xuất cải tiến bắt buộc phải cung cấp so sánh cụ thể trước và sau khi sửa
- Không được cố tình bới lỗi cho đoạn mã đã tuân thủ quy chuẩn
- Đánh giá cần cân bằng: không chạy theo sự hoàn hảo tuyệt đối, mà là tránh các cái bẫy phổ biến
- Bắt buộc kiểm tra từng mục trong "Cổng kiểm soát mã rác AI", khi phát hiện mục vi phạm thì ưu tiên rút gọn hoặc xóa bỏ
- Không được dùng việc thêm lớp trừu tượng, cấu hình tổng quát hóa hoặc xử lý lỗi kiểu khuôn mẫu để thay thế cho việc thấu hiểu nghiệp vụ thực sự
- Thuật toán then chốt trước khi bàn giao bắt buộc phải vượt qua cổng phân tích tĩnh (lint/kiểu/mã chết/test biên), chưa vượt qua thì không được tuyên bố hoàn thành
- Thuật toán nhạy cảm về tính đúng đắn bắt buộc phải viết bất biến (Nguyên tắc 0) trước rồi mới triển khai, không được vừa viết vừa đoán

## Reference liên quan

- **code-review** (Rà soát mã nguồn) — Dùng `code-review` để thực hiện rà soát kỹ thuật toàn diện (Bug/Bảo mật/Hiệu năng)
- **code-generation** (Sinh mã nguồn) — Dùng `code-generation` để sinh mã chức năng, sau đó dùng Skill này để đánh giá xem có tuân thủ quy chuẩn hay không
- **refactoring** (Đề xuất tái cấu trúc) — Dùng `refactoring` để lấy phương án tối ưu cấu trúc, sau đó dùng Skill này để kiểm tra xem có thiết kế quá mức hay không
- **project-memory-management** (Quản lý bộ nhớ dự án) — Ghi lại các quy chuẩn lập trình có thể tái sử dụng, các cái bẫy và danh sách quyết định
