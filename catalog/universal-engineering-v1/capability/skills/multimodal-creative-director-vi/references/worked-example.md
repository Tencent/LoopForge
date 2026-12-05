# Lập kế hoạch cho một lượt chạy đa phương tiện

Một kịch bản mẫu hoàn chỉnh từ đầu đến cuối, minh họa cách một bản yêu cầu kinh doanh (brief) trở thành một kế hoạch có thứ tự xuyên suốt các loại phương tiện và vị trí của từng ranh giới tính phí. Các quy tắc riêng cho từng loại phương tiện nằm trong các tài liệu tham chiếu tương ứng; tệp này tập trung vào thứ tự ra quyết định và những gì cần chốt trước khi chi tiêu bất kỳ khoản nào.

## Bản yêu cầu

Một thương hiệu nhỏ đang ra mắt một sản phẩm và muốn có hai thứ: một clip dọc dài khoảng 15 giây cho mạng xã hội trong đó nhà sáng lập giới thiệu sản phẩm, và một ảnh tĩnh vuông cho trang sản phẩm. Họ có sẵn một bức ảnh chụp sản phẩm, một bức ảnh chân dung của nhà sáng lập, và phần nội dung chữ đã được duyệt cho một câu lời bình. Không có ngân sách để chụp quay lại.

Ở đây chưa có lệnh gọi Beatra nào cả. Việc đọc bản yêu cầu, chọn lộ trình và viết kế hoạch đều miễn phí, và đó chính là nơi chi phí của lượt chạy thực sự được quyết định.

## Chốt hình thái trước lệnh gọi đầu tiên

Bốn câu hỏi quyết định mọi thứ ở các bước sau. Hãy trả lời chúng từ cuộc hội thoại khi có thể, và chỉ hỏi lại ở những điểm mà câu trả lời sai sẽ làm thay đổi payload trả phí.

**Chính xác thì các sản phẩm bàn giao cuối cùng là gì?** "Một video quảng bá" chưa phải là một payload. Hai sản phẩm bàn giao ở hai khung hình khác nhau — một clip 9:16 và một ảnh tĩnh vuông — mới là một payload, và việc chúng mang hai khung hình khác nhau là yếu tố hệ trọng nhất trong bản yêu cầu này. Xem phần tiếp theo.

**Đang có sẵn những tư liệu phương tiện thực tế nào?** Một ảnh sản phẩm và một ảnh chân dung nhà sáng lập làm thay đổi căn bản các lộ trình. Một clip thuyết trình xây dựng từ ảnh chân dung thật là công thức hợp lệ; việc bịa ra một người dẫn chương trình thì không.

**Phương tiện nào phụ thuộc vào phương tiện nào?** Một clip có lời bình không phải là một lệnh gọi đơn lẻ. Lời bình phải tồn tại trước video mang nó, và **cả định dạng lẫn thời lượng** được chấp nhận trên thẻ thông số của mô hình video đều ràng buộc những gì bạn được phép tổng hợp — một định dạng mà thẻ giọng nói cung cấp không tự động là định dạng mà thẻ video chấp nhận. Các mối phụ thuộc quyết định thứ tự, và làm sai thứ tự đồng nghĩa với việc phải trả tiền hai lần.

**Lời văn của người dùng mang tính bắt buộc ở đâu?** Nội dung đã duyệt là nội dung đã chốt. Nó được đưa nguyên vẹn vào lời bình, và mọi phần mở rộng ở chỗ khác đều phải được thông báo rõ.

## Hai khung hình đích đồng nghĩa với hai ảnh tĩnh

`beatra.videos.animate` nhận vào một **khung hình đầu tiên nghiêm ngặt**, không phải một ảnh tham chiếu trực quan lỏng lẻo: khung hình bạn đưa cho nó chính là khung hình mở đầu của clip.

Khung hình đó tác động thế nào đến **tỷ lệ khung hình** của clip được quyết định theo từng mô hình, và đây là điểm duy nhất trong lượt chạy này mà việc đoán mò sẽ rất tốn kém: hầu hết các mô hình `image_to_video` suy ra khung hình từ ảnh đầu vào, trong khi một số ít lấy từ yêu cầu và lùi về mặc định riêng của chúng. Việc thêm `driving_audio` cũng thu hẹp danh sách các mô hình đủ điều kiện, vì vậy mô hình thực sự chạy yêu cầu này không nhất thiết là mô hình mà một lệnh gọi `animate` thuần túy sẽ chọn. Đó là lý do bước 1 đọc thẻ thông số và bước 5 của [công thức video](video-recipes.md) quyết định `aspect_ratio` dựa trên nội dung thẻ đó, thay vì áp đặt một quy tắc mang từ lượt chạy khác sang. Mọi thứ còn lại — thời lượng được chấp nhận, độ phân giải, định dạng và các tham số điều khiển — dù thế nào cũng đều lấy từ thẻ thông số.

Điều đó biến bản yêu cầu này thành hai nhánh hình ảnh, chứ không phải một:

- **khung hình mở đầu 9:16**, được bố cục cho đầu ra dọc từ ảnh chân dung nhà sáng lập; và
- **ảnh tĩnh vuông cho trang sản phẩm**, được bố cục từ ảnh chụp sản phẩm.

Tái sử dụng một ảnh tĩnh cho cả hai là sai lầm tốn kém nhất có thể mắc phải ở đây: hoặc trang sản phẩm nhận phải một ảnh dọc, hoặc tệ hơn nhiều là clip mạng xã hội được tạo chuyển động từ một khung hình vuông và trả về sai tỷ lệ khung hình sau khi lệnh gọi tạo chuyển động đã được thanh toán.

## Sắp xếp lượt chạy theo sự phụ thuộc, không theo loại phương tiện

Với bản yêu cầu này, thứ tự được cố định dựa trên việc thành phần nào ràng buộc thành phần nào:

1. **Đọc thẻ thông số video trước tiên** — `beatra.models.list` với
   `{"capability":"image_to_video"}`. Miễn phí. Trước hết hãy xác nhận xem một thẻ hiện tại có chấp nhận tổ hợp `[image, driving_audio]` hay không — một số mô hình image-to-video tự tạo âm thanh riêng và không nhận bản âm thanh tùy chỉnh, điều này loại bỏ lộ trình này ngay trước khi chi bất kỳ khoản nào. Sau đó đọc thời lượng được chấp nhận, độ phân giải, các định dạng, mọi thông tin trên thẻ về khung hình đầu ra, cũng như các định dạng được chấp nhận, giới hạn dung lượng và khung thời lượng của khe âm thanh. Đọc phần này sau khi đã tổng hợp lời bình là cách kinh điển để tạo ra tệp âm thanh mà không một thời lượng hay định dạng hợp lệ nào có thể gánh được.
2. **Đọc cả thẻ thông số giọng nói, và chọn một định dạng mà cả hai cùng chấp nhận.** Miễn phí. Nếu người dùng yêu cầu một định dạng mà lộ trình video từ chối, hãy báo ngay lúc này, trước khi thực hiện bất kỳ lệnh gọi trả phí nào.
3. **Tổng hợp lời bình** — `beatra.speech.synthesize`, được viết vừa vặn với thời lượng cho phép và theo đúng định dạng đã thống nhất. Có tính phí, và được liệt kê trên thẻ báo giá toàn bộ công việc hiển thị trước bước này
   ([báo giá toàn bộ công việc](price-a-whole-job.md)). Giao cho người dùng tệp âm thanh kèm thời lượng, định dạng và dung lượng thực tế, cùng cơ hội từ chối nó trước giai đoạn video; việc xem trước kịch bản chữ không phải là duyệt âm thanh. Hãy nói thẳng khi môi trường máy chủ không thể phát tệp đó, và không chặn tiến trình để chờ một lượt duyệt mà nó không thể kết xuất.
4. **Dựng khung hình mở đầu 9:16** — tải ảnh chân dung nhà sáng lập lên qua client đi kèm, sau đó gọi một lệnh `beatra.images.transform` sang khung vải dọc. Có tính phí, và nằm trên cùng thẻ báo giá đó.
5. **Dựng ảnh tĩnh vuông cho trang sản phẩm** — một nhánh độc lập từ ảnh chụp sản phẩm, với khung vải vuông riêng. Có tính phí, và nằm trên cùng thẻ báo giá đó.
6. **Tạo chuyển động** — `beatra.videos.animate` với khung hình 9:16 đã được chấp nhận làm `image` và lời bình làm `driving_audio`, xử lý `aspect_ratio` theo đúng cách mà bước 5 của công thức video quy định cho mô hình này. Có tính phí, và nằm trong cùng thẻ báo giá đó; nếu người dùng đã từ chối lời bình hoặc khung hình mở đầu, hãy dừng lại trước lệnh gọi này và hỏi lại. Lưu ý rằng
   `driving_audio` sẽ bị cắt bớt theo thời lượng video và âm thanh ngắn hơn clip sẽ để lại khoảng lặng, đây là một lý do nữa khiến bước 1 phải đi trước bước 3.
7. **Bàn giao** — clip hoàn chỉnh trước, tiếp theo là ảnh tĩnh trang sản phẩm và lời bình, kèm theo chi phí thực tế được trình bày bằng ngôn từ rõ ràng.

Âm nhạc, nếu thương hiệu muốn có thêm nhạc nền, sẽ được xếp song song với bước 3 như một nhánh độc lập: nó không phụ thuộc vào bất kỳ quyết định nào của video ngoại trừ tổng thời lượng.

## Ranh giới tính phí thực sự nằm ở đâu

Các bước 1, 2 và các thao tác tải tệp lên đều miễn phí. Các bước 3 đến 6 là bốn lệnh gọi trả phí, và lời bình dẫn tới video, nên đây là một công việc trọn gói: một thẻ sản xuất hiển thị trước bước 3 sẽ liệt kê cả bốn lệnh này cùng đơn giá trực tiếp, tổng chi phí ước tính, và thời lượng, độ phân giải, tỷ lệ khung hình trên thẻ trực tiếp của video
([báo giá toàn bộ công việc](price-a-whole-job.md)).

Người dùng nắm được toàn bộ mức giá khi vẫn còn kịp để lược bỏ một sản phẩm bàn giao. Việc phát hiện ra giá video sau khi đã trả tiền cho lời bình và cả hai ảnh tĩnh là một tình huống trao đổi tệ hơn nhiều.

## Những gì được truyền qua các bước, và những gì không được phép

**Được truyền tiếp:** nội dung chữ đã duyệt của thương hiệu, hai khung hình đích, các yếu tố bắt buộc phải giữ lại của sản phẩm và nhà sáng lập, khung hình 9:16 đã được chấp nhận từ bước 4 sang bước 6, và thành phẩm lời bình từ bước 3 sang bước 6.

**Không được truyền tiếp:** một `client_request_id`. Mỗi bước 3, 4, 5 và 6 là một thao tác trả phí hợp lý độc lập với ID ổn định riêng, chỉ được tạo sau khi payload của bước đó đã chốt. Một lần thử lại giống hệt của một bước sẽ giữ nguyên ID của bước đó và payload đã đóng băng chính xác của nó; bất kỳ thay đổi được chấp nhận nào đối với một tham số trả phí đều là công việc mới với một ID mới và một lần xác nhận mới. Dùng lại cùng một ID cho hai bước khác nhau mới là lỗi — chứ không phải việc tạo ID mới cho công việc thực sự đã thay đổi.

**Cũng không được truyền tiếp:** mô hình, định dạng hoặc mức giá đã đọc ở bước 1. Thẻ thông số của lộ trình nào được đọc riêng cho lộ trình đó. Thẻ hình ảnh, thẻ giọng nói và thẻ video là ba thẻ khác nhau.

## Khi một bước trả về kết quả sai

Hãy đưa lỗi về đúng bước sở hữu nó thay vì khởi động lại toàn bộ lượt chạy. Một ảnh tĩnh có sản phẩm bị sai lệch sẽ xử lý bằng một lệnh `beatra.images.edit` trên ảnh đã được chấp nhận, dưới một ID mới và một lần xác nhận mới. Lời bình đọc nghe không ổn sẽ là một lệnh `beatra.speech.synthesize` mới; nó không làm mất hiệu lực của thẻ video đã đọc trước đó. Một lệnh gọi tạo chuyển động trả về lệch khỏi bản yêu cầu sẽ được báo cáo như một kết quả đầu ra, và người dùng quyết định có chi tiền làm lại hay không.

Lỗi duy nhất thực sự buộc phải lập lại kế hoạch là khi thời lượng, định dạng được chấp nhận, hoặc hành vi khung hình đầu ra thay đổi trong khoảng thời gian từ lúc đọc thẻ đến lúc gửi yêu cầu. Hãy đọc lại thẻ và biên tập lại lời bình; đừng cố kéo giãn một payload để khớp với một giả định.

## Cùng cấu trúc đó, cho các bản yêu cầu khác

Quy tắc phụ thuộc có tính tổng quát. Mọi lượt chạy kết thúc bằng video có âm thanh đều phải đọc thẻ thông số video trước và tổng hợp âm thanh sao cho khớp cả thời lượng lẫn các định dạng của nó. Mọi lượt chạy có đầu ra mang khung hình cố định đều phải dựng khung hình mở đầu theo đúng khung hình đó thay vì kỳ vọng lộ trình video sẽ tự cắt lại, đồng thời kiểm tra thẻ thông số để biết khung hình đó hay mô hình sẽ quyết định tỷ lệ đầu ra. Mọi lượt chạy bắt đầu từ tư liệu thực tế đều phải tải tệp lên trước khi lên kế hoạch viết prompt. Mọi lượt chạy có nhiều hơn một giai đoạn trả phí đều phải thông báo toàn bộ bức tranh chi phí một lần từ sớm, thay vì báo từng khoản phí một.

Đối với bản thân các payload yêu cầu, hãy đọc [hình ảnh](images.md),
[video](videos.md), [công thức video](video-recipes.md), [âm nhạc](music.md), và
[giọng nói và âm sắc](speech-and-voices.md). Đối với các dấu hiệu bất thường trong quá trình chạy, hãy đọc
[câu hỏi thường gặp và các phản mẫu](faq.md).
