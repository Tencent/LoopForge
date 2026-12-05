# Bàn giao một tệp

Áp dụng quy trình này khi một yêu cầu tạo ra nhiều clip video: một bài học dài hơn một clip avatar nói chuyện, một quảng cáo nhiều cảnh quay, hoặc một video có nhạc nền và lời thuyết minh riêng. Người dùng nhận về một video hoàn chỉnh duy nhất. Các clip thành phần chỉ là tư liệu trung gian.

## Kế hoạch

1. Trước khi thực hiện lệnh gọi trả phí đầu tiên, hãy nêu rõ kế hoạch gồm bao nhiêu clip, tổng thời lượng dự kiến khoảng bao nhiêu giây và xác nhận rằng chúng sẽ được ghép thành một video duy nhất.
2. Đưa bước ghép nối vào cùng thẻ báo giá với các clip (xem [Định giá toàn bộ công việc](price-a-whole-job.md)). Bước ghép nối là một dòng chi phí riêng: đọc giá của nó từ `beatra.models.list` với `{"capability": "video_compose"}`. Bước này có `client_request_id` riêng.
3. Mỗi lần ghép nối chỉ nhận số lượng clip và số giây giới hạn. Số lượng clip tối đa là `maxItems` của `clips` trong schema đầu vào của công cụ; tổng thời lượng cũng bị giới hạn (hiện tại là 120 giây, và thông báo từ chối sẽ nêu rõ giới hạn hiện hành). Một kế hoạch vượt quá các mức này sẽ trở thành nhiều video ghép nối theo đúng thứ tự: hãy nêu rõ có bao nhiêu video trước lệnh gọi trả phí đầu tiên và rằng chúng sẽ là các tệp riêng biệt.

## Ghép nối

Khi tất cả các clip trong kế hoạch đã tạo thành công, hãy gọi `beatra.videos.compose` một lần, với các clip theo đúng thứ tự câu chuyện:

```json
{
  "clips": [
    {"source": {"type": "artifact", "artifact_id": "<clip 1>"}, "end": 11.6, "keep_audio": true},
    {"source": {"type": "artifact", "artifact_id": "<clip 2>"}, "end": 13.2, "keep_audio": true}
  ],
  "canvas": "9:16",
  "client_request_id": "<new opaque id>"
}
```

- `clips[].source` là `{"type":"artifact","artifact_id":"..."}`. Mỗi clip nhận tùy chọn `start` và `end` tính bằng giây. Một clip avatar nói chuyện thường dài hơn phần lời nói của nó: hãy đặt `end` tại điểm kết thúc lời nói (`speech_end_seconds` của phần thuyết minh trong clip đó, cộng thêm khoảng 0.3 giây, nhưng tuyệt đối không vượt quá thời lượng trả về của clip, vốn có thể hơi ngắn hơn thời lượng đã yêu cầu; bước ghép nối sẽ từ chối giá trị `end` vượt quá mức này) để video sau khi ghép không bị khoảng lặng giữa các clip.
- Đặt `keep_audio: true` trên clip khớp khẩu hình hoặc clip có âm thanh riêng quan trọng. Các clip khác sẽ bị tắt tiếng.
- Chỉ thêm `narration` cho giọng đọc chạy đè lên các clip đã tắt tiếng. Nó không được chạy dài hơn các clip, vì vậy hãy tính toán độ dài clip phù hợp với lời thuyết minh trước khi đưa ra thẻ báo giá.
- Chỉ thêm `music` dưới dạng `{"source": {"type": "artifact", "artifact_id": "..."}, "volume": 0.25}` khi đã lên kế hoạch. Nhạc nền tự hạ âm lượng khi có lời nói, dừng ở cuối video và nhỏ dần, nên một bản nhạc dài hơn vẫn ổn. Hãy hạ `volume` (0.1 đến 0.2) khi có người dẫn nói xuyên suốt. Một lần tạo bài hát thường trả về hai phiên bản: dùng phiên bản 1 trừ khi người dùng chọn phiên bản còn lại, và khi bàn giao hãy nêu rõ phiên bản nào nằm dưới video và rằng phiên bản kia vẫn được giữ lại.
- Chỉ thêm `subtitles` (`{start, end, text}`, tối đa 80 ký tự mỗi mục) khi người dùng muốn phụ đề gắn cứng vào hình.
- Phần thuyết minh tạo qua Beatra đi kèm miễn phí các tệp `SRT` và `VTT`. Phần thuyết minh đặt dưới các clip tắt tiếng vốn đã khớp với video sau khi ghép. Phần thuyết minh dẫn dắt từng clip sẽ có một bộ cho mỗi clip: hãy viết một tệp `SRT` và một tệp `VTT` cho toàn bộ video bằng cách giữ lại các dòng phụ đề của từng clip nằm giữa `start` và `end` của nó, sau đó dịch chuyển chúng theo tổng độ dài đã cắt (`end` trừ `start`) của các clip đứng trước nó, trừ đi chính `start` của clip đó.
- Chọn `canvas` khớp với các clip: `9:16`, `16:9`, `1:1`, hoặc `3:4`.

## Bàn giao

Mở đầu bằng video đã ghép, tiếp theo là định dạng, thời lượng, dung lượng và số credit đã trừ, rồi đến các clip dưới dạng liên kết dự phòng. Diễn đạt bằng ngôn ngữ đơn giản; giữ các ID và tên trường trong ghi chú của bạn.

Nếu bước ghép nối thất bại, các clip vẫn còn đó. Hãy cho người dùng biết bằng ngôn ngữ đơn giản lần thử đó đã tốn bao nhiêu chi phí, đúng như phần thanh toán của tác vụ hiển thị; không hứa hẹn hoàn tiền nếu hệ thống không hiển thị. Sửa đúng vấn đề mà thông báo lỗi nêu ra và hỏi trước khi ghép lại; các tham số đã thay đổi sẽ nhận một `client_request_id` mới. Nếu vẫn thất bại, hãy bàn giao các clip theo đúng thứ tự và nêu lý do vì sao chúng tách rời.
