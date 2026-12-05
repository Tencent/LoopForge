# Âm nhạc

Sử dụng `beatra.music.generate` để tạo bài hát có lời, bản nhạc không lời, hoặc bản nhạc mới được định hướng theo âm thanh tham chiếu.

- Đối với bản nhạc không lời, hãy đưa thể loại, tâm trạng, cảm giác nhịp độ, nhạc cụ phối khí, cấu trúc và mục đích sử dụng vào prompt. Không truyền lời bài hát.
- Khi người dùng cung cấp lời bài hát, hãy giữ nguyên chính xác nội dung đó trừ khi họ yêu cầu viết mới hoặc chỉnh sửa. Sử dụng prompt để chỉ đạo phần âm nhạc và giọng hát.
- Đối với tác vụ có âm thanh tham chiếu, hãy nêu rõ những đặc tính âm nhạc nào cần định hướng cho kết quả mới. Không hứa hẹn sẽ bảo toàn chính xác giai điệu, giọng hát, bản sắc hoặc bản phối.
- Hãy gọi tên các đặc tính âm nhạc, không nêu tên nghệ sĩ thu âm. Khi nhà cung cấp nhạc gắn cờ một prompt, thẻ (tag) hoặc lời bài hát vì nêu tên nghệ sĩ có thật, hệ thống sẽ trả về tác vụ kết thúc ở trạng thái `safety_rejected`; số credit trả trước sẽ được hoàn lại, nhưng lượt tạo đó bị lãng phí. Khi người dùng nêu tên một nghệ sĩ làm tham chiếu, hãy giữ đúng ý định của họ và mô tả những yếu tố họ đang hướng tới — thể loại, thời kỳ, cảm giác nhịp độ, nhạc cụ phối khí, chất giọng, phong cách sản xuất — thay vì truyền thẳng tên nghệ sĩ đó. Hãy thông báo với người dùng một lần rằng tham chiếu đã được diễn đạt thành các đặc tính âm nhạc, để họ biết nội dung thực sự đã được gửi đi.

Bỏ qua `model` trừ khi người dùng chủ động chọn một mô hình cụ thể. Chỉ sử dụng `beatra.models.list` khi khả năng tương thích hiện tại, các tùy chọn điều khiển được hỗ trợ, ràng buộc hoặc giá cả là yếu tố quan trọng:

```bash
python3 scripts/mcp_client.py call beatra.models.list
```

```json
{"capability": "text_to_music"}
```

Đối với bản nhạc được định hướng theo âm thanh tham chiếu, hãy dùng `{"capability":"reference_audio_to_music"}`. Các tùy chọn dành riêng cho từng mô hình chỉ được chấp nhận khi thẻ giao diện trả về có ghi nhận chúng; tuyệt đối không chuyển tùy chọn giữa các họ mô hình hoặc âm thầm bỏ qua một tùy chọn.

Đối với tệp tham chiếu cục bộ, chỉ sử dụng:

```text
python3 scripts/mcp_client.py upload <path> --mime-type <type>
```

Sử dụng artifact trả về làm `reference_audio`. Không gọi thủ công quyền cấp phép tải lên thô, không dùng HTTP của máy chủ lưu trữ, hoặc gửi đường dẫn cục bộ. Tuân thủ giới hạn tải lên chung là 100 MB cùng với bất kỳ giới hạn hiện tại nào thấp hơn dành riêng cho mô hình.

Tuyến MCP tạo nhạc tích hợp sẵn không chấp nhận các trường chỉ dành cho REST như `callback_url`, `callback_signing_key_id` hoặc `metadata`. Không thêm các trường này hoặc sử dụng phương thức truyền tải khác để lấy chúng.

Một bản nhạc có hát cần có `prompt`, `lyrics`, `title` và một `client_request_id` ổn định. `title` không còn là tùy chọn ngay khi lời bài hát được cung cấp.

```bash
python3 scripts/mcp_client.py call beatra.music.generate
```

```json
{
  "prompt": "Warm indie folk, fingerpicked guitar, unhurried, for a family photo montage",
  "lyrics": "Morning finds the window first\nand waits there while we wake",
  "title": "Morning Finds the Window",
  "client_request_id": "music-sung-opaque-1"
}
```

Nhạc cho video hoặc một khung thời lượng cố định cần được yêu cầu đúng theo độ dài đó. Nếu không có `duration_seconds`, bản nhạc sẽ dài khoảng ba phút, và khi ghép vào một đoạn clip 15 giây thì chỉ giữ lại phần mở đầu. Hãy gửi `duration_seconds` gần với độ dài của video: một bản nhạc nền không lời cho quảng cáo 15 giây cần truyền `15` kèm `duration_fit: "exact"`; một bản nhạc có hát cần từ 30 giây trở lên để đủ chỗ cho lời bài hát, do đó khi ghép dưới video ngắn hơn 30 giây thì chỉ phần mở đầu được phát: hãy nói rõ điều này, hoặc gợi ý dùng nhạc không lời. Thao tác ghép đã tự động làm nhỏ dần âm lượng nhạc ở cuối video, nên nhạc nền dài hơn một chút vẫn ổn. Các quy tắc và giới hạn nằm trong phần thời lượng của [chỉnh sửa nhạc và âm thanh](music-editing-and-audio.md).

Một bản nhạc không lời sẽ đặt `instrumental` và không gửi lời bài hát; vẫn có thể kèm `title` nếu người dùng đã đặt tên. Lời bài hát và `instrumental: true` loại trừ lẫn nhau, và một yêu cầu chứa cả hai sẽ bị từ chối.

```json
{
  "prompt": "Warm indie folk, fingerpicked guitar, unhurried, for a family photo montage",
  "instrumental": true,
  "client_request_id": "music-instrumental-opaque-1"
}
```

Việc bỏ qua `model` sẽ định tuyến yêu cầu theo chế độ khả chuyển. Tuyến khả chuyển áp dụng các giới hạn riêng cho prompt và lời bài hát — những giới hạn này không được công bố trên bất kỳ thẻ giao diện nào và không phải là giới hạn của mô hình thực tế xử lý yêu cầu; giới hạn trên một thẻ chỉ chi phối đúng mô hình sở hữu thẻ đó, và chỉ có hiệu lực khi tên mô hình đó được chỉ định. Vì vậy, khi prompt hoặc lời bài hát đủ dài đến mức giới hạn có thể gây ảnh hưởng, hãy chỉ định tên mô hình có thẻ cho phép độ dài đó thay vì gửi theo chế độ khả chuyển. Một yêu cầu khả chuyển bị từ chối vì độ dài sẽ nêu rõ giới hạn chính xác đã áp dụng trong thông báo trả về.

Tạo nhạc là một yêu cầu bất đồng bộ có tính phí. Hãy chốt đầy đủ prompt, lời bài hát, trạng thái nhạc không lời, tiêu đề, mô hình, tham chiếu và các tùy chọn mô hình được chấp nhận trước khi tạo `client_request_id` ổn định. Chỉ gửi một lần và theo dõi tiến trình trên cùng một tác vụ đó. Việc thử lại giống hệt nhau sẽ giữ nguyên mọi tham số tạo nhạc đã được xác thực; bất kỳ thay đổi nào được chấp nhận đều là một tác vụ trả phí mới với định danh mới và cần xác nhận mới.

Khi thành công, hãy bàn giao đầy đủ từng đoạn âm thanh trả về theo đúng thứ tự; một lượt tạo thường trả về hai phiên bản của cùng một bài hát, vì vậy hãy báo để người dùng có thể chọn một bản. Bao gồm tiêu đề và lời bài hát trả về (nếu có) cùng từng liên kết âm thanh, thời lượng, định dạng và kích thước (khi được trả về) bằng ngôn ngữ dễ hiểu. Báo cáo số credit đã trừ bằng ngôn ngữ dễ hiểu; giữ lại các artifact ID, chuỗi MIME và mô hình đã phân giải trong phần ghi chú của bạn trừ khi người dùng hỏi. Không tuyên bố rằng bạn đã kiểm tra bố cục, giọng hát, phát âm hoặc bản phối khi môi trường máy chủ không thể phát âm thanh.

## Ca sĩ

Có bốn công cụ giúp duy trì một ca sĩ xuyên suốt nhiều bài hát. Các công cụ này chỉ tồn tại khi lệnh `tools` của client tích hợp sẵn có liệt kê chúng.

- `beatra.music.personas.list` liệt kê các ca sĩ đã lưu trên tài khoản này kèm theo các giá trị `persona_id` của họ.
- `beatra.music.personas.create_from_song` lưu ca sĩ của một bài hát do Beatra tạo ra thành một ca sĩ có thể tái sử dụng (có tính phí, theo thẻ riêng).
- `beatra.music.personas.enroll_voice` tiếp nhận bản thu hát chay của chính người dùng và trả về cụm từ xác minh để người dùng thu âm (miễn phí).
- `beatra.music.personas.verify_voice` kiểm tra bản thu cụm từ xác minh đó của người dùng và kích hoạt một ca sĩ mang chính giọng hát của người dùng (có tính phí, theo thẻ riêng).

Khi người dùng yêu cầu một bài hát bằng chính giọng của họ, hãy sử dụng ca sĩ đã được tạo từ giọng của họ (xem mục "Ca sĩ đã lưu" trong [chỉnh sửa nhạc và âm thanh](music-editing-and-audio.md)); nếu chưa có, hãy tạo mới trước (mục "Ca sĩ từ chính giọng của người dùng"). Các mục đó cũng trình bày cách truyền `persona_id` của một ca sĩ vào `beatra.music.generate`.
