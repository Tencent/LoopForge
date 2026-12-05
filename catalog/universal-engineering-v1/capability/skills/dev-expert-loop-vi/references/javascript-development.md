# JavaScript (javascript-development)

> Tệp này là tài liệu tham khảo bổ sung chuyên biệt về framework JS/Node.js cho `dev-expert`, không tính là một kỹ năng con độc lập và cũng không cung cấp điểm gọi tường minh bằng `@`. Khi phát hiện các tín hiệu như JavaScript, Node.js, ES6+, phong cách mã nguồn, kiểm tra mã nguồn hoặc JS nội tuyến trong PHP, hãy nạp phối hợp theo nhu cầu cùng với `code-generation`, `api-design`, `bug-diagnosis`, `code-review`, `software-project`.

## Phạm vi áp dụng

- Áp dụng: JS hiện đại phía trình duyệt (ES2017+), phát triển phía máy chủ Node.js, quy chuẩn phong cách mã nguồn JS, kiểm tra và sửa lỗi cú pháp mã nguồn Node.js, kiểm định bắt buộc JS nội tuyến trong tệp PHP.
- Không áp dụng: Dự án TypeScript (hệ thống kiểu do trình biên dịch TS xử lý, JSDoc chỉ đóng vai trò bổ sung), framework frontend không dùng runtime JS (phần native của Flutter/React Native), lựa chọn polyfill tương thích API trình duyệt, giảng dạy mẫu thiết kế GoF, tạo tài liệu JSDoc.
- Môi trường chạy: Node.js >= 15.0.0 (khuyến nghị 18+), ưu tiên ES Module hơn CommonJS.

## Quy tắc kiến trúc

1. **Ưu tiên `const`**: Mặc định dùng `const`, chỉ dùng `let` khi biến thực sự cần gán lại giá trị, nghiêm cấm sử dụng `var`.
2. **Ưu tiên ES Module**: Sử dụng `import`/`export` thay cho `require`/`module.exports` để tận dụng lợi thế phân tích tĩnh và tree-shaking.
3. **Ưu tiên cú pháp lớp**: Sử dụng cú pháp `class` của ES6 thay cho thao tác trực tiếp trên chuỗi prototype để giữ khả năng đọc hiểu mã nguồn.
4. **So sánh bằng nghiêm ngặt**: Sử dụng `===` và `!==`, chỉ cho phép dùng `== null` khi kiểm tra `null` (bao gồm cả `undefined`).
5. **Cấm sửa đổi prototype có sẵn**: Tuyệt đối không sửa đổi prototype của các đối tượng có sẵn như `Array.prototype`, `Object.prototype`.
6. **Dấu chấm phẩy tường minh**: Sử dụng dấu chấm phẩy tường minh ở cuối mọi câu lệnh, không phụ thuộc vào cơ chế tự động chèn dấu chấm phẩy (ASI).
7. **Cấm `eval` và `with`**: Không bao giờ sử dụng `eval()`, hàm khởi tạo `Function` và câu lệnh `with`.
8. **Ném đối tượng Error**: Khi ném lỗi luôn dùng `throw new Error(...)`, không dùng `throw "string"`.
9. **`for-of` tốt hơn `for-in`**: Duyệt mảng dùng `for-of` hoặc các phương thức mảng (`map`/`filter`/`reduce`), duyệt khóa đối tượng dùng `Object.keys()`.
10. **Lớp trừu tượng mới phải có điểm tái sử dụng thực tế**: Khi có ít hơn 3 điểm gọi thì ưu tiên viết nội tuyến (inline), tránh thiết kế quá mức.

---

## Quy trình kiểm tra chất lượng mã nguồn

> Quy trình chuẩn hóa gồm 4 bước nhằm đảm bảo mã JS có thể thực thi thành công trong môi trường Node.js cục bộ: Kiểm tra phiên bản Node.js → Kiểm tra cú pháp → Sửa mã nguồn → Xác minh khả năng thực thi.

### Tổng quan quy trình

| Bước | Hạng mục kiểm tra | Cách thực hiện | Điểm cốt lõi |
| - | - | - | - |
| 1 | Phiên bản Node.js | `node --version` | >= 15.0.0 (khuyến nghị 18+), nếu thấp hơn 15 phải nâng cấp hoặc ghi rõ phạm vi tương thích trong README |
| 2 | Tính đúng đắn của cú pháp | `node --check <file>` | Phân tích tĩnh, phát hiện các tính năng ES6+ không tương thích, lỗi cú pháp |
| 3 | Sửa chuẩn mã nguồn | Thủ công / linter tự động sửa | Chuyển ký hiệu toàn giác sang bán giác, thống nhất dấu nháy, bổ sung đầy đủ dấu chấm phẩy, loại bỏ `var` |
| 4 | Xác minh khả năng thực thi | `node -e "<code>"` hoặc chạy trực tiếp | Chạy thử để xác minh không có lỗi runtime, kiểm tra các phụ thuộc có khả dụng không |

### Bước 1: Kiểm tra phiên bản Node.js

Chạy `node --version`, xác nhận đã cài đặt và phiên bản >= 15.0.0. Nếu thấp hơn 15, cần nâng cấp Node.js hoặc ghi chú rõ phạm vi tương thích trong tệp README của dự án. Khuyến nghị dùng bản 18+ LTS để tận dụng các tính năng ngôn ngữ mới nhất.

### Bước 2: Kiểm tra cú pháp

Sử dụng `node --check` để phân tích cú pháp tĩnh cho tệp, có thể phát hiện mà không cần thực thi mã:
- Lỗi cú pháp (dấu ngoặc không khớp, token không hợp lệ)
- Tính năng ES6+ không tương thích (khi phiên bản Node quá thấp)
- Vi phạm strict mode

Ví dụ: `node --check app.js`, mã thoát 0 biểu thị cú pháp hợp lệ.

### Bước 3: Sửa chuẩn mã nguồn

Kiểm tra và khắc phục các sự cố mã hóa phổ biến:
- Ký tự dấu câu toàn giác (dấu phẩy, dấu nháy tiếng Trung) bị lẫn vào mã nguồn
- Bảng mã tệp bất thường (không phải UTF-8)
- Các bẫy cú pháp thường gặp (khai báo `var`, thiếu dấu chấm phẩy, `==` cần đổi thành `===`)

Có thể tận dụng cờ `--fix` của ESLint để tự động sửa phần lớn vấn đề. Khi sửa ký tự toàn giác cần đặc biệt chú ý nội dung tiếng Trung bên trong chuỗi ký tự (string literal) không bị sửa nhầm.

### Bước 4: Xác minh khả năng thực thi

Sử dụng `node -e` để chạy thử đoạn mã trong môi trường cô lập, hoặc chạy trực tiếp `node <file>` để thực thi toàn bộ tệp, nhằm xác minh:
- Không có lỗi runtime (`ReferenceError`, `TypeError` và các lỗi tương tự)
- Tất cả các phụ thuộc từ `import` / `require` đều được phân giải bình thường
- Đầu ra đúng như kỳ vọng

Nếu mã phụ thuộc vào gói npm, cần chạy `npm install` để cài đặt phụ thuộc trước.

### Danh sách kiểm tra

- [ ] Node.js >= 15.0.0 (`node --version`)
- [ ] Vượt qua kiểm tra cú pháp (`node --check`)
- [ ] Không lẫn ký tự toàn giác, bảng mã bình thường
- [ ] Đã thay thế `var` bằng `const`/`let`
- [ ] Đầy đủ dấu chấm phẩy, đã dùng `===` thay cho `==`
- [ ] Thực thi được, không có lỗi runtime
- [ ] Đã cài đặt các phụ thuộc bên ngoài
- [ ] **JS nội tuyến trong PHP đã được kiểm định từng mục theo phần "JS nội tuyến trong CMS / PHP"** (xem mục dưới)

---

## JS nội tuyến trong CMS / PHP

> Khi JavaScript được viết **bên trong tệp PHP** (trộn lẫn `<?php ... ?>` với HTML, hoặc script nội tuyến trong thuộc tính sự kiện `onclick="..."`), "Quy trình kiểm tra chất lượng mã nguồn" thông thường **không đủ** để chặn một nhóm bẫy đặc thù: `php -l` chỉ kiểm định cú pháp PHP, **hoàn toàn không nhận biết được JS nằm lẫn trong chuỗi / thuộc tính HTML**, dẫn đến dấu nháy chưa đóng, dấu ngoặc thiếu hoặc chuỗi rỗng ở cuối bị bỏ sót, cuối cùng gây lỗi `Uncaught SyntaxError` trên trình duyệt. Mục này quy định cứng các hạng mục kiểm định bắt buộc cho kịch bản này.

### Kiểm định bắt buộc 1: Ghép cặp dấu nháy trong thuộc tính sự kiện HTML

Bên trong các thuộc tính HTML dùng dấu nháy kép như `onclick="..."` / `onxxx="..."`, **nghiêm cấm xuất hiện dấu nháy kép trần** — nếu không thuộc tính sẽ bị đóng sớm, phần JS phía sau biến thành văn bản thuần, nhẹ thì hỏng logic, nặng thì dẫn đến XSS.

- ❌ Sai: `onclick="forms["addplfaceform"].submit()"` (dấu `"` trong `["..."]` làm cắt ngang thuộc tính)
- ✅ Đúng (chọn một trong ba):
  - Đổi sang ngoặc vuông + dấu nháy đơn: `onclick="forms['addplfaceform'].submit()"`
  - Hoặc truy cập bằng dấu chấm: `onclick="document.addplfaceform.submit()"`
  - Hoặc tách toàn bộ thành hàm: `onclick="submitForm('addplfaceform')"` (thân hàm viết trong `<script>`)

> ⚠️ **Giải thích xung đột với quy tắc "Ưu tiên dùng dấu nháy đơn cho chuỗi" (Quy chuẩn phong cách)**: Quy chuẩn đó nhắm tới **tệp `.js` độc lập**. Nhưng trong bối cảnh nội tuyến PHP, thuộc tính HTML lớp ngoài thường là dấu nháy kép, lúc này **JS lớp trong phải ngược lại dùng dấu nháy đơn / dấu chấm / ngoặc vuông**, chứ không phải ưu tiên dấu nháy đơn — nếu không sẽ rất dễ vướng bẫy này. Tức là: JS độc lập ưu tiên dấu nháy đơn; bên trong thuộc tính nháy kép nội tuyến PHP thì dùng dấu nháy đơn / truy cập bằng dấu chấm.

### Kiểm định bắt buộc 2: Chuỗi features của window.open phải kết thúc bằng chuỗi khác rỗng

Tham số thứ ba (features) của `window.open(url, name, features)` **khi nối chuỗi không được kết thúc bằng chuỗi rỗng `''`**, nếu không trình duyệt sẽ báo lỗi `Uncaught SyntaxError: '' string literal contains an unescaped line break`.

- ❌ Sai: `window.open(u,'w','width=900,height=600,left='+(screen.width-900)/2+',top='+(screen.height-600)/2)` (phần cuối là kiểu nối trần `+','` / hoặc đoạn cuối cùng là chuỗi rỗng `+'`)
- ✅ Mẫu chuẩn đúng:
  - Bọc tọa độ bằng `Math.floor()` (tránh số thập phân)
  - Đặt `scrollbars=auto,resizable=yes` ở **cuối** chuỗi features để đoạn nối cuối cùng là chuỗi khác rỗng thực sự:
    ```js
    window.open(
      u, 'w',
      'width=900,height=600'
      + ',left=' + Math.floor((screen.width - 900) / 2)
      + ',top='  + Math.floor((screen.height - 600) / 2)
      + ',scrollbars=auto,resizable=yes'
    );
    ```
- Công thức tọa độ căn giữa: `left=Math.floor((screen.width-W)/2)`, `top=Math.floor((screen.height-H)/2)`.

### Kiểm định bắt buộc 3: Sau khi sửa đổi hàng loạt phải dùng Node kiểm định từng mục trên toàn kho mã

Sau khi sửa `window.open` / JS nội tuyến ở nhiều tệp, **không được chỉ dựa vào `php -l` hoặc kiểm tra ngẫu nhiên một tệp** — phải kiểm định cú pháp JS từng mục đối với mọi điểm thay đổi (bao gồm cả `window.open` hiện hữu):

- Trích xuất đoạn ngoặc cân bằng của mỗi `window.open(...)`, kiểm định bằng `node --check` hoặc `new Function(code)`;
- Bỏ qua các script ngoài `<script src="...">` (không thuộc phạm vi nội tuyến PHP);
- Thay thế `<?php ... ?>` / `<?= ... ?>` bằng placeholder trước khi trích xuất để tránh cú pháp PHP lẫn vào quá trình kiểm định JS.

### Tóm tắt quy trình kiểm định

1. `php -l file.php` — chỉ kiểm soát tối thiểu cú pháp PHP, không có tác dụng với JS;
2. Thực hiện kiểm tra kép "ghép cặp dấu nháy + phần kết thúc features khác rỗng" cho từng `window.open` / `onclick` nội tuyến (Kiểm định 1, 2);
3. Dùng Node kiểm định cú pháp từng đoạn JS đã trích xuất (Kiểm định 3);
4. Chỉ khi toàn bộ đều đạt mới tính là hoàn thành kiểm định JS nội tuyến.

### Kỷ luật thực thi ba bước kiểm định JS nội tuyến (Chuẩn thu thập bằng chứng)

- **Node nằm trong PATH thì dùng trực tiếp lệnh `node`**: Cấm viết đường dẫn tuyệt đối cài đặt trên máy cục bộ (đường dẫn này thay đổi theo từng máy, hardcode sẽ mất hiệu lực).
- **Cảnh báo kiểm chứng ngược khi có nhiễu giả từ bộ trích xuất**: Bản thân script trích xuất có thể tạo ra nhiễu giả (artifact) (như thay thế `<?=...?>` sinh ra `""X""`, ký tự ẩn). **Mỗi kết quả FAIL bắt buộc phải quay về nguồn gốc dùng `Read` để xác nhận hình thái tệp thực tế**, phân biệt giữa "lỗi JS thực" và "nhiễu giả từ trích xuất", cấm chỉ dựa vào đầu ra của bộ trích xuất để kết luận.
- **Các dạng lỗi thường gặp** (những lỗi điển hình mà từng bước trong ba bước kiểm định phải chặn): ① Mất cân bằng dấu ngoặc — `+Math.floor((screen.width-720)/2+` → `SyntaxError: missing ) after argument list` (khi thêm dấu ngoặc mở `Math.floor(` phải bổ sung đồng bộ dấu `)`); ② Dấu nháy không khớp — chuỗi features mở đầu bằng `"` nhưng kết thúc bằng `'` → chuỗi chưa đóng; ③ Thiếu toán tử nối `+'` — `/2),resizable=yes'` → chuỗi chưa đóng; ④ Dấu nháy lớp trong cắt ngang — dấu `'` lớp trong cắt ngang chuỗi JS nháy đơn lớp ngoài → đổi sang dạng ký tự thoát (escape).
- **Quy tắc lằn ranh đỏ**: `php -l` đạt ≠ bằng chứng kiểm chứng thực tế, kiểm định Node đạt mới là bằng chứng; các hook không thực thi thay việc kiểm định JS nội tuyến, Agent bắt buộc phải xuất bằng chứng tường minh, không được để lại lỗ hổng.

---

## Quy chuẩn phong cách mã nguồn JS

> 47 quy tắc chia thành 8 nhóm, sắp xếp theo mức độ ưu tiên tác động. Cung cấp chuẩn nhất quán về phong cách cho việc sinh mã nguồn và rà soát mã nguồn, tránh các bẫy JS phổ biến. Áp dụng cho cả JS nội tuyến phía trình duyệt và tệp `.js` độc lập; trong đó các mục dành riêng cho Node / build (như thêm phần mở rộng vào `import`, phụ thuộc vòng) chỉ áp dụng cho kịch bản module độc lập.

### Tổng quan phân loại quy tắc

| Độ ưu tiên | Phân loại | Mức độ tác động | Tiền tố | Số quy tắc |
| - | - | - | - | - |
| 1 | Hệ thống module và import | CRITICAL | `module-` | 6 |
| 2 | Tính năng ngôn ngữ | CRITICAL | `lang-` | 8 |
| 3 | An toàn kiểu và JSDoc | HIGH | `type-` | 6 |
| 4 | Quy ước đặt tên | HIGH | `naming-` | 6 |
| 5 | Luồng điều khiển và xử lý lỗi | MEDIUM-HIGH | `control-` | 5 |
| 6 | Hàm và tham số | MEDIUM | `func-` | 5 |
| 7 | Đối tượng và mảng | MEDIUM | `data-` | 6 |
| 8 | Định dạng và phong cách | LOW | `format-` | 5 |

### Nhóm 1: Hệ thống module và import (CRITICAL)

| Quy tắc | Giải thích |
| - | - |
| Tránh phụ thuộc vòng | Import vòng gây lỗi nạp module, tái cấu trúc thành phụ thuộc một chiều hoặc nạp trễ |
| Thêm phần mở rộng `.js` khi import | `import { foo } from './bar.js'` thay vì `'./bar'` (chỉ áp dụng cho kịch bản module độc lập) |
| Ưu tiên export có tên | `export const foo` tốt hơn `export default`, đảm bảo an toàn khi tái cấu trúc và tính nhất quán |
| Cấm import lặp lại | Cùng một tệp chỉ được import một lần, gộp vào một câu lệnh duy nhất |
| Giữ nguyên tên gốc khi import | Không lạm dụng `import { foo as bar }`, tên bí danh làm giảm khả năng đọc hiểu |
| Cấu trúc tệp chuẩn | Sắp xếp theo thứ tự cố định: license → imports → mã nguồn chính |

### Nhóm 2: Tính năng ngôn ngữ (CRITICAL)

| Quy tắc | Giải thích |
| - | - |
| `const` > `let` > cấm `var` | Mặc định dùng `const`, chỉ dùng `let` khi cần gán lại |
| ES6 `class` thay thế prototype | `class Foo {}` thay vì `Foo.prototype.method = ...` |
| Dấu chấm phẩy tường minh | Thêm dấu chấm phẩy ở cuối mỗi câu lệnh, không phụ thuộc vào ASI |
| Cấm `eval` / `Function` | Rủi ro bảo mật + hiệu năng kém |
| Cấm sửa đổi prototype có sẵn | `Array.prototype.myMethod = ...` tuyệt đối không được phép |
| Chỉ dùng ECMAScript chuẩn | Không dùng các mở rộng phi chuẩn (như `__proto__`, `function.caller`) |
| Cấm đối tượng bao bọc kiểu nguyên thủy | Không dùng `new String()` / `new Boolean()` / `new Number()` |
| Cấm câu lệnh `with` | Phạm vi biến không thể dự đoán, đã bị vô hiệu hóa trong strict mode |

### Nhóm 3: An toàn kiểu và JSDoc (HIGH)

| Quy tắc | Giải thích |
| - | - |
| Ép kiểu dùng ngoặc tròn | `/** @type {!Foo} */ (foo)` |
| Chú thích giá trị literal cho enum | `/** @enum {string} */` và liệt kê các giá trị literal tĩnh |
| Bổ từ khả năng null tường minh | `{?Type}` biểu thị có thể là null/undefined, không dùng `!Type` ngầm định |
| Hàm export bắt buộc có JSDoc | Tất cả hàm/lớp được `export` đều phải có chú thích JSDoc |
| Phải chỉ định tham số template | Khai báo `@template T` trước khi sử dụng |
| Kiểu phức tạp dùng `@typedef` | Định nghĩa `@typedef` khi cấu trúc đối tượng sâu hơn 2 tầng hoặc tái sử dụng liên tệp |

### Nhóm 4: Quy ước đặt tên (HIGH)

| Quy tắc | Giải thích |
| - | - |
| Hằng số dùng CONSTANT_CASE | `const MAX_SIZE = 100` |
| Đặt tên mô tả rõ ràng thay vì viết tắt | `getUserById` thay vì `getUsr` |
| Tên tệp dùng chữ thường + gạch ngang/gạch dưới | `user-service.js` hoặc `user_service.js` |
| Phương thức và biến dùng lowerCamelCase | `getUserName()`, `let userName` |
| Cấm tiền tố `$` | Không dùng `$name`, `$$element` |
| Tên lớp dùng UpperCamelCase | `class UserController {}` |

### Nhóm 5: Luồng điều khiển và xử lý lỗi (MEDIUM-HIGH)

| Quy tắc | Giải thích |
| - | - |
| Khối catch rỗng bắt buộc có chú thích | `catch (e) { // Trường hợp dự kiến: ... }` |
| `for-of` tốt hơn `for-in` | Duyệt mảng dùng `for-of`, khóa đối tượng dùng `Object.keys()` |
| So sánh bằng nghiêm ngặt `===` | Ngoại trừ `== null` (kiểm tra đồng thời null/undefined), tất cả đều dùng `===` |
| `switch` bắt buộc có `default` | Kể cả khi `default` rỗng vẫn phải viết tường minh |
| Ném đối tượng Error | `throw new Error('msg')` thay vì `throw 'msg'` |

### Nhóm 6: Hàm và tham số (MEDIUM)

| Quy tắc | Giải thích |
| - | - |
| Hàm lồng nhau ưu tiên hàm mũi tên | Callback dùng `() => {}`, giữ liên kết từ vựng (lexical binding) của `this` |
| Tham số hàm mũi tên phải có ngoặc tròn | `(x, y) => x + y` thay vì `x, y => x + y` |
| Tham số mặc định thay cho kiểm tra điều kiện | `function fn(x = 10)` thay vì `x = x \|\| 10` |
| Tham số rest thay cho `arguments` | `(...args) => {}` thay vì `arguments[0]` |
| Spread thay cho `apply` | `fn(...args)` thay vì `fn.apply(null, args)` |

### Nhóm 7: Đối tượng và mảng (MEDIUM)

| Quy tắc | Giải thích |
| - | - |
| Mảng literal `[]` thay cho `new Array()` | `const arr = []` |
| Dùng destructuring để lấy nhiều thuộc tính | `const { a, b } = obj` |
| Cấm trộn lẫn dấu nháy cho khóa đối tượng | Dùng dấu nháy cho toàn bộ hoặc không dùng cho bất kỳ khóa nào, không trộn lẫn |
| Đối tượng literal `{}` thay cho `new Object()` | `const obj = {}` |
| Spread thay cho concat/slice | `[...arr1, ...arr2]`, `[...arr].slice(1)` |
| Dấu phẩy cuối dòng cho literal nhiều dòng | `{ a: 1, b: 2, }` |

### Nhóm 8: Định dạng và phong cách (LOW)

| Quy tắc | Giải thích |
| - | - |
| Cấu trúc điều khiển bắt buộc dùng ngoặc nhọn | `if (x) { return x; }` |
| Giới hạn độ dài dòng 80 ký tự | Xuống dòng hợp lý khi dòng quá dài |
| Mỗi dòng một câu lệnh | Không viết một dòng kiểu `if (x) return x;` |
| Chuỗi dùng dấu nháy đơn | `'hello'` thay vì `"hello"` |
| Thụt lề hai dấu cách | Không dùng Tab |

---

## Các bẫy phổ biến trên môi trường production

| Tình huống | Rủi ro | Cách xử lý |
| - | - | - |
| `array.forEach(async fn)` | Callback bất đồng bộ không được chờ, nuốt lỗi âm thầm | Dùng `for-of` + `await` hoặc `Promise.all(array.map(async fn))` |
| Quên dọn dẹp trình lắng nghe Observer | Rò rỉ bộ nhớ trong ứng dụng trang đơn (SPA) | `on()` của EventEmitter trả về hàm hủy đăng ký, gọi hàm này khi unmount component |
| Thao tác chuỗi trên mảng lớn | `filter().map().reduce()` duyệt qua mảng nhiều lần | Gộp thành một lần duyệt bằng `reduce`, hoặc dùng transducer |
| `JSON.parse(await res.text())` | JSON lớn làm nghẽn vòng lặp sự kiện (event loop) | Phân tích cú pháp dạng luồng (streaming) hoặc xử lý theo khối (chunk) |
| Tạo closure tham chiếu `var i` trong vòng lặp | Closure bắt giữ cùng một tham chiếu biến | Sử dụng `let` hoặc `for-of` |
| `Promise.all` không có thời gian chờ (timeout) | Một Promise bị kẹt làm toàn bộ bị treo | Bọc bằng `Promise.race([promise, timeout])` |
| `new Date(string)` không nhất quán giữa các trình duyệt | Định dạng ISO trên Safari có thể báo `Invalid Date` | Thống nhất dùng `new Date(year, month-1, day)` hoặc `date-fns` |
| `typeof null === 'object'` | Nhận định nhầm null là đối tượng | Kiểm tra `value === null` trước rồi mới kiểm tra `typeof value === 'object'` |

---

## Tài liệu reference liên quan

- `code-generation`: Cú pháp, phong cách và lựa chọn mẫu thiết kế khi sinh mã JS/Node.js.
- `api-design`: Quy chuẩn thiết kế API backend JS như Express/Koa.
- `bug-diagnosis`: Phân tích nguyên nhân gốc rễ lỗi runtime JS, truy tìm rò rỉ bộ nhớ.
- `code-review`: Rà soát mã JS dựa trên quy chuẩn phong cách mã nguồn trong tài liệu này.
- `software-project`: Phát hành dự án Node.js, quản lý phụ thuộc (npm/pnpm/yarn), CI/CD.
