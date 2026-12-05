# Hình ảnh

Chọn một ý định trước khi xây dựng các tham số:

1. Không có ảnh nguồn: sử dụng `beatra.images.generate`.
2. Ảnh hiện có định hướng cho một bố cục mới: sử dụng `beatra.images.transform`.
3. Giữ nguyên ảnh nền và chỉnh sửa trên đó: sử dụng `beatra.images.edit`.

Beatra MCP đã xác thực là hợp đồng thực thi hình ảnh. Chạy các công cụ hình ảnh thông qua `scripts/mcp_client.py` đi kèm trong Skill giống như mọi công cụ Beatra khác.

Các payload ví dụ dưới đây sử dụng prompt giữ chỗ, ID artifact và giá trị canvas minh họa. Hãy thay thế chúng bằng yêu cầu đã được tiếp nhận; bỏ qua `model` trừ khi người dùng chỉ định tên cụ thể.

## Tạo ảnh từ văn bản

Sử dụng `beatra.images.generate` khi không có ảnh nguồn. Chuyển đổi chủ thể, bối cảnh, bố cục, phong cách và các ràng buộc được yêu cầu thành một prompt mạch lạc. Bỏ qua `model`, hoặc dùng `model: "auto"`, trừ khi người dùng chọn tường minh một mô hình.

```json
{
  "prompt": "A ceramic cup on a walnut desk in warm window light",
  "count": 1,
  "canvas": { "type": "preset", "tier": "2K", "aspect": "16:9" },
  "client_request_id": "img-generate-opaque-1"
}
```

## Chuyển đổi từ các ảnh tham chiếu theo thứ tự

Sử dụng `beatra.images.transform` khi có từ một đến bốn ảnh đầu vào theo thứ tự dùng để định hướng cho một bố cục mới. Tải lên các tệp đầu vào cục bộ một lần và tái sử dụng từng ID artifact. Mô tả cả thay đổi dự kiến lẫn các đặc điểm phải giữ được khả năng nhận diện. Một canvas thiết lập sẵn với `aspect: "source"` sẽ theo tỷ lệ của ảnh cuối cùng.

```json
{
  "prompt": "Place the product from the first image into the lit studio scene from the second, keeping the label legible",
  "images": [
    { "type": "artifact", "artifact_id": "art_product" },
    { "type": "artifact", "artifact_id": "art_scene" }
  ],
  "canvas": { "type": "preset", "tier": "2K", "aspect": "source" },
  "count": 1,
  "client_request_id": "img-transform-opaque-1"
}
```

`images` là một mảng có thứ tự gồm các đối tượng tham chiếu, không bao giờ là một chuỗi trần hay đường dẫn cục bộ. Mỗi phần tử là `{"type":"artifact","artifact_id":"..."}` từ lệnh tải lên đi kèm, `{"type":"url","url":"..."}`, hoặc `{"type":"data_uri","data":"..."}` — lưu ý rằng khóa cho data URI là `data`, không phải `data_uri`.

## Chỉnh sửa ảnh nền

Sử dụng `beatra.images.edit` với từ một đến bốn ảnh đầu vào theo thứ tự khi ảnh đầu tiên phải được giữ làm ảnh nền. Các ảnh phía sau là tham chiếu tùy chọn. Một canvas thiết lập sẵn với `aspect: "source"` sẽ theo tỷ lệ của ảnh đầu tiên.

Chỉ sử dụng `edit_regions` cho các chỉnh sửa giới hạn theo vùng. Mỗi vùng là một hình chữ nhật được chuẩn hóa với `image_index`, `x`, `y`, `width` và `height` có giá trị từ 0 đến 1. Vùng này phải nằm gọn bên trong ảnh tương ứng, và mỗi ảnh đầu vào chấp nhận tối đa hai vùng. Bỏ qua các vùng này nếu chỉnh sửa toàn bộ ảnh.

```json
{
  "prompt": "Remove the passer-by on the left and keep everything else unchanged",
  "images": [{ "type": "artifact", "artifact_id": "art_base" }],
  "edit_regions": [
    { "image_index": 0, "x": 0.02, "y": 0.35, "width": 0.22, "height": 0.5 }
  ],
  "client_request_id": "img-edit-opaque-1"
}
```

## Giá trị mặc định và giới hạn công khai

- Cả ba công cụ đều yêu cầu từ một đến bốn ảnh đầu ra; giá trị `count` mặc định là 1.
- Tạo ảnh và chuyển đổi mặc định dùng canvas 2K 16:9. Chỉnh sửa mặc định dùng canvas 2K theo tỷ lệ khung hình của ảnh nền.
- `tier` thiết lập sẵn có giá trị là `1K`, `2K` hoặc `4K`, viết hoa. `aspect: "source"` chỉ được chấp nhận cho chuyển đổi và chỉnh sửa; tạo ảnh không có ảnh nguồn nên sẽ từ chối giá trị này.
- `output_relationship` mặc định là `independent` ở những nơi có hỗ trợ.
- Nếu bỏ qua `seed`, giá trị sẽ được chọn ngẫu nhiên.
- `enhance_prompt` và `reasoning` thuộc về các họ mô hình hình ảnh khác nhau, vì vậy hãy đọc thẻ giao diện của mô hình đã chọn thay vì mặc định rằng một trong hai tồn tại. Ở nơi thẻ liệt kê `enhance_prompt`, việc bỏ qua hoặc gửi giá trị null sẽ gửi prompt đúng như nguyên văn đã viết, và một giá trị boolean tường minh cũng sẽ ràng buộc điều kiện đủ của mô hình. Ở nơi thẻ liệt kê `reasoning`, việc bỏ qua hoặc gửi giá trị null sẽ giữ nguyên giá trị mặc định được tài liệu hóa của mô hình đó.
- Giới hạn công khai vẫn là bốn ngay cả khi một mô hình cụ thể có thể công bố mức đầu vào tối đa thấp hơn. Một mô hình chỉ định tường minh nhưng không tương thích sẽ thất bại; `auto` có thể chọn một mô hình đủ điều kiện. Các đầu vào không bao giờ bị âm thầm lược bỏ hay gộp lại.

Hãy xem mô hình được chỉ định tường minh như một cam kết tương thích: từ chối các số lượng đầu vào hoặc tùy chọn điều khiển không được hỗ trợ thay vì tự ý thay đổi yêu cầu.

Khi trích dẫn mô hình trực tiếp, tùy chọn điều khiển, canvas, khả năng tương thích hoặc chi phí, hãy gọi `beatra.models.list` cho công cụ hình ảnh đã chọn:

```bash
python3 scripts/mcp_client.py call beatra.models.list
```

```json
{"capability": "text_to_image"}
```

Đối với chuyển đổi, sử dụng `{"capability":"image_to_image"}`; đối với chỉnh sửa, sử dụng `{"capability":"image_edit"}`. Sao chép giá trị tương ứng từ [models](models.md). Thẻ giao diện được trả về là dữ liệu chuẩn xác hiện hành. Không tự bịa ra tùy chọn điều khiển hoặc âm thầm xóa bỏ một tùy chọn mà mô hình đã chọn không thể đáp ứng.

## Giá, gửi yêu cầu và khôi phục

Giá hình ảnh được tính bằng số credit nguyên cho mỗi ảnh thành công. Truy vấn `beatra.models.list` với cùng năng lực tương ứng đó để lấy `pricing.options` trực tiếp, công thức ước tính và cơ sở tính phí. Chỉ khớp một tùy chọn khi mọi mục trong `dimensions` của nó phù hợp với yêu cầu đã được tiếp nhận; một đối tượng dimensions rỗng là tùy chọn mặc định.
Đối với canvas thiết lập sẵn, cấp độ (`tier`) của nó cung cấp chiều `resolution`. Nếu một canvas đích hoặc định tuyến `auto` phụ thuộc yêu cầu không xác định được duy nhất một tùy chọn, không được tự bịa ra một cấp độ: hãy hiển thị khoảng giá trực tiếp và sử dụng tùy chọn đủ điều kiện cao nhất làm mức trần phê duyệt. Chỉ nhân `unit_credits` đã chọn với số lượng ảnh đầu ra được yêu cầu. Số lượng ảnh nguồn không phải là hệ số nhân tính phí cho khách hàng. Khoản phí cuối cùng sử dụng số lượng ảnh đã lưu bền vững thành công, do đó kết quả đa đầu ra thành công một phần sẽ không bị tính phí như thể mọi ảnh yêu cầu đều thành công.

Tạo một `client_request_id` dạng chuỗi mờ (opaque) sau khi các tham số đã chốt và gửi đúng một lần. Thăm dò tác vụ được trả về bằng `beatra.tasks.get`; `queued` và `running` không phải là lỗi. Nếu phản hồi tạo tác vụ bị thất lạc, hãy thực hiện gửi lại giống hệt với cùng ID đó. Bất kỳ thay đổi nào về prompt, ảnh, mô hình hoặc tùy chọn điều khiển đều cần một ID mới. Một lượt chỉnh sửa tiếp theo là một công việc mới ngay cả khi nó tái sử dụng một artifact trước đó.
