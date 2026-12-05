# Công thức video

Sử dụng các mô hình, ràng buộc và mức giá hiện hành từ `beatra.models.list` cùng payload capability cho công cụ của công thức này (xem [videos](videos.md)). Đảm bảo toàn bộ payload được chấp nhận, điền thời lượng ngắn nhất được chấp nhận (giữ nguyên các quy tắc dẫn dắt bằng âm thanh và kéo dài), và hiển thị thẻ sản xuất sáu trường từ hướng dẫn chính trước khi tạo `client_request_id` hoặc gửi `beatra.videos.generate`, `beatra.videos.animate`, `beatra.videos.interpolate`, `beatra.videos.generate_from_references`, `beatra.videos.edit`, hoặc `beatra.videos.extend`. Đưa các thông số thực tế của tuyến (route) này vào thẻ đó: công cụ đang được gọi, cùng thời lượng, độ phân giải và tỷ lệ khung hình đọc từ thẻ trực tiếp bên cạnh ước tính tạm tính. “Tạo clip đi” không phải là sự phê duyệt. Các giá trị `duration` và `resolution` ví dụ bên dưới chỉ là giá trị giữ chỗ; hãy thay thế chúng bằng thời lượng ngắn nhất được chấp nhận và độ phân giải thấp nhất được chấp nhận trừ khi người dùng nêu rõ mức cao hơn. Sau khi được xác nhận, hãy tạo một `client_request_id` dạng chuỗi mờ (opaque), gọi công cụ tính phí đã chọn đúng một lần và thăm dò trạng thái bằng `beatra.tasks.get`.

Đối với tệp phương tiện cục bộ, chỉ sử dụng lệnh tải lên chuyên dụng đi kèm sẵn. Lệnh này xác thực quyền cấp `beatra.assets.upload` và tự hoàn tất quá trình tải lên bên trong:

```bash
python3 scripts/mcp_client.py upload ./input.png --mime-type image/png
```

Lệnh trả về một tham chiếu phương tiện chẳng hạn như
`{"type":"artifact","artifact_id":"art_..."}`.
Không thay thế lệnh này bằng một lệnh gọi công cụ thô thông thường, HTTP của máy chủ, hoặc một chuỗi cấp quyền và PUT viết thủ công.

## Tạo video từ văn bản

Gọi `beatra.videos.generate`:

```json
{
  "prompt": "A slow dolly toward a ceramic cup in warm window light",
  "model": "auto",
  "resolution": "720p",
  "aspect_ratio": "16:9",
  "duration": 6,
  "client_request_id": "vid-text-opaque-1"
}
```

## Tạo chuyển động từ một ảnh mở đầu

Gọi `beatra.videos.animate`:

```json
{
  "prompt": "The subject looks toward camera while the camera eases forward",
  "image": { "type": "artifact", "artifact_id": "art_first" },
  "resolution": "720p",
  "client_request_id": "vid-animate-opaque-1"
}
```

Quyết định `aspect_ratio` theo bước 5 của công thức người dẫn chương trình bên dưới. Cùng một quy tắc đó chi phối tuyến này, và trên tuyến này không có cơ chế nào khác bảo vệ bạn khỏi sai sót đó: đó là sự khác biệt giữa một clip giữ nguyên hình dạng khung hình mở đầu và một clip bị ép về tỷ lệ mặc định của mô hình.

Các tùy chọn điều khiển không bắt buộc sẽ thu hẹp phạm vi mô hình khả dụng trước khi thực hiện bất kỳ tác dụng nào khác. `duration: "auto"` và `return_last_frame` đều chỉ được chấp nhận bởi một phần danh mục mô hình, vì vậy việc thêm một trong hai tùy chọn sẽ làm thay đổi tập mô hình mà `auto` có thể chọn, và do đó làm thay đổi quy tắc hình dạng áp dụng cho yêu cầu bạn vừa sửa. Chỉ thêm chúng khi thẻ trực tiếp liệt kê chúng cho mô hình bạn muốn, và đọc lại quy tắc hình dạng khi bạn thêm vào.

Chỉ thêm `driving_audio` khi bước khám phá cho biết mô hình đã chọn hỗ trợ đầu vào đó.

## Tạo chân dung biết nói: clip người dẫn chương trình và nhân vật số

Clip người dẫn chương trình đang nói, thuyết trình bằng lời nói, hoặc nhân vật số không phải là một công cụ riêng biệt. Đó là `beatra.videos.animate` với ảnh chân dung làm `image` và lời thoại làm `driving_audio`, khiến yêu cầu được dẫn dắt bởi âm thanh: âm thanh quyết định thời lượng. Thứ tự thực hiện rất quan trọng, vì tuyến video ràng buộc phần âm thanh mà bạn sắp phải trả phí để tạo.

1. Trước khi thực hiện bất kỳ lệnh tạo giọng nói trả phí nào, hãy gọi `beatra.models.list` với `{"capability":"image_to_video"}` và xác nhận một thẻ hiện hành chấp nhận `[image, driving_audio]`. So sánh kiểu MIME thực tế, chiều rộng và chiều cao, tỷ lệ khung hình, kích thước byte, và sự hiện diện của kênh alpha của ảnh chân dung với mọi ràng buộc hình ảnh được công bố. Ảnh PNG trong suốt là định dạng ảnh chân dung rất phổ biến và cũng là nguyên nhân bị từ chối phổ biến.
2. Chọn một định dạng đầu ra mà cả hai thẻ đều chấp nhận. Một định dạng mà thẻ giọng nói cung cấp không tự động là định dạng mà thẻ video chấp nhận, vì vậy hãy đọc cả hai trước khi tổng hợp giọng nói. Nếu người dùng yêu cầu một định dạng mà tuyến video từ chối, hãy thông báo trước bất kỳ lệnh gọi trả phí nào và để họ chọn; tuyệt đối không âm thầm tự chuyển đổi định dạng. Kiểm tra độ dài trước khi trả phí, không phải sau đó. Ràng buộc của âm thanh dẫn động và các thời lượng video được chấp nhận là hai giới hạn khác nhau, trong đó giới hạn âm thanh thoáng hơn, nên một kịch bản có thể hợp lệ về mặt âm thanh nhưng lại không có thời lượng video nào chứa hết được. Ước tính độ dài khi đọc thành tiếng của kịch bản và xác nhận tuyến chấp nhận một thời lượng bằng hoặc lớn hơn mức đó. Nếu không, hãy rút ngắn kịch bản hoặc chia nhỏ phần đọc trước khi tổng hợp. Cả hai lượt đọc thẻ miễn phí đều hoàn tất ở bước này, vì vậy hãy báo toàn bộ các xung đột phát hiện được — định dạng, độ dài đọc thành tiếng, và độ tương thích của ảnh chân dung — cho người dùng trong cùng một tin nhắn thay vì báo lẻ tẻ từng lỗi một.
3. Tổng hợp giọng nói bằng `beatra.speech.synthesize`, sau đó đọc thời lượng, kiểu MIME, và kích thước thực tế của tệp âm thanh trả về thay vì dùng lại các giá trị đã yêu cầu. Trao cho người dùng tệp âm thanh kèm các thông số thực tế đó và cơ hội từ chối trước giai đoạn tạo video; bản xem trước kịch bản không phải là bước duyệt âm thanh. Nói rõ khi máy chủ không thể phát tệp, và không chặn quy trình chờ duyệt nếu môi trường không thể phát lại. Thẻ toàn bộ tác vụ đã hiển thị trước bước này đã bao gồm phần video; nếu người dùng từ chối phần thuyết minh, hãy dừng lại trước khi gọi công cụ tạo video.
4. Đọc lại các thẻ `image_to_video` để đối chiếu với các thông số âm thanh thực tế đó, đồng thời kiểm tra lại các thông số ảnh chân dung với thẻ hiện hành. Âm thanh phải vượt qua mức tối thiểu hiện hành và phải vừa với một thời lượng mà tuyến có thể chứa. Chọn thời lượng được chấp nhận nhỏ nhất nhưng lớn hơn hoặc bằng độ dài giọng nói thực tế để không bị cắt mất chữ, và không chèn thêm khoảng lặng. Một đoạn thuyết minh có thời lượng lẻ có thể để lại một đoạn đuôi giữ khung hình ngắn ở cuối, vì vậy hãy thông báo rõ điều này và kiểm tra phần kết thúc.
5. Quyết định `aspect_ratio` dựa trên thẻ, không dựa trên quy tắc suy đoán. Trên `image_to_video`, hầu hết các mô hình suy ra hình dạng đầu ra từ khung hình và từ chối thẳng nếu truyền `aspect_ratio` tường minh. Một số ít mô hình lại lấy hình dạng từ yêu cầu và tự quay về tỷ lệ mặc định riêng nếu bỏ trống, nên ảnh chân dung đưa vào các mô hình này sẽ trả về theo tỷ lệ mặc định đó thay vì giữ đúng hình dạng của ảnh. Thẻ thông số giúp phân biệt điều này: khi thẻ công bố danh sách `aspect_ratios`, mô hình đó quyết định hình dạng từ tham số và bạn phải nêu rõ tỷ lệ mong muốn; khi thẻ không công bố danh sách như vậy, hãy bỏ trống `aspect_ratio` để khung hình gốc quyết định. Để đảm bảo hình dạng đầu ra chính xác trên mô hình có công bố danh sách, hãy truyền một tỷ lệ được hỗ trợ một cách tường minh — đọc [điều khiển video](video-controls.md) để biết `adaptive` cam kết và không cam kết những gì trước khi dùng đến — và đọc lại `videos[].width` cùng `videos[].height` trả về thay vì tự suy đoán; cả hai trường này chỉ mang tính hỗ trợ (best-effort), nên giá trị bị thiếu đồng nghĩa với chưa xác định chứ không phải lỗi. Không coi tỷ lệ khung hình mặc định được công bố là bằng chứng cho một trong hai hành vi trên; các mô hình bỏ qua tham số này cũng công bố giá trị mặc định. Khi đầu ra đích cần một hình dạng mà khung hình hiện tại không có, hãy chuẩn bị một khung hình đầu tiên đã được bố cục sẵn cho hình dạng đó.

Gọi `beatra.videos.animate`:

```json
{
  "image": { "type": "artifact", "artifact_id": "art_portrait" },
  "driving_audio": { "type": "artifact", "artifact_id": "art_speech" },
  "prompt": "A restrained presenter delivery with steady eye line and a stable camera",
  "duration": 8,
  "client_request_id": "vid-presenter-opaque-1"
}
```

Việc phê duyệt lời thuyết minh không đồng nghĩa với việc cấp phép gọi công cụ tạo video, và việc thay thế lời thuyết minh là một tác vụ trả phí mới với âm thanh mới, thẻ sản xuất mới, và một `client_request_id` mới. Hãy coi danh tính, trang phục, và bối cảnh là những yếu tố bắt buộc phải giữ nguyên và kiểm tra kết quả để phát hiện sự sai lệch (drift) thay vì hứa hẹn bảo toàn chính xác tuyệt đối hay khớp khẩu hình hoàn hảo.

## Tạo video hướng tới khung hình cuối bắt buộc

Gọi `beatra.videos.interpolate`:

```json
{
  "prompt": "The product rises and rotates smoothly between the two views",
  "first_frame": { "type": "artifact", "artifact_id": "art_start" },
  "last_frame": { "type": "artifact", "artifact_id": "art_end" },
  "resolution": "720p",
  "duration": 6,
  "client_request_id": "vid-frames-opaque-1"
}
```

`last_frame` là bắt buộc. Bỏ qua `first_frame` khi thẻ mô hình trực tiếp đã chọn chấp nhận chế độ tạo video chỉ từ khung hình cuối.

## Tạo video từ các tham chiếu đa phương thức

Gọi `beatra.videos.generate_from_references`:

```json
{
  "prompt": "Video 1 presents Image 1 in a bright studio while preserving the music rhythm",
  "references": [
    {
      "kind": "image",
      "media": { "type": "artifact", "artifact_id": "art_product" }
    },
    {
      "kind": "video",
      "media": { "type": "artifact", "artifact_id": "art_presenter_video" }
    },
    {
      "kind": "audio",
      "media": { "type": "artifact", "artifact_id": "art_music" }
    }
  ],
  "resolution": "720p",
  "aspect_ratio": "adaptive",
  "duration": 6,
  "client_request_id": "vid-refs-opaque-1"
}
```

Sử dụng `animate` thay thế nếu một hình ảnh bắt buộc phải là khung hình mở đầu chính xác.

## Chỉnh sửa một clip hiện có

Gọi `beatra.videos.edit`:

```json
{
  "source_video": { "type": "artifact", "artifact_id": "art_source_video" },
  "instruction": "Replace the cup with the blue bottle in Image 1 and keep the camera move",
  "references": [
    {
      "kind": "image",
      "media": { "type": "artifact", "artifact_id": "art_blue_bottle" }
    }
  ],
  "model": "auto",
  "resolution": "1080p",
  "duration": 8,
  "client_request_id": "vid-edit-opaque-1"
}
```

## Kéo dài tiếp nối sau một clip

Gọi `beatra.videos.extend`:

```json
{
  "video": { "type": "artifact", "artifact_id": "art_source_clip" },
  "direction": "after",
  "instruction": "Continue the camera move until the train enters the tunnel",
  "resolution": "720p",
  "duration": 12,
  "client_request_id": "vid-extend-after-opaque-1"
}
```

Đối với cảnh quay nối trước một clip, hãy sử dụng cùng trường `video` với `direction: "before"`. Không sử dụng `last_frame` khi kéo dài; việc tạo video nối chặt chẽ giữa hai khung hình thuộc về `interpolate`.
