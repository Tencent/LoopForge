---
name: lf-systematic-debugging
description: Dùng khi gặp lỗi, kiểm thử thất bại, hành vi bất thường, sự cố hiệu năng hoặc tích hợp, trước khi đề xuất bản sửa.
---

# Gỡ lỗi có hệ thống

## Nguyên tắc

Tìm nguyên nhân gốc trước khi sửa. Sửa triệu chứng không phải giải quyết lỗi. Áp dụng với mọi vấn đề kỹ thuật, kể cả lỗi tưởng đơn giản, sự cố khẩn cấp, bản dựng thất bại, lỗi vận hành và lỗi đã sửa nhiều lần. Hoàn thành từng giai đoạn trước khi sang giai đoạn kế tiếp.

## Giai đoạn 1: điều tra nguyên nhân gốc

1. Đọc đầy đủ thông báo lỗi, cảnh báo, vết ngăn xếp, đường dẫn, số dòng và mã lỗi. Không bỏ qua phần đầu của nhật ký.
2. Tái hiện ổn định: ghi chính xác bước, dữ liệu đầu vào, môi trường và tần suất. Nếu chưa tái hiện được, thu thêm dữ liệu; không đoán bản sửa.
3. Kiểm tra thay đổi gần đây: phần khác biệt Git, commit, phụ thuộc, cấu hình và khác biệt môi trường.
4. Với nhiều thành phần (CI, bản dựng, API, dịch vụ, cơ sở dữ liệu), xác minh dữ liệu đi vào/ra từng ranh giới, sự truyền cấu hình và trạng thái từng lớp. Thu bằng chứng đã che dữ liệu nhạy cảm bằng công cụ được cấp phép. Không đọc, ghi nhật ký hay xuất bí mật. Chỉ thêm chẩn đoán tối thiểu vào vùng thử nghiệm được phép. Chạy lại để xác định chính xác lớp thất bại rồi tập trung vào lớp đó.
5. Lần ngược luồng dữ liệu: giá trị sai đến từ đâu, bên gọi nào truyền nó, điều kiện khởi tạo nào tạo nó. Tiếp tục ngược lên cho đến nơi phát sinh. Sửa tại nguồn thay vì vị trí thông báo lỗi.

Đầu ra: bước tái hiện, bằng chứng theo lớp, nơi phát sinh và giải thích nguyên nhân. Nếu còn thiếu, không đề xuất bản sửa như một kết luận.

## Giai đoạn 2: phân tích mẫu

Tìm đoạn mã tương tự đang hoạt động trong cùng kho. Đọc đầy đủ cách triển khai tham chiếu trước khi áp dụng; liệt kê cả khác biệt nhỏ giữa trường hợp đúng và sai. Xác định thành phần phụ thuộc, cấu hình, môi trường và giả định của mẫu. Không suy luận một khác biệt vô hại khi chưa kiểm chứng.

## Giai đoạn 3: giả thuyết và phép thử

Nêu một giả thuyết cụ thể theo dạng “X gây lỗi vì bằng chứng Y”. Chọn phép thử nhỏ nhất phân biệt giả thuyết với khả năng khác, mỗi lần một biến. Nếu đúng, chuyển sang triển khai; nếu sai, quay lại bằng chứng và hình thành giả thuyết mới, không chồng bản vá. Nếu chưa hiểu, nói rõ phần chưa hiểu, nghiên cứu hoặc chuyển cấp; không giả vờ biết.

## Giai đoạn 4: triển khai

- Tạo phép thử tái hiện thất bại trước sửa bằng lf-tdd. Nếu không có nền tảng kiểm thử, dùng kịch bản tái hiện tối thiểu trong môi trường cách ly và được phép.
- Thực hiện đúng một bản sửa nguyên nhân gốc; không gộp tái cấu trúc hoặc cải thiện ngoài yêu cầu.
- Chạy lại phép thử và bộ hồi quy, kiểm lỗi thực sự hết. Dùng lf-evidence-verification trước khi báo PASS.
- Nếu bản sửa không thành công, dừng và quay lại điều tra với dữ liệu mới. Giới hạn LoopForge là tối đa hai vòng tự sửa mặc định; không tự kéo dài. Nguồn Superpowers yêu cầu xem lại kiến trúc khi có ba lần sửa thất bại và không thử lần thứ tư nếu chưa thảo luận. Áp dụng giới hạn chặt hơn đang có hiệu lực.
- Dấu hiệu kiến trúc có vấn đề: mỗi bản sửa làm lộ trạng thái chia sẻ mới, sự kết dính, cần tái cấu trúc lớn hoặc sinh triệu chứng ở chỗ khác. Xem lại giả định nền tảng và đưa ra quyết định kiến trúc với người chịu trách nhiệm.

## Ba kỹ thuật bổ trợ

### Lần ngược nguyên nhân

Quan sát triệu chứng, xác định đoạn mã trực tiếp gây ra, rồi hỏi bên gọi đã truyền giá trị gì; lần ngược qua từng cấp đến nơi giá trị được tạo. Nếu cần, thêm vết ngăn xếp và dữ liệu chẩn đoán đã lọc trước thao tác gây lỗi, chỉ trong phạm vi được phép. Với kiểm thử làm bẩn trạng thái, cô lập từng trường hợp hoặc phân đôi tập kiểm thử trên bản sao dùng một lần để tìm nguồn gây ra. Không chạy tập lệnh nguồn chưa thẩm định hoặc tạo tệp đánh dấu ngoài vùng thử nghiệm.

Ví dụ: thao tác chạy ở thư mục mã nguồn vì đường dẫn vùng thử nghiệm rỗng. Lần từ thao tác đến tham số của bên gọi, rồi đến thời điểm khởi tạo biến trước khi thiết lập kiểm thử. Sửa thời điểm khởi tạo và xác thực đường dẫn; không chỉ đổi thư mục ở nơi lỗi biểu hiện.

### Bảo vệ nhiều lớp

Sau khi tìm nguồn, lập bản đồ các điểm dữ liệu đi qua. Từ chối đầu vào không hợp lệ ở biên, kiểm điều kiện nghiệp vụ, đặt chốt môi trường cho thao tác nhạy cảm và ghi chẩn đoán an toàn. Kiểm từng lớp, kể cả trường hợp lớp trước không được gọi. Không dùng so sánh tiền tố chuỗi làm chứng minh cách ly đường dẫn; kiểm đường dẫn chuẩn hóa, quan hệ thư mục và liên kết tượng trưng theo chính sách. Không tuyên bố lỗi không thể xảy ra chỉ vì thêm một kiểm tra.

### Chờ theo điều kiện

Kiểm thử bất đồng bộ dễ bất ổn nếu chờ một khoảng thời gian tùy ý. Chờ trạng thái, sự kiện, số lượng hoặc kết quả thật; mỗi vòng đọc trạng thái mới, có khoảng thăm dò hợp lý và thời hạn tối đa kèm thông báo lỗi rõ. Không thăm dò quá dày hoặc lặp vô hạn. Khi thực sự kiểm hành vi thời gian như debounce hoặc throttle, trước hết chờ sự kiện kích hoạt, sau đó dùng thời gian có căn cứ và giải thích lý do. Không tăng thời hạn chờ để che lỗi chưa xác định.

## Dấu hiệu phải dừng

Đoán “chắc là X”, thử nhiều thay đổi cùng lúc, sửa trước rồi mới điều tra, bỏ phép thử để kiểm bằng tay, đọc lướt tham chiếu, hoặc thử thêm một bản vá khi đã hết ngân sách. Các lý do như khẩn cấp, lỗi đơn giản hoặc quản lý yêu cầu sửa ngay không thay cho bằng chứng. Nếu người chịu trách nhiệm yêu cầu ngừng đoán hoặc hỏi có thể quan sát trạng thái chưa, quay lại giai đoạn 1. Nếu điều tra cho thấy vấn đề môi trường, thời điểm hoặc bên ngoài, ghi các kiểm chứng, chọn cách xử lý phù hợp (thử lại có giới hạn, thời hạn, thông báo lỗi), bổ sung quan sát. Không mặc định “không có nguyên nhân” khi dữ liệu thiếu.

## Hợp đồng bàn giao LoopForge

Ghi triệu chứng, SHA, bước tái hiện, nhật ký đã lọc, luồng dữ liệu, nguyên nhân, giả thuyết đã bác bỏ, kết quả RED/GREEN/hồi quy, rủi ro và hành động tiếp theo. Thiếu bằng chứng ghi BLOCKED hoặc UNVERIFIED. Không thay quyền, bỏ môi trường cách ly, sửa dữ liệu vận hành thật hoặc tự duyệt bản sửa.

## Nguồn và giấy phép

Chuyển soạn tiếng Việt từ Superpowers / systematic-debugging, tệp SKILL.md, SHA-256 nguồn: 51c6435d98c83c42c96ba7c35725a0b2c376cd487fb1a4e6bd0ddbe7e33ef202.
Ba phần bổ trợ chuyển soạn từ root-cause-tracing.md (75b933b6a8c40bdb2031b10f21654395b56ec6ab6bc7b018c18d3fe57aeb7fb8), defense-in-depth.md (1e175fb86fc357e58c6aebf5441e481e1b7868b4380c0456b63a17eefbd18ba7) và condition-based-waiting.md (e89fec8400d6cd50f43407cec9fab50976ba4d55d0ec2eb51c0bd68036b54c26). Không kèm hoặc chạy các tập lệnh nguồn. Đã điều chỉnh ví dụ, giới hạn vòng sửa và bảo mật cho LoopForge; chưa nghiệm thu hành vi độc lập.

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
