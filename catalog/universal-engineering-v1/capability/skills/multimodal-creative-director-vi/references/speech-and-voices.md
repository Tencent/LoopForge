# Giọng nói, hội thoại, giọng đọc, nhân bản giọng và công cụ âm thanh

Sử dụng tài liệu tham khảo này cùng với [giọng nói và âm thanh](speech-and-audio.md) cho lời dẫn đọc, chuẩn bị bằng Smart Voice Director, hội thoại nhiều người nói nguyên bản, tìm kiếm/nghe thử/quản lý giọng đọc, nhân bản giọng nói, chuyển đổi giọng nói, chép lời và hiệu ứng âm thanh.

## Tìm kiếm, nghe thử, cập nhật và xóa giọng đọc

- **`beatra.voices.list`** (miễn phí): duyệt 866 giọng mẫu tuyển chọn (`category="preset"`) và giọng nhân bản của tài khoản (`category="cloned"`, `status`: `"ready"`, `"pending_activation"`, `"expired"`, `"any"`). Lọc bằng `search` song ngữ (tiếng Trung hoặc tiếng Anh), các khía cạnh phân loại (`language`, `gender`, `age_group`, `use_case`, `emotion`, `model`) hoặc cờ năng lực (`supports_dialogue`, `supports_speech_to_speech`, `supports_direction`, `supports_emotion`, `supports_performance_tags`, `supports_context`). Kiểm tra toàn bộ 11 trường siêu dữ liệu `capabilities.*` trả về (`supports_direction`, `supported_emotions`, `supports_performance_tags`, `supported_dialects`, `supports_context`, `supports_previous_text`, `supports_next_text`, `supports_pronunciation_pinyin`, `supports_pronunciation_ipa`, `supports_speech_to_speech`, `supports_dialogue`) trước khi ghép một giọng đọc với tác vụ tổng hợp, hội thoại, chỉ đạo diễn xuất hoặc chuyển đổi.
- **`beatra.voices.preview`** (miễn phí): lấy mẫu nghe thử (`preview_url`, `kind`) để khách hàng có thể nghe trước khi tiêu tốn credit.
- **`beatra.voices.update`** (miễn phí): cập nhật `display_name`, `gender`, `age_group`, `use_case`, `persona` hoặc `language` của giọng nhân bản, hoặc đặt/bỏ đặt giọng mặc định của tài khoản (`make_default: true`/`false`).
- **`beatra.voices.delete`** (miễn phí, **Xác nhận bắt buộc #3**): xóa vĩnh viễn theo hai bước.
  1. Gọi một lần chỉ với `voice_id` (**bỏ qua `confirmation_token`**). Trình bày `voice`, `paid_slot_warning`, `irreversible_notice` và thời hạn hiệu lực 15 phút của `confirmation_token` được trả về.
  2. Chỉ sau khi người dùng xác nhận rõ ràng, mới gọi lại với `voice_id` và `confirmation_token`. Tuyệt đối không nối tiếp cả hai bước một cách tự động mà không chờ xác nhận.

## Chuẩn bị kịch bản giàu biểu cảm gọn sạch (`beatra.speech.prepare_script` & `beatra.speech.validate`)

Để tạo nhịp điệu biểu cảm, khoảng nghỉ kịch tính, gợi ý cảm xúc hoặc gợi ý phát âm, hãy thay thế việc đếm/tách dấu gạch chéo thủ công hoặc viết thẻ thô bằng Smart Voice Director:

1. Trình bày thẻ sản xuất (giá trực tiếp từ `beatra.models.list` `{"capability": "speech_script"}`, một lượt gọi trả phí, `client_request_id`, điều khoản dừng/nạp thêm) và xin phê duyệt.
2. Gọi `beatra.speech.prepare_script` với `input`, `instructions` (tùy chọn), `voice`/`model` đích (tùy chọn), `language` (mặc định `"auto"`), `context: {"before": ..., "after": ...}` (tùy chọn) và `client_request_id`. Smart Voice Director giữ nguyên chính xác từng lời thoại của khách hàng trong khi lên kế hoạch khoảng nghỉ và cách thể hiện biểu cảm phù hợp với năng lực của giọng đọc đó.
   - Tối đa **2 tác vụ đồng thời** `prepare_script` trên mỗi tài khoản.
   - Kiểm tra `directed` và `scripts[]` trả về (`synthesis`, `summary`, `voice_selection`, `alternatives`, `estimate`, `warnings`). Bất kỳ mục nào có `synthesis: null` đều không thể tổng hợp nguyên trạng — hãy xử lý `warnings` trước.
   - **Tái sử dụng cùng kịch bản trong 48 giờ**: để thử nghiệm một giọng đọc khác trong vòng 48 giờ với câu chữ, chỉ dẫn, ngôn ngữ và ngữ cảnh giống hệt nhau, hãy gọi lại `beatra.speech.prepare_script` với cùng đầu vào và chỉ thay đổi `voice` (cùng `model` nếu cần) để Beatra biên dịch lại mà không tính thêm phí (số dư tài khoản vẫn phải đủ bù cho ước tính ban đầu cộng với các tác vụ kịch bản đang hoạt động).
3. Truyền nguyên vẹn từng đối tượng `scripts[].synthesis` đã sẵn sàng cùng một `client_request_id` mới vào `beatra.speech.synthesize` — nhưng trước tiên hãy chạy **`beatra.speech.validate`** miễn phí.

```bash
python3 scripts/mcp_client.py call beatra.speech.validate
```

```json
{
  "voice": "vc-preset-warm-female",
  "input": "Sunlight reaches the kitchen table before anyone else does.",
  "model": "auto",
  "subtitle_enable": true
}
```

Kiểm tra `valid`, `warnings`, `weighted_characters`, `estimated_duration_seconds`, `price_credits` trực tiếp và `execution` (`sync` hay `async`).

## Tổng hợp giọng nói một người nói (`beatra.speech.synthesize`)

1. Dùng lại ID giọng đọc mà người dùng đã chọn hoặc chọn từ `beatra.voices.list` / `beatra.voices.preview`.
2. Chạy `beatra.speech.validate` miễn phí.
3. Gọi `beatra.speech.synthesize` với `voice`, `input` và `client_request_id` cuối cùng. Giữ `subtitle_enable` ở trạng thái bật (`true` theo mặc định; tuyệt đối không gửi `subtitles` trong `beatra.speech.synthesize`).

```bash
python3 scripts/mcp_client.py call beatra.speech.synthesize
```

```json
{
  "voice": "vc-preset-warm-female",
  "input": "Sunlight reaches the kitchen table before anyone else does.",
  "subtitle_enable": true,
  "client_request_id": "speech-opaque-1"
}
```

Bàn giao liên kết âm thanh trả về kèm thời lượng, định dạng và dung lượng bằng lời dễ hiểu, cùng các tệp phụ đề miễn phí (JSON/SRT/VTT) nếu có. Lưu lại artifact ID, loại MIME, `speech_start_seconds`, `speech_end_seconds` và `integrated_loudness_lufs` trong ghi chú của bạn cho bước tiếp theo. Cách tính phí giọng nói sử dụng ký tự có trọng số (mỗi chữ Hán biểu ý tính là 2, mọi ký tự khác tính là 1), tính tuyến tính trên mỗi 1.000 ký tự có trọng số mà không làm tròn lên dưới mức 1.000; các tác vụ thất bại sẽ được hoàn tiền.

## Hội thoại nhiều người nói nguyên bản (`beatra.speech.synthesize_dialogue`)

Sử dụng `beatra.speech.synthesize_dialogue` (`{"capability": "text_to_dialogue"}`) khi có từ 2 người nói trở lên tương tác trong cùng một cảnh liên tục:

- Giới hạn: **2–50 lượt thoại**, **<= 2.000 tổng số ký tự mỗi lần gọi**, **<= 10 giọng đọc riêng biệt** có `capabilities.supports_dialogue == true`, trong đó có **<= 4 giọng nhân bản đã sẵn sàng** (`status="ready"`).
- Luôn kiểm tra hợp lệ trước bằng **`beatra.speech.validate_dialogue`** miễn phí trước khi hiển thị thẻ sản xuất và gửi yêu cầu `beatra.speech.synthesize_dialogue`.
- Tách các kịch bản dài hơn theo từng cảnh (dùng `previous_text` / `next_text` để đảm bảo tính liên tục). Nếu dàn diễn viên cần > 10 giọng đọc, > 4 giọng nhân bản, phương ngữ vùng miền hoặc giọng không hỗ trợ hội thoại, hãy chuyển sang dùng `beatra.speech.synthesize` theo từng đoạn rồi ghép lại ở khâu hoàn thiện âm thanh/video.
- Trả về `output.subtitles` có gắn nhãn người nói miễn phí và mốc thời gian `segments[]` theo từng lượt (`start_seconds`, `end_seconds`).

```bash
python3 scripts/mcp_client.py call beatra.speech.synthesize_dialogue
```

```json
{
  "turns": [
    {
      "voice": "vc-preset-host",
      "speaker": "Host",
      "input": "Welcome back to the studio."
    },
    {
      "voice": "vc-preset-guest",
      "speaker": "Guest",
      "input": "Glad to be here today."
    }
  ],
  "subtitle_enable": true,
  "client_request_id": "dialogue-opaque-1"
}
```

## Nhân bản giọng nói đã được ủy quyền (`beatra.voices.clone` & `beatra.voices.activate`)

Việc sở hữu một tệp âm thanh không đồng nghĩa với việc có sự đồng ý:

1. **Làm sạch âm thanh trả phí (tùy chọn)**: nếu bản ghi có tạp âm, tiếng vang hoặc nhạc nền, hãy xác nhận credit qua `{"capability": "audio_voice_isolation"}` và chạy `beatra.audio.process` (`operation: "isolate_voice"`, 4,6 giây – 5 phút, <= 100 MB) trên thẻ riêng của tác vụ đó trước khi nhân bản.
2. **Xác nhận bắt buộc #1 (`consent_attested: true`)**: thu thập xác nhận rõ ràng rằng người dùng sở hữu giọng nói đó hoặc có giấy ủy quyền từ chủ sở hữu trước khi tải lên hoặc gọi `beatra.voices.clone`.
3. **Chọn mô hình nhân bản** như mô tả trong [giọng nói và âm thanh](speech-and-audio.md) §5. Các thẻ `voice_clone` từ `beatra.models.list` chứa mức giá, ràng buộc và giới hạn của từng mô hình.
4. Hiển thị thẻ sản xuất sáu trường cho `beatra.voices.clone` kèm giá nhân bản trực tiếp trước khi tạo `client_request_id`, gửi một lần, sau đó thăm dò trạng thái bằng `beatra.tasks.get`. Xử lý mọi trường hợp từ chối theo [thanh toán, lỗi và khôi phục](billing-errors-and-recovery.md).
5. **Xác nhận bắt buộc #2 (`beatra.voices.activate`)**: khi kết quả nhân bản hoặc một giọng trong danh sách có trạng thái `pending_activation`, hãy thực hiện theo §5 Bước E của [giọng nói và âm thanh](speech-and-audio.md) trước khi sử dụng giọng đọc đó.

## Chuyển đổi giọng nói, chép lời, SFX và hoàn thiện âm thanh

- **Chuyển đổi giọng nói sang giọng nói (`beatra.speech.convert`)**: `{"capability": "speech_to_speech"}`, `audio` (1 giây – 5 phút, <= 50 MB), `voice` đích (`capabilities.supports_speech_to_speech == true`), tùy chọn `remove_background_noise: true`. Yêu cầu thẻ sản xuất riêng.
- **Chép lời (`beatra.audio.transcribe`)**: `{"capability": "speech_to_text"}`, `audio` (0,5 giây – 60 phút, <= 100 MiB), `diarize`, `num_speakers` tùy chọn (`1–32`), `tag_audio_events`, `subtitles: true` (bao gồm JSON/SRT/VTT). Yêu cầu thẻ sản xuất riêng.
- **Hiệu ứng âm thanh & nền âm lặp (`beatra.audio.generate_sfx`)**: `{"capability": "sound_effects"}`, `prompt`, `duration_seconds` (0,5–30,0 giây), tùy chọn `loop: true`, `prompt_influence`. Yêu cầu thẻ sản xuất riêng.
- **Hoàn thiện âm thanh (`beatra.audio.process`)**: tính phí theo từng bước (`isolate_voice`, `separate_stems`, `trim`, `loop`, `fade`, `normalize_loudness`, `convert_format` bao gồm chuẩn điện thoại `ulaw_8k_wav`). Xem [giọng nói và âm thanh](speech-and-audio.md) và [chỉnh sửa nhạc và âm thanh](music-editing-and-audio.md) để biết giới hạn thời lượng, cách khớp `dimensions.stem_mode`, giới hạn hằng ngày và quy tắc thực thi tuần tự từng bước.

```bash
python3 scripts/mcp_client.py call beatra.audio.generate_sfx
```

```json
{
  "prompt": "Warm rain outside a quiet cafe window, seamless ambience",
  "duration_seconds": 15,
  "loop": true,
  "client_request_id": "sfx-opaque-1"
}
```
