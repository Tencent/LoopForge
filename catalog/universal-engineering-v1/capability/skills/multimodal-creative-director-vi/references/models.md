# Mô hình

Ưu tiên cơ chế định tuyến tự động của Beatra. Bỏ qua `model` hoặc giữ nguyên là `auto`, trừ khi người dùng nêu đích danh một mô hình hoặc yêu cầu chọn, so sánh hay thay đổi mô hình.

Khi việc chọn mô hình quan trọng, hãy gọi `beatra.models.list` với đúng capability tạo sinh tương ứng với công cụ bạn sắp sử dụng. Truyền vào một đối tượng JSON:

```bash
python3 scripts/mcp_client.py call beatra.models.list
```

```json
{"capability": "text_to_image"}
```

Ánh xạ công cụ tiếp theo sang `capability`:

- `beatra.images.generate` → `text_to_image`
- `beatra.images.transform` → `image_to_image`
- `beatra.images.edit` → `image_edit`
- `beatra.videos.generate` → `text_to_video`
- `beatra.videos.animate` → `image_to_video`
- `beatra.videos.generate_from_references` → `reference_to_video`
- `beatra.videos.interpolate` → `frames_to_video`
- `beatra.videos.edit` → `video_edit`
- `beatra.videos.extend` → `video_extend`
- `beatra.videos.compose` → `video_compose`
- `beatra.videos.enhance_prompt` → `video_prompt_enhancement`
- `beatra.music.generate` → `text_to_music` hoặc `reference_audio_to_music`
- `beatra.speech.prepare_script` → `speech_script`
- `beatra.speech.synthesize` → `text_to_speech`
- `beatra.speech.synthesize_dialogue` → `text_to_dialogue`
- `beatra.voices.clone` → `voice_clone`
- `beatra.speech.convert` → `speech_to_speech`
- `beatra.audio.transcribe` → `speech_to_text`
- `beatra.audio.generate_sfx` → `sound_effects`
- `beatra.music.edit` và `beatra.audio.process` → capability của thao tác (`music_*`, `audio_process`, `audio_stem_separation`, `audio_voice_isolation`), được liệt kê trong [chỉnh sửa nhạc và âm thanh](music-editing-and-audio.md) và [giọng nói và âm thanh](speech-and-audio.md)
- `beatra.images.understand` → `image_to_text`
- `beatra.videos.understand` → `video_to_text`

Không gọi với đối tượng rỗng, `capability: "image"` / `"video"`, tên có dấu gạch nối như `voice-clone`, tên công cụ như `videos.animate`, hoặc `capabilities: [...]`. Chỉ trình bày các mô hình có thể chọn được trả về và sử dụng các ràng buộc hiện tại, giá trị mặc định, tổ hợp phương tiện được hỗ trợ và dữ liệu đầu vào tính giá khách hàng của mô hình đó. Tôn trọng lựa chọn tường minh và để bước kiểm tra hợp lệ từ chối tổ hợp không tương thích thay vì âm thầm thay thế bằng mô hình khác.

Mỗi tên điều khiển được trả về là một đường dẫn yêu cầu MCP chính xác. Đường dẫn có dấu chấm đặt tên cho một đối tượng lồng nhau và `[]` đặt tên cho từng phần tử trong mảng, ví dụ `references[].reference_voice`. Không làm phẳng hoặc đổi tên các đường dẫn này.

Đối với các capability hình ảnh, giới hạn đầu vào và đầu ra công khai là bốn. Một mô hình cụ thể có thể công bố mức đầu vào tối đa thấp hơn trong thẻ giao diện của nó; các yêu cầu tường minh phải tuân thủ giá trị đó, trong khi `auto` đánh giá toàn bộ yêu cầu và có thể chọn một mô hình đủ điều kiện khác. Tuyệt đối không cắt bớt, gộp hoặc bỏ bớt hình ảnh. Định giá hình ảnh sử dụng `pricing.options`. Chỉ chọn một tùy chọn khi toàn bộ `dimensions` của nó khớp với yêu cầu được tiếp nhận; đối tượng dimensions rỗng là mặc định. Một canvas cài sẵn công bố `tier` của nó dưới dạng chiều `resolution`. Khi việc chuẩn hóa canvas đích hoặc `auto` phụ thuộc yêu cầu để lại nhiều mức giá đủ điều kiện, hãy báo khoảng giá được trả về và phê duyệt dựa trên mức tối đa thay vì đoán. Áp dụng `estimate_formula` của thẻ; với `billing_basis: "successful_image_count"`, số lượng ảnh nguồn không bao giờ nhân vào ước tính của khách hàng, và các artifact được lưu cùng hóa đơn cuối cùng của tác vụ là dữ liệu chuẩn xác cuối cùng. Tuyệt đối không sao chép tên mô hình, tên tier, ngưỡng hoặc số lượng credit vào Skill dưới dạng dữ liệu danh mục cố định.

Đối với các capability video, lựa chọn `auto` phụ thuộc vào yêu cầu. `auto.candidate_order` từ bước khám phá là thứ tự ưu tiên trực tiếp; Beatra đánh giá toàn bộ yêu cầu theo thứ tự đó và chọn mô hình đủ điều kiện đầu tiên. Mô hình cụ thể được chọn sẽ được lưu trên Task dưới dạng `resolved_model`. Không mô tả `auto` như một mô hình cố định. Nếu các tham số điều khiển bị bỏ qua, mỗi ứng viên sẽ được đánh giá với các giá trị mặc định được trả về của riêng nó.

Khi người dùng cung cấp một mô hình cụ thể, hãy truyền nguyên vẹn mô hình cụ thể đó. Không đi tiếp xuống danh sách `candidate_order` và không âm thầm thay thế khi yêu cầu không tương thích hoặc mô hình tạm thời không khả dụng.

Đối với chuyển văn bản thành giọng nói, mức giá khách hàng được tính tuyến tính theo mỗi 1.000 ký tự có trọng số: mỗi chữ Hán được tính là hai và mọi ký tự khác được tính là một. Các yêu cầu dưới 1.000 ký tự không bị làm tròn lên một khối đầy đủ. Giao ước tác vụ hướng tới khách hàng vẫn là bất đồng bộ trong khi Beatra thực hiện định tuyến thực thi tự động ở tầng nội bộ. Trường `constraints.supported_languages` trên thẻ mô hình TTS chính xác là nguồn chuẩn xác cho trường `language` chuẩn BCP-47 công khai; xem [giọng nói và hệ thống giọng](speech-and-voices.md) và [giọng nói và âm thanh](speech-and-audio.md). Đối với nhân bản giọng nói, hãy truyền `{"capability": "voice_clone"}` và chọn mô hình nhân bản như mô tả trong [giọng nói và âm thanh](speech-and-audio.md) §5. Đọc đơn giá trực tiếp từ `beatra.models.list`; không tái sử dụng dữ liệu mô hình hoặc giá đã ghi nhớ.

Để ước tính trước khi chạy, hãy sử dụng các tùy chọn giá được trả về cho ứng viên hoặc mô hình cụ thể tương ứng và nêu rõ rằng việc lựa chọn tự động phụ thuộc yêu cầu sẽ được chốt tại thời điểm tiếp nhận. Các thẻ hình ảnh sử dụng `estimate_formula` riêng và `unit_credits` khớp theo chiều. Các loại phương tiện khác có thể sử dụng `(unit_price_credits * billable_quantity) / scale`. Đối với video, hãy đọc `billable_quantity.basis` và `counted_inputs` của từng tùy chọn giá; khi cơ sở tính là `capped_reference_video_seconds`, hãy áp dụng mức tối đa tổng hợp được trả về và ánh xạ `per_video_cap_seconds_by_video_count`. Đối với các loại phương tiện khác, hãy đọc `billing_basis` được trả về. Đây chỉ là ước tính cho đến khi biết mức sử dụng thực tế của tác vụ. Do đó, khoản trừ trả trước tại thời điểm gửi yêu cầu là mức ước tính đối với các quy trình có thời lượng tính phí phụ thuộc vào phương tiện được chấp nhận hoặc đầu ra được tạo. Khi kết thúc thành công, hãy dùng mức sử dụng và thanh toán được trả về của tác vụ làm dữ liệu chuẩn xác: `charged_credits` bao gồm toàn bộ các khoản trừ, `refunded_credits` bao gồm mọi khoản hoàn lại từ phần ước tính chưa dùng, và `net_charged_credits` là khoản phí cuối cùng.

Không liệt kê danh mục mô hình từ trí nhớ. Hãy gọi khám phá mô hình khi một thẻ sản xuất cần giá trực tiếp (mọi bước tạo video, ghép video, nhân bản giọng, kích hoạt giọng nhân bản, chuẩn bị kịch bản Smart Voice Director, hội thoại, chuyển đổi giọng nói sang giọng nói, chép lời, hiệu ứng âm thanh SFX, chỉnh sửa nhạc và xử lý âm thanh) hoặc khi việc chọn mô hình, tính tương thích hay ước tính chi phí đóng vai trò quan trọng; đây không phải là điều kiện tiên quyết thường quy cho một yêu cầu hình ảnh, âm nhạc hoặc giọng nói đơn người nói trực tiếp.
