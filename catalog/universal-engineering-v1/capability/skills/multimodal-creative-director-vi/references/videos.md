# Video

Chọn chính xác một hành động video dựa trên sự chuyển đổi mà người dùng muốn.

- Dùng `beatra.videos.generate` để tạo video từ văn bản mà không cần nguồn hình ảnh bắt buộc.
- Dùng `beatra.videos.enhance_prompt` để tạo prompt sản xuất chỉ gồm văn bản từ bản tóm tắt sáng tạo và ngữ cảnh đa phương thức tùy chọn trước một yêu cầu video riêng biệt.
- Dùng `beatra.videos.animate` khi một hình ảnh phải là khung hình mở đầu.
- Dùng `beatra.videos.interpolate` khi một hình ảnh cuối cố định xác định đích đến; thêm một hình ảnh đầu cố định khi cả hai ranh giới đều quan trọng.
- Dùng `beatra.videos.generate_from_references` khi các phương tiện hình ảnh, video hoặc âm thanh theo thứ tự đóng vai trò định hướng cho một video mới mà không phải là điểm đầu/cuối cố định.
- Dùng `beatra.videos.edit` để thay đổi nội dung hoặc phong cách của một video hiện có.
- Dùng `beatra.videos.extend` để tạo cảnh quay ngay trước hoặc sau một clip nguồn.
- Dùng `beatra.videos.compose` để ghép 1–12 video clip của chính tài khoản đó thành một tệp MP4 (`canvas`: `9:16`, `16:9`, `1:1`, `3:4`) với `narration` tùy chọn, `music` tự động giảm âm lượng nền (`{source, volume}`), và tối đa 200 `subtitles` gắn cứng vào video (`{start, end, text <= 80}`). Mỗi clip chỉ giữ lại âm thanh đã cắt tỉa của riêng nó khi `keep_audio: true` (ví dụ: một cảnh người dẫn chương trình khớp khẩu hình); các clip khác sẽ bị tắt tiếng. Truy vấn `{"capability": "video_compose"}` trên `beatra.models.list` để lấy báo giá trực tiếp.
- Dùng **`beatra.avatars.list`** miễn phí trước các lượt chạy người dẫn chương trình nói chuyện để kiểm tra các ảnh chân dung đã lưu (`image.artifact_id` và `voice_id` đi kèm, mặc định xếp đầu tiên) nhằm giúp khách hàng quay lại không cần tải lên lại ảnh chân dung của họ. Dùng **`beatra.avatars.save`** miễn phí để lưu một `artifact_id` đã tải lên hoặc đã tạo (`display_name`, `purpose` tùy chọn, `voice_id` tùy chọn, `make_default`) CHỈ sau khi người dùng đồng ý lưu và xác nhận sự đồng thuận về ảnh chân dung (`consent_attested: true`, `consent_subject`: `"self"` hoặc `"authorized_other"`).

Các thao tác này không thể thay thế cho nhau. Chỉnh sửa biến đổi nội dung nguồn; mở rộng thêm cảnh quay ngay trước hoặc sau một clip nguồn; tạo từ tham chiếu dùng phương tiện làm định hướng. Một hình ảnh mở đầu cố định thuộc về `animate`, và một hình ảnh cuối cố định bắt buộc thuộc về `interpolate`.

Sau khi chọn hành động, hãy nạp [điều khiển video](video-controls.md). Nạp [công thức video](video-recipes.md) khi xây dựng payload. Gọi `beatra.models.list` cho capability đã chọn trước khi nêu tính tương thích, thời lượng, độ phân giải hoặc ước tính dạng số:

```bash
python3 scripts/mcp_client.py call beatra.models.list
```

```json
{"capability": "text_to_video"}
```

Sao chép giá trị khớp với hành động vừa chọn từ [mô hình](models.md). Đối chiếu chấp nhận toàn bộ payload với một thẻ hiện hành. Ghi thời lượng số nguyên ngắn nhất được chấp nhận, trừ khi tuyến xử lý dẫn dắt bởi âm thanh hoặc là thao tác mở rộng mà `duration` là độ dài trả về cuối cùng và phải vượt quá nguồn đáng tin cậy. Sử dụng độ phân giải thấp nhất được chấp nhận, trừ khi người dùng chỉ định mức cao hơn.

Khi yêu cầu được dẫn dắt bằng văn bản và không có ảnh tĩnh dùng được, giai đoạn trả phí đầu tiên là `beatra.videos.enhance_prompt` hoặc một khung hình chính từ `beatra.images.generate`. Phần bàn giao tặng kèm đó không cấp quyền cho bất kỳ lệnh gọi video nào sau này.

Tải lên phương tiện cục bộ trước khi tạo. Bỏ qua `model` trừ khi người dùng yêu cầu rõ ràng một mô hình cụ thể. Không bao giờ âm thầm thay thế một mô hình cụ thể. Trước khi gọi `beatra.videos.generate`, `beatra.videos.animate`, `beatra.videos.interpolate`, `beatra.videos.generate_from_references`, `beatra.videos.edit`, `beatra.videos.extend` hoặc `beatra.videos.compose`, hãy hiển thị thẻ sản xuất sáu trường từ hướng dẫn chính và chờ câu trả lời của người dùng. Đưa các thông số thực tế riêng của tuyến này vào thẻ đó: công cụ đang được gọi, cùng với thời lượng, độ phân giải và tỷ lệ khung hình đọc từ thẻ trực tiếp bên cạnh ước tính tạm thời. Việc lập kế hoạch, so sánh, hoặc câu nói “tạo clip đi” không phải là sự phê duyệt; chỉ việc phê duyệt thẻ mới là phê duyệt. Bất kỳ thay đổi nào đối với mô hình, phương tiện, chỉ dẫn, prompt, độ phân giải, tỷ lệ, thời lượng hoặc điều khiển tùy chọn đều tạo ra một yêu cầu logic mới, một thẻ mới và một `client_request_id` mới. Khi gặp `insufficient_balance`, hãy chuyển tiếp nguyên văn thông báo trả về, giữ chính xác URL nạp tiền đi kèm, và chỉ thử lại cùng ID đã đóng băng đó sau khi người dùng thông báo rằng họ đã nạp tiền.

Khi một lệnh gọi tạo bị từ chối, hãy giữ nguyên toàn bộ lỗi có cấu trúc. Dùng `param` để định vị trường bị lỗi và `details.candidate_failures[].code` để phân biệt sự không tương thích về độ phân giải, thời lượng, tỷ lệ khung hình, phương tiện, tuyến xử lý hoặc điều khiển tùy chọn. Thay đổi yêu cầu trước khi thử lại đối với một lỗi không thể thử lại.

Khi quá trình thăm dò trạng thái kết thúc với `status: "failed"`, hãy giữ nguyên toàn bộ `Task.error`, bao gồm `code`, `type`, `message`, `retryable`, `param`, `details` và `request_id`. `model_output_invalid` có nghĩa là tạo phẩm được sinh ra không thể tải xuống sau ba lần thử; hãy báo cáo lỗi này vì không có tạo phẩm kết quả nào để bàn giao.

```bash
python3 scripts/mcp_client.py call beatra.videos.compose
```

```json
{
  "clips": [
    {
      "source": {"type": "artifact", "artifact_id": "art_clip_1"},
      "keep_audio": true
    }
  ],
  "narration": {"type": "artifact", "artifact_id": "art_voice_1"},
  "canvas": "9:16",
  "client_request_id": "compose-opaque-1"
}
```

Các clip tắt tiếng kèm lời thuyết minh và nhạc nền:

```json
{
  "clips": [
    {"source": {"type": "artifact", "artifact_id": "art_clip_1"}},
    {"source": {"type": "artifact", "artifact_id": "art_clip_2"}, "start": 0.5, "end": 5}
  ],
  "narration": {"type": "artifact", "artifact_id": "art_voice_1"},
  "music": {"source": {"type": "artifact", "artifact_id": "art_song_1"}, "volume": 0.2},
  "canvas": "9:16",
  "client_request_id": "compose-opaque-2"
}
```

Âm nhạc tự động giảm nhỏ dưới giọng nói và nhỏ dần rồi tắt ở cuối video. Lời thuyết minh không được dài hơn thời lượng các clip. Việc ghép nối và thẻ của nó tuân theo [giao một tệp](deliver-one-file.md).
