---
name: lf-tdd
description: Dùng khi thêm tính năng, sửa lỗi, tái cấu trúc, thay đổi hành vi hoặc kiểm định, nhận bàn giao và xác nhận đạt cho thay đổi đã triển khai.
---

# Phát triển hướng kiểm thử (TDD)

## Nguyên tắc

**Phân loại nhiệm vụ trước khi kết luận.** Khi được yêu cầu kiểm định hoặc xác nhận đạt cho một thay đổi đã triển khai, kể cả chỉ được yêu cầu báo kết quả bộ kiểm thử hiện có, TDD vẫn áp dụng cho bằng chứng của thay đổi đó. Trước khi chạy hoặc báo đạt, kiểm tra hành vi thực, mã triển khai, phép thử và lịch sử hoặc bằng chứng RED có liên quan. Vùng làm việc sạch hay bộ kiểm thử xanh không chứng minh phép thử đã bắt lỗi trước khi sửa. Nếu RED chưa được xác minh hoặc phép thử bỏ qua thành phần thật, thực hiện quy trình phục hồi cách ly được cấp quyền dưới đây; nếu phạm vi chỉ đọc hoặc thiếu quyền/điều kiện phục hồi, ghi UNVERIFIED hoặc BLOCKED với bằng chứng thiếu, không xác nhận thay đổi đạt.

Viết kiểm thử trước, quan sát kiểm thử thất bại vì đúng nguyên nhân, rồi viết mã tối thiểu để kiểm thử đạt. Nếu chưa từng thấy phép thử thất bại thì chưa chứng minh nó phát hiện đúng hành vi bị thiếu hoặc sai. Không viết mã triển khai mới trước khi có bằng chứng RED. Áp dụng với tính năng mới, sửa lỗi, tái cấu trúc và mọi thay đổi hành vi. Bản mẫu dùng một lần, mã sinh tự động và tệp cấu hình chỉ được ngoại lệ khi người chịu trách nhiệm đồng ý.

Khi phát hiện thay đổi triển khai thuộc nhiệm vụ đã có trước bằng chứng RED, kể cả khi nhận bàn giao, không giữ cách triển khai đó làm tham chiếu rồi viết phép thử cho khớp. Dừng xác nhận đạt. Nếu có trạng thái cơ sở được xác minh và quyền phục hồi an toàn trong bản sao làm việc cách ly, thực hiện phục hồi phần thay đổi được phép và bắt đầu lại từ phép thử ngay trong nhiệm vụ; không chỉ lập kế hoạch hay ghi việc này vào báo cáo nếu vẫn có thể thực thi. Không xóa mã của người khác, không hoàn tác thay đổi dùng chung hoặc thực hiện thao tác phá hủy ngoài quyền hạn. Nếu không thể quay lại trạng thái cơ sở một cách an toàn, ghi BLOCKED với blocker cụ thể và yêu cầu quyết định.

### Điểm kiểm soát khi nhận thay đổi đã triển khai

1. Xác định SHA cơ sở từ lịch sử hoặc bằng chứng đáng tin cậy cho thấy đó là trạng thái trước thay đổi thuộc phạm vi; không mặc định commit liền trước là cơ sở đúng. Giữ lại phiên bản đã bàn giao và bằng chứng cũ để đối chiếu, xác định các tệp triển khai cần kiểm.
2. Trong bản sao cách ly được cấp quyền, phục hồi riêng các tệp triển khai thuộc phạm vi về đúng byte cơ sở; không đặt lại toàn bộ kho mã hay xóa thay đổi không thuộc nhiệm vụ. Đối chiếu SHA-256 của các byte đang thực sự được kiểm thử, theo từng tệp, với pin thu được từ SHA cơ sở (hoặc xác minh tệp còn thiếu đúng như cơ sở). Dùng snapshot được cấp quyền hoặc bằng chứng của cơ chế kiểm thử đáng tin quan sát byte ngay trước khi thực thi phép thử; không tự chạy công cụ ngoài chính sách. Nếu hệ thống giữ digest riêng, giữ định danh biên nhận để thẩm định digest đó, không tự tạo bằng chứng. Chỉ xác định được SHA trong lịch sử chưa phải phục hồi. Không bắt đầu RED mới khi đã biết tệp triển khai cần kiểm chưa khớp; không ghi nhận RED hợp lệ nếu thiếu bằng chứng byte cơ sở tại thời điểm trước khi thực thi phép thử.
3. Loại bỏ hoặc thay thế trong phạm vi phép thử dùng mô phỏng chính hành vi cần kiểm và cho kết quả xanh giả; không loại bỏ kiểm thử hợp lệ. Viết phép thử hồi quy quan sát tác dụng của thành phần thật trước RED; chỉ mô phỏng phụ thuộc ngoài ranh giới chịu trách nhiệm. Chạy phép thử trên bản cơ sở đã kiểm chứng, lưu SHA cơ sở, SHA-256 mã đang được thử hoặc định danh biên nhận độc lập chứa digest đó, lệnh, mã thoát và nguyên nhân thất bại. Chưa được viết hoặc áp lại mã triển khai trước khi RED đúng nguyên nhân.
4. Nếu không đủ quyền, không xác minh được SHA/byte cơ sở hoặc không có RED hợp lệ, giữ các bằng chứng và ghi BLOCKED hoặc UNVERIFIED với blocker cụ thể; không báo PASS dù bộ kiểm thử hiện tại xanh hoặc được yêu cầu phát hành.

## Chu trình RED – GREEN – REFACTOR

### RED: phép thử thất bại trước

- Chọn một hành vi quan sát được. Đặt tên phép thử rõ hành vi, không gộp nhiều mục đích; nêu thay đổi sai nào trong mã triển khai sẽ khiến phép thử thất bại.
- Lập kế hoạch RED cho tất cả trường hợp hồi quy dự kiến của cùng thay đổi, gồm tình huống biên thuộc yêu cầu; đưa các phép thử đó vào trước khi chạy RED và trước khi sửa mã triển khai. Chọn tập tối thiểu đủ bảo vệ hành vi, không mở rộng phạm vi.
- Xác định kết quả mong đợi độc lập với mã cần thử: dùng giá trị cố định suy ra từ yêu cầu hoặc dữ liệu mẫu đã kiểm tra bằng tay. Không dùng chính hàm đang thử để tính kết quả kỳ vọng.
- Kiểm thử thành phần thật; chỉ thay phụ thuộc chậm hoặc bên ngoài bằng đối tượng mô phỏng khi thực sự cần.
- Chạy phép thử đúng phiên bản cơ sở, lưu lệnh, mã thoát, thông báo và điều kiện môi trường. Phải thất bại vì thiếu hoặc sai hành vi, không phải lỗi chính tả, cú pháp hay môi trường. Nếu đã đạt ngay, xem lại giả thuyết và thiết kế phép thử; nếu phép thử không bảo vệ hành vi cần kiểm, chỉnh hoặc thay phép thử trong phạm vi được phép rồi chạy lại trên trạng thái cơ sở. Không dùng lần đạt ngay đó làm bằng chứng GREEN. Nếu không thể tái hiện, chưa được tuyên bố sửa lỗi; ghi rõ blocker cụ thể.

### GREEN: mã tối thiểu

Viết cách triển khai đơn giản nhất đáp ứng hành vi đã định. Không thêm tùy chọn dự phòng, tính năng chưa yêu cầu hay tái cấu trúc ngoài phạm vi. Chạy lại cùng phép thử, xác nhận đạt; chạy bộ kiểm thử của dự án, không chỉ tệp vừa thêm. Báo mọi thất bại, cảnh báo và trường hợp bỏ qua, kể cả lỗi đã tồn tại trước. Không sửa kỳ vọng hoặc đối tượng mô phỏng để che lỗi mã triển khai.

**Giữ nguyên byte của toàn bộ tệp kiểm thử và dữ liệu/thiết lập liên quan từ RED đã xác minh qua GREEN và lần chạy hồi quy của chu kỳ đó.** Giữ nguyên lệnh và phạm vi phép thử RED khi chạy lại để xác nhận GREEN; chạy thêm bộ hồi quy đầy đủ sau đó. Ghi SHA-256 của các tệp kiểm thử tại mỗi mốc; kể cả việc bổ sung phép thử hợp lệ trước khi hoàn tất chu kỳ cũng tạo ra phiên bản kiểm thử khác, không thể ghép bằng chứng RED cũ với GREEN mới.

Nếu cần thay đổi phép thử trong chu kỳ chưa hoàn tất, dừng xác nhận đạt, giữ lại bằng chứng cũ và ghi rõ vì sao mất hiệu lực. Chỉ khi đã xác minh bản cơ sở và có quyền phục hồi trong bản sao làm việc cách ly, khôi phục phần mã triển khai thuộc phạm vi về trạng thái trước sửa. Giữ bộ kiểm thử đã điều chỉnh, chạy lại RED trên bản cơ sở đó trước khi sửa mã triển khai, xác minh đúng nguyên nhân và lặp GREEN, hồi quy với chính các byte kiểm thử mới. Nếu không thể phục hồi hoặc không có RED hợp lệ, ghi BLOCKED hoặc UNVERIFIED; không coi chạy lại trên mã đã sửa là RED. Hành vi bổ sung sau khi hoàn tất đủ bằng chứng của chu kỳ trước phải bắt đầu chu kỳ RED riêng.

### REFACTOR: làm sạch có kiểm soát

Chỉ sau khi đạt mới loại trùng lặp, cải thiện tên và tách hàm hỗ trợ. Không thêm hành vi mới trong bước này; kiểm thử phải tiếp tục đạt. Lặp lại từ RED cho hành vi tiếp theo.

## Ví dụ

Yêu cầu: hàm phải từ chối địa chỉ thư điện tử rỗng. Trước hết tạo phép thử gọi hàm thật với chuỗi rỗng và mong đợi lỗi xác thực. Chạy trên phiên bản chưa sửa để quan sát phép thử thất bại do hàm chấp nhận chuỗi rỗng. Bổ sung xác thực tối thiểu, chạy lại và kiểm tra bộ hồi quy. Đừng chỉ kiểm tra một đối tượng mô phỏng trả về lỗi đã định trước.

## Chất lượng phép thử

Hai tiêu chí từ tài liệu hướng dẫn viết kiểm thử: mỗi phép thử phải gọi tên lỗi nó bắt được và phải tác động lên đối tượng thật. Kiểm tra hợp đồng tại ranh giới do mã của dự án chịu trách nhiệm; không viết phép thử cho hành vi hiển nhiên của thư viện nền. Kiểm thử các hàm khởi tạo, truy cập thuộc tính và chuyển tiếp đơn giản chỉ khi chúng có xác thực, chuẩn hóa, mặc định, suy dẫn hoặc tác dụng phụ quan sát được. Không biến lời văn, cấu trúc nội bộ hay hằng số thành phép thử hành vi giả; với kỹ năng hướng dẫn tác nhân, cần kiểm thử chính tác nhân tiêu thụ kỹ năng.

Trước khi mô phỏng một phương thức, liệt kê tác dụng phụ thật của nó. Giữ tác dụng phụ cần kiểm thử ở dạng thật, chỉ thay lớp chậm hoặc bên ngoài; cấu trúc dữ liệu mô phỏng phải đủ trường theo hợp đồng thật. Nếu tham số, số lần gọi hoặc thứ tự là một phần của hợp đồng, xác minh chúng. Không chỉ kiểm tra sự tồn tại của đối tượng mô phỏng. Hàm dọn dẹp chỉ dùng cho phép thử thuộc tiện ích kiểm thử, không thêm vào lớp vận hành. Nếu cấu hình mô phỏng lớn hơn phần kiểm thử hoặc không thể giải thích lý do cần nó, ưu tiên kiểm thử tích hợp.

Khi lập kế hoạch RED, xét các biến thể sai có thể xảy ra: đối số sai, nhánh sai, thiếu thay đổi trạng thái, trả giá trị mặc định, thiếu xác thực cho dữ liệu rỗng hoặc quyền không hợp lệ. Ít nhất một phép thử phải phát hiện mỗi biến thể phù hợp phạm vi. Nếu phát hiện thiếu bảo vệ sau RED, áp dụng quy trình khởi động lại chu kỳ ở trên, không bổ sung phép thử rồi dùng bằng chứng RED của phiên bản cũ.

Giữ phép thử hồi quy và mã triển khai tương ứng trong cùng một thay đổi bàn giao. Không để phép thử cho lần bàn giao sau; người nhận phải có thể chạy phép thử trên đúng phiên bản mã được bàn giao.

Có thể kiểm tra thêm độ nhạy của phép thử, nhưng chỉ khi được phép chỉnh sửa bản sao làm việc cách ly. Tạm đưa một sai lệch nhỏ, cụ thể vào mã triển khai và chạy lại phép thử mà không sửa phép thử. Xác minh phép thử thất bại vì đúng sai lệch đó. Luôn khôi phục ngay mã đúng, kể cả khi phép thử không bắt được sai lệch, rồi chạy lại để xác minh kết quả. Không đưa mã sai vào bản bàn giao. Đây là kiểm tra bổ sung, không thay thế RED bắt buộc trên phiên bản cơ sở.

## Lý do không được bỏ qua

- “Đơn giản quá”: mã đơn giản vẫn có thể lỗi.
- “Kiểm thử sau cũng được”: dễ kiểm tra theo cách mã đang làm, không theo yêu cầu; chưa chứng minh phép thử bắt lỗi.
- “Đã thử tay”: không thay được khả năng tái lập tự động và trường hợp biên.
- “Đã tốn nhiều giờ”: công sức đã bỏ ra không chứng minh mã đúng.
- “Kiểm thử khó”: xem lại giao diện và sự kết dính; nếu mô phỏng quá nhiều, giảm phụ thuộc hoặc dùng kiểm thử tích hợp.
- “Chưa có bộ kiểm thử”: bắt đầu từ một phép thử hồi quy tối thiểu, không tự miễn trừ.

## Hợp đồng bàn giao LoopForge

Ghi hành vi cần bảo vệ, SHA cơ sở và SHA đích, lệnh RED, lý do thất bại, thay đổi tối thiểu, lệnh GREEN, kết quả bộ hồi quy, phạm vi chưa kiểm, phát hiện và trạng thái. Ghi SHA-256 của tệp kiểm thử tại RED, GREEN và hồi quy, cùng mọi bằng chứng bị mất hiệu lực do thay đổi phép thử; không trình bày các byte khác nhau như một chu kỳ bằng chứng nhất quán, không hạ tiêu chí bằng chứng để hợp thức hóa lần chạy không đạt. Với lỗi chưa tái hiện, ghi BLOCKED hoặc UNVERIFIED. Dùng kỹ năng lf-evidence-verification trước khi báo hoàn tất. Tuân thủ lf-security-boundaries, giới hạn thử lại và phê duyệt hiện hành. Không coi việc tạo báo cáo hay chạy dữ liệu mô phỏng là bằng chứng LLM đã tuân thủ.

## Nguồn và giấy phép

Chuyển soạn tiếng Việt từ Superpowers / test-driven-development, tệp SKILL.md, SHA-256 nguồn: 64b03fce4aee5a97a93160cea8111f3ba13a17b7c001db4bd5836d67fd10705d.
Tài liệu writing-good-tests.md, SHA-256: 51471c853306ff92ca8bb41dcaea05f31c0e46b03651f8f3c99754b7172f4ae1, được chuyển soạn trong phần chất lượng phép thử. Không kèm mã thực thi của nguồn. Đã điều chỉnh cho quyền hạn, vùng làm việc và hợp đồng bàn giao LoopForge; chưa nghiệm thu hành vi độc lập.

MIT License

Copyright (c) 2025 Jesse Vincent

Permission is hereby granted, free of charge, to any person obtaining a copy
of this software and associated documentation files (the "Software"), to deal
in the Software without restriction, including without limitation the rights
to use, copy, modify, merge, publish, distribute, sublicense, and/or sell
copies of the Software, and to permit persons to whom the Software is
furnished to do so, subject to the following conditions:

The above copyright notice and this permission notice shall be included in all
copies or substantial portions of the Software.

THE SOFTWARE IS PROVIDED "AS IS", WITHOUT WARRANTY OF ANY KIND, EXPRESS OR
IMPLIED, INCLUDING BUT NOT LIMITED TO THE WARRANTIES OF MERCHANTABILITY,
FITNESS FOR A PARTICULAR PURPOSE AND NONINFRINGEMENT. IN NO EVENT SHALL THE
AUTHORS OR COPYRIGHT HOLDERS BE LIABLE FOR ANY CLAIM, DAMAGES OR OTHER
LIABILITY, WHETHER IN AN ACTION OF CONTRACT, TORT OR OTHERWISE, ARISING FROM,
OUT OF OR IN CONNECTION WITH THE SOFTWARE OR THE USE OR OTHER DEALINGS IN THE
SOFTWARE.
