# Giọng nói, Giọng đọc, Nhân bản giọng và Hậu kỳ âm thanh

Sử dụng hướng dẫn này khi làm việc với lời dẫn, hội thoại, nhân bản giọng nói, chuyển đổi giọng nói, chép lời, hiệu ứng âm thanh, tách lọc giọng nói, chuẩn hóa độ lớn âm thanh, chuyển đổi định dạng hoặc tách kênh âm thanh.

> Chỉ gọi các công cụ MCP được cung cấp trên tài khoản này và được liệt kê bởi lệnh `scripts/mcp_client.py tools` đi kèm. Các gói kịch bản chỉ bao gồm tập con phù hợp với quy trình làm việc của chúng; hãy kiểm tra tính khả dụng của công cụ trước khi lập kế hoạch gọi.

## Khám phá năng lực và bảng giá trực tiếp trước tiên

Không bao giờ ghi cứng số credit, đoán thời lượng hoặc mặc định mọi công cụ đều dùng chung một bộ tính năng giọng đọc. Hãy truy vấn `beatra.models.list` trước để lấy mức giá credit trực tiếp, các giới hạn được hỗ trợ và khả năng hỗ trợ tính năng.

| Nhu cầu người dùng | Công cụ MCP | Bộ lọc `beatra.models.list` | Ghi chú |
| --- | --- | --- | --- |
| Điều phối nhịp điệu kịch bản AI, lập kế hoạch ngắt nghỉ, đánh dấu biểu cảm | `beatra.speech.prepare_script` | `{"capability": "speech_script"}` | **Smart Voice Director** — biên dịch ý đồ thành kịch bản sẵn sàng diễn xuất mà không làm thay đổi lời thoại |
| Lời dẫn / thuyết minh một người nói | `beatra.speech.synthesize` | `{"capability": "text_to_speech"}` | Tùy chọn `direction`, `emotion`, tính liên tục ngữ cảnh, phụ đề căn chỉnh miễn phí |
| Hội thoại đa người nói tự nhiên (2–50 lượt) | `beatra.speech.synthesize_dialogue` | `{"capability": "text_to_dialogue"}` | Một bản thu liền mạch duy nhất với tối đa 10 giọng có `supports_dialogue=true` |
| Tạo giọng nhân bản tùy chỉnh | `beatra.voices.clone` | `{"capability": "voice_clone"}` | Chọn mô hình nhân bản như mô tả tại §5 |
| Kích hoạt giọng đã nghe thử (trả phí) | `beatra.voices.activate` | Giá trực tiếp: `activation.price_credits` trong kết quả nhân bản, hoặc giọng trong `beatra.voices.list` có `"status": "pending_activation"` | Chỉ áp dụng cho giọng có `status="pending_activation"`; một lần gọi chỉ tính phí một lần (§5 Bước E) |
| Chuyển đổi diễn xuất giọng sang giọng | `beatra.speech.convert` | `{"capability": "speech_to_speech"}` | Bảo toàn thời điểm, nhịp điệu và cảm xúc qua các giọng khác nhau (1 giây – 5 phút) |
| Chép lời âm thanh/video + phân tách người nói | `beatra.audio.transcribe` | `{"capability": "speech_to_text"}` | Tối đa 60 phút (`<= 100 MiB`), nhãn đa người nói, sự kiện âm thanh, phụ đề |
| Hiệu ứng âm thanh và nền âm môi trường lặp liền mạch | `beatra.audio.generate_sfx` | `{"capability": "sound_effects"}` | Đoạn âm thanh 0.5–30 giây, tùy chọn `loop=true` liền mạch |
| Loại bỏ tạp âm/nhạc nền khỏi giọng nói | `beatra.audio.process` (`operation="isolate_voice"`) | `{"capability": "audio_voice_isolation"}` | Làm sạch trước có trả phí cho mẫu nhân bản nhiễu hoặc bản thu giọng nói (4.6 giây – 5 phút) |
| Tách nhạc/bản phối thành giọng hát và các kênh âm thanh | `beatra.audio.process` (`operation="separate_stems"`) | `{"capability": "audio_stem_separation"}` | Khớp tùy chọn `pricing` trả về theo `dimensions.stem_mode` (`"two_stem"` / `"multi_stem"`), hoặc tùy chọn không có `dimensions` |
| Cắt, lặp, tăng/giảm âm lượng dần, chuẩn hóa độ lớn âm thanh, chuyển đổi định dạng | `beatra.audio.process` (`trim`, `loop`, `fade`, `normalize_loudness`, `convert_format`) | `{"capability": "audio_process"}` | Hậu kỳ âm thanh có trả phí (bao gồm xuất định dạng tổng đài điện thoại `ulaw_8k_wav`) |

### Công cụ miễn phí / Không tính phí

Các công cụ này tốn **0 credit** và không bao giờ trừ tiền trong ví:

| Công cụ MCP | Mục đích |
| --- | --- |
| `beatra.speech.validate` | Kiểm tra trước miễn phí cho `beatra.speech.synthesize`: trả về `valid`, `weighted_characters`, `estimated_duration_seconds`, `price_credits` trực tiếp, `execution` và các cảnh báo |
| `beatra.speech.validate_dialogue` | Kiểm tra trước miễn phí cho `beatra.speech.synthesize_dialogue`: kiểm tra giới hạn số lượt, ngân sách ký tự, giới hạn giọng duy nhất/giọng nhân bản, `estimated_credits`, `estimated_duration_seconds` và các cảnh báo |
| `beatra.voices.list` | Duyệt các giọng dựng sẵn (866 giọng tuyển chọn) và giọng nhân bản sở hữu với tính năng `search` song ngữ, bộ lọc theo thuộc tính và siêu dữ liệu `capabilities.*` |
| `beatra.voices.preview` | Trả về URL mẫu nghe thử miễn phí (`preview_url`, `kind`) cho một giọng đã sẵn sàng |
| `beatra.voices.update` | Đổi tên hoặc cập nhật siêu dữ liệu (`display_name`, `make_default`, `gender`, `age_group`, `use_case`, `persona`, `language`) |
| `beatra.voices.delete` | Xóa giọng vĩnh viễn theo hai bước (`confirmation_token` được cấp ở bước 1, có hiệu lực 15 phút) |

Không bao giờ mô tả các bước hậu kỳ hoặc tiền xử lý có trả phí (`isolate_voice`, `normalize_loudness`, `trim`, `fade`, `loop`, `convert_format`, `separate_stems`, hoặc `prepare_script`) là miễn phí.

---

## Thẻ sản xuất, kiểm tra ví và `client_request_id`

Trước khi bắt đầu bất kỳ tác vụ trả phí nào về giọng nói, hội thoại, nhân bản giọng, chuyển đổi giọng, chép lời, SFX hoặc hậu kỳ:

1. Chạy mọi bước kiểm tra trước miễn phí có liên quan (`beatra.voices.list` / `beatra.voices.preview` / `beatra.speech.validate` / `beatra.speech.validate_dialogue`) và đọc mức giá trực tiếp qua `beatra.models.list`. Giữ `beatra.wallet.get` và `beatra.wallet.ledger` làm công cụ chỉ đọc tùy chọn để trả lời các câu hỏi về số dư hoặc khoản thu — không bao giờ biến `beatra.wallet.get` thành chốt chặn bắt buộc trước khi gửi yêu cầu, và không bao giờ yêu cầu người dùng xác nhận họ có đủ credit.
2. Trình bày bản xác nhận ngắn gọn tóm tắt **sáu trường bắt buộc** trước bước trả phí đầu tiên (sau khi mọi đầu vào và tham số đã được chốt):
   - **Công việc**: năng lực chính xác, lựa chọn giọng đọc, ngôn ngữ/thời lượng/định dạng và bất kỳ bước hậu kỳ dự kiến nào.
   - **Credit**: mức credit báo giá từ `beatra.models.list` / kiểm tra trước (không bao giờ đoán hoặc ghi cứng giá).
   - **Số lượng**: số lần gọi/bản thu/đoạn âm thanh dự kiến (một lần thử lại có thay đổi tham số được tính là một lần gọi mới).
   - **Định danh**: `client_request_id` mới do bên gọi tự tạo cho mỗi lần gọi trả phí (chỉ được tạo khi payload đã chốt cuối cùng).
   - **Nếu dừng lại**: nêu rõ những gì khách hàng hiện đang có và được giữ lại mà không tốn thêm chi phí nào nếu dừng tại đây (ví dụ: kịch bản đã biên soạn, các lựa chọn giọng đã nghe thử, báo giá thời lượng/credit từ bước kiểm tra trước, hoặc bất kỳ âm thanh nào đã bàn giao; nếu đây là bước trả phí đầu tiên, hãy nêu rõ ràng rằng chưa có khoản phí nào bị trừ). Chỉ hủy một tác vụ đang chạy qua `beatra.tasks.cancel` nếu được yêu cầu.
   - **Nếu thiếu số dư**: chuyển tiếp thông báo chính thức của Beatra và nguyên văn URL nạp tiền (dịch rõ ràng mà không làm thay đổi URL) và chờ đến khi khách hàng xác nhận đã nạp tiền trước khi thử lại với cùng `client_request_id` đã đóng băng đó.
3. Giữ một `client_request_id` cho mỗi lần gọi trả phí. Chỉ tái sử dụng **chính xác cùng `client_request_id` đó** khi thử lại **payload giống hệt nhau** sau sự cố hết thời gian chờ hoặc kết quả truyền tải không xác định; tạo một **`client_request_id` mới** bất cứ khi nào có tham số thay đổi.

---

## 1. Smart Voice Director (`beatra.speech.prepare_script`) & Kiểm tra trước miễn phí

Thay thế việc đếm hoặc xóa dấu `/` thủ công kiểu cũ và việc phỏng đoán về khoảng ngắt nghỉ hay đánh dấu biểu cảm.

### Quy trình làm việc

1. Nhận văn bản lời thoại thuần túy của khách hàng và mục tiêu truyền tải (`instructions`: tông giọng, nhịp điệu, nhịp kịch tính, khoảng ngắt nghỉ, chuyển biến cảm xúc, ghi chú phát âm).
2. Gọi **`beatra.speech.prepare_script`** (`{"capability": "speech_script"}`):
   - Truyền `input` (1–50,000 ký tự), tùy chọn `instructions` (<= 2,000 ký tự), `voice` và `model` mục tiêu (để định dạng thích ứng với năng lực của giọng đó), `language` (`"auto"` hoặc mã vùng ngôn ngữ tường minh), tùy chọn `context` (`{"before": ..., "after": ...}`) và `client_request_id`.
   - **Đảm bảo giữ nguyên từ ngữ**: Smart Voice Director chuẩn bị nhịp điệu, khoảng ngắt nghỉ và các chú thích biểu cảm **mà không làm thay đổi câu chữ lời thoại của người dùng**.
   - **Không tự soạn thẻ ngoặc nhọn thủ công**: không bao giờ tự nghĩ ra hoặc viết tay các thẻ diễn xuất trong dấu ngoặc nhọn vào prompt hay tài liệu; hãy dựa vào `beatra.speech.prepare_script` (và các tham số `direction` / `emotion` ở nơi được hỗ trợ).
3. Kiểm tra cờ `directed` và mảng `scripts[]` trả về (`synthesis`, `summary`, `voice_selection`, `alternatives`, `estimate`, `warnings`):
   - Nếu `synthesis` là `null`, hãy đọc `warnings` — đoạn đó không thể tổng hợp nguyên trạng cho đến khi được điều chỉnh hoặc chia nhỏ.
   - Truyền **nguyên vẹn đối tượng `synthesis`** của từng kịch bản đã sẵn sàng cùng với **`client_request_id`** mới của riêng bạn khi gọi `beatra.speech.synthesize`.
4. **Luôn chạy `beatra.speech.validate` miễn phí** với `voice` dự kiến, `input` đã biên soạn, `model` và các tham số truyền tải trước khi gọi `beatra.speech.synthesize`:
   - Xác minh `valid == true`, xem xét `warnings` (như khuyến cáo về vị trí ngắt nghỉ hoặc độ dài), `weighted_characters`, `estimated_duration_seconds`, `price_credits` trực tiếp và `execution` (`sync` so với `async`).
   - Điều chỉnh khoảng ngắt hoặc phân đoạn kịch bản dài một cách gọn gàng mà không cần các mẹo chắp vá xóa dấu gạch chéo thủ công.

### Quy tắc tái sử dụng & đồng thời

- **Tái sử dụng cùng kịch bản trong 48 giờ**: để thử giọng khác trong vòng 48 giờ cho cùng lời thoại, hướng dẫn, ngôn ngữ và ngữ cảnh, hãy **gọi lại `beatra.speech.prepare_script` với các đối số giống hệt nhau, chỉ thay đổi `voice` (và `model` nếu cần)** để Beatra biên dịch lại các đánh dấu phù hợp với năng lực của giọng mới dựa trên lượt đọc trước đó với chi phí bằng 0. Lưu ý: số dư tài khoản vẫn phải đủ để chi trả cho ước tính văn bản ban đầu cộng với bất kỳ tác vụ Smart Voice Director nào khác đang chạy.
- **Giới hạn xử lý đồng thời**: chỉ chạy tối đa **2 yêu cầu `beatra.speech.prepare_script` đồng thời** tại một thời điểm.

---

## 2. Tổng hợp một người nói (`beatra.speech.synthesize`) & Phụ đề căn chỉnh miễn phí

- Truyền `voice`, `input` đã biên soạn, `model` (`"auto"` trừ khi một năng lực yêu cầu lựa chọn cụ thể), tùy chọn `language`, `speed` (`0.5–2.0`), `volume` (`>0–10`), `pitch` (`-1.0–1.0`), `emotion`, `direction`, `previous_text`, `next_text`, `format` (`mp3`/`wav`/`opus`/`pcm`) và `client_request_id`.
- **Giữ `subtitle_enable` ở trạng thái bật** (mặc định là `true`; **không** gửi `subtitles` trong `beatra.speech.synthesize`): `beatra.speech.synthesize` trả về **`output.subtitles`** (dấu thời gian theo từ/phân đoạn dạng JSON, SRT và VTT) **hoàn toàn miễn phí**, kèm theo:
  - `output.audio.speech_start_seconds`
  - `output.audio.speech_end_seconds`
  - `output.audio.integrated_loudness_lufs`
- Sử dụng trực tiếp `speech_start_seconds`, `speech_end_seconds` và `output.subtitles` để khớp khẩu hình, căn chỉnh trang trình chiếu hoặc dựng ghép (như `beatra.videos.compose` khi khả dụng) mà không cần trả phí cho một lượt chép lời riêng chỉ để lấy dấu thời gian.

---

## 3. Hội thoại đa người nói tự nhiên (`beatra.speech.synthesize_dialogue`)

Sử dụng **`beatra.speech.synthesize_dialogue`** (`{"capability": "text_to_dialogue"}`) khi có từ 2 người nói trở lên tương tác trong một phân cảnh liên tục với sự đổi lượt tự nhiên, ngắt lời, tiếng cười và mạch cảm xúc chung.

### Giới hạn cứng & Kiểm tra trước miễn phí

Luôn gọi **`beatra.speech.validate_dialogue`** miễn phí trước khi gọi **`beatra.speech.synthesize_dialogue`**:

| Ràng buộc | Giới hạn | Hành động khi vượt quá |
| --- | --- | --- |
| Số lượt mỗi lần gọi | **2–50 lượt** (`turns[]` gồm `voice`, `input`, tùy chọn `speaker`, `emotion`) | Chia thành các phân cảnh nối tiếp nhau |
| Tổng số ký tự mỗi lần gọi | **<= 2,000 ký tự** (`compiled_characters` / `characters` trong `validate_dialogue`) | Chia nhỏ theo từng phân cảnh và truyền `previous_text` / `next_text` qua các ranh giới |
| Số giọng duy nhất mỗi lần gọi | **<= 10 giọng**, tất cả đều có `capabilities.supports_dialogue == true` | Chuyển sang dùng `beatra.speech.synthesize` theo từng đoạn nếu dàn nhân vật vượt quá 10 |
| Số giọng nhân bản đã sẵn sàng mỗi lần gọi | **<= 4 giọng nhân bản đã sẵn sàng** (`category="cloned"`, `status="ready"`) nằm trong tổng số 10 giọng | Kết hợp với các giọng hội thoại dựng sẵn hoặc chuyển sang dùng `beatra.speech.synthesize` theo từng đoạn |
| Giọng không được hỗ trợ / phương ngữ vùng miền | Bất kỳ giọng nào có `supports_dialogue == false`, hoặc phương ngữ vùng miền đặc thù không được hỗ trợ trong hội thoại | Sử dụng `beatra.speech.synthesize` theo từng lượt (`previous_text` / `next_text`) và ghép nối gọn gàng ở bước hậu kỳ |

- Tương tự tổng hợp một người nói, `beatra.speech.synthesize_dialogue` trả về **`output.subtitles` gắn nhãn người nói miễn phí** (JSON/SRT/VTT) và `segments[]` (`turn_index`, `voice_id`, `speaker`, `text`, `start_seconds`, `end_seconds`) khi `subtitle_enable` là `true` (mặc định).

---
## 4. Khám phá giọng nói, nghe thử, cập nhật hồ sơ & xóa giọng

### Tìm kiếm & lọc 866 giọng mẫu + giọng nhân bản sở hữu (`beatra.voices.list`)

- Duyệt tối đa 500 giọng mỗi trang (`limit` <= 500, `cursor` để phân trang) trên `category="preset"` (866 giọng mẫu) và `category="cloned"` (`status`: `"ready"`, `"pending_activation"`, `"expired"`, `"any"`). Mặc định là `"ready"`; giọng mà người dùng đã nghe thử nhưng chưa kích hoạt chỉ được liệt kê khi dùng `"pending_activation"` hoặc `"any"`. Với `"any"`, giữ nguyên giọng `"ready"` để sử dụng, kích hoạt giọng `"pending_activation"` theo §5 Bước E, và bỏ qua giọng `"expired"`.
- **`search` song ngữ**: chấp nhận từ khóa tiếng Anh hoặc tiếng Trung và khớp theo tên giọng, mô tả, phong cách, chất giọng vùng miền (accent) và thẻ (tag).
- **Các cờ lọc truy vấn**: lọc trực tiếp theo `language`, `gender`, `age_group`, `use_case`, `emotion`, `model`, cùng các bộ lọc năng lực:
  - `supports_dialogue=true`
  - `supports_speech_to_speech=true`
  - `supports_direction=true`
  - `supports_emotion=true`
  - `supports_performance_tags=true`
  - `supports_context=true`
- **Toàn bộ 11 trường siêu dữ liệu `capabilities.*` trả về cho mỗi giọng**: kiểm tra kỹ trước khi chốt dùng một giọng cho quy trình làm việc:
  1. `supports_direction` — tuân theo các chỉ dẫn `direction` bằng ngôn ngữ tự nhiên khi tổng hợp giọng nói
  2. `supported_emotions` — các thiết lập `emotion` rời rạc được hỗ trợ
  3. `supports_performance_tags` — giọng có thể thể hiện các thẻ diễn xuất biểu cảm được biên dịch bởi `beatra.speech.prepare_script`
  4. `supported_dialects` — các mã phương ngữ vùng miền được hỗ trợ
  5. `supports_context` — hỗ trợ điều kiện hóa ngữ điệu đa phân đoạn
  6. `supports_previous_text` — tuân theo trường `previous_text` ở cấp cao nhất
  7. `supports_next_text` — tuân theo trường `next_text` ở cấp cao nhất
  8. `supports_pronunciation_pinyin` — hỗ trợ biên dịch phát âm bính âm (pinyin) thông qua khâu chuẩn bị kịch bản
  9. `supports_pronunciation_ipa` — hỗ trợ biên dịch phát âm IPA thông qua khâu chuẩn bị kịch bản
  10. `supports_speech_to_speech` — đủ điều kiện làm giọng đích cho `beatra.speech.convert`
  11. `supports_dialogue` — đủ điều kiện dùng cho `beatra.speech.synthesize_dialogue`

### Nghe thử miễn phí & quản lý hồ sơ giọng

- **Nghe thử (`beatra.voices.preview`)**: lấy `preview_url` (`kind`) hoàn toàn miễn phí để người dùng có thể nghe trước khi trả phí tổng hợp giọng nói hoặc hội thoại.
- **Quản lý hồ sơ & giọng mặc định (`beatra.voices.update`)**: đổi tên (`display_name`), thay đổi siêu dữ liệu (`gender`, `age_group`, `use_case` tối đa 5 thẻ, `persona` <= 200 ký tự, `language`), hoặc bật/tắt `make_default=true`/`false` để ghim một giọng đặc trưng cho thương hiệu hoặc người dẫn chuyện.

### Xác nhận bắt buộc #3 — Xóa giọng nói theo hai bước (`beatra.voices.delete`)

Việc xóa một giọng nhân bản là vĩnh viễn (`deleted: true` không thể hoàn tác; muốn sử dụng lại giọng đó đồng nghĩa với việc phải nhân bản lại từ đầu). Tuyệt đối không tự động nối tiếp bước 1 và bước 2 trong cùng một lượt nếu chưa có sự chấp thuận rõ ràng từ người dùng:

1. Chỉ gọi `beatra.voices.delete` với `voice_id` (**bỏ qua `confirmation_token`**).
2. Đọc các trường trả về gồm `voice`, `paid_slot_warning`, `irreversible_notice`, `confirmation_token` và `token_expires_at` (**hết hạn sau 15 phút**). Hiển thị rõ ràng các cảnh báo này cho người dùng.
3. Chỉ sau khi người dùng xác nhận rõ ràng việc xóa, mới gọi `beatra.voices.delete` với cả `voice_id` và `confirmation_token`. Nếu quá 15 phút trước khi người dùng xác nhận, hãy lặp lại bước 1 để lấy mã token mới.

---

## 5. Nhân bản giọng nói: Làm sạch mẫu thu, chọn mô hình & các xác nhận bắt buộc

### Bước A — Làm sạch mẫu thu bị nhiễu trước (khi cần thiết)

Nếu bản ghi nguồn có nhạc nền, tiếng ồn đường phố, tiếng vang phòng hoặc âm thanh chồng chéo, hãy đề xuất làm sạch trước bằng **`beatra.audio.process`** với các tham số:
- `operation="isolate_voice"`
- `source`: tham chiếu âm thanh mẫu (`4.6 s – 5 min`, `<= 100 MB`)
- `client_request_id`

Kiểm tra `{"capability": "audio_voice_isolation"}` trong `beatra.models.list` để lấy mức tín dụng (credits) thực tế tại thời điểm hiện tại và xác nhận bước làm sạch trước **có trả phí** này với người dùng trước khi chạy.

### Bước B — Xác nhận bắt buộc #1 (`consent_attested=true`)

Trước khi gọi `beatra.voices.clone`, phải nhận được **xác nhận rõ ràng từ người dùng** rằng bản ghi là giọng nói của chính họ hoặc họ có sự ủy quyền có thể xác minh từ chủ sở hữu giọng nói để nhân bản và sử dụng. Tuyệt đối không truyền `consent_attested=true` nếu chưa có sự đồng ý của người dùng trong cuộc hội thoại hiện tại.

### Bước C — Chọn mô hình nhân bản giọng

Gọi `beatra.models.list` với `{"capability": "voice_clone"}`. Mỗi thẻ mô tả một mô hình nhân bản đang được cung cấp; các trường `pricing`, `constraints` và `constraints.limitations` của thẻ là nguồn chuẩn xác có thẩm quyền. Trả lời các câu hỏi về giá, mẫu thu hoặc giới hạn dựa trên thông tin trong thẻ, tuyệt đối không trả lời theo trí nhớ.

Mặc định bỏ qua `model` (`auto`); khi đó giá nhân bản thực tế sẽ là mức giá ghi trên thẻ mà `auto.default_for_omitted_request` chỉ định. Chỉ chọn một thẻ cụ thể khi công việc cần hội thoại nhiều người nói, chuyển đổi giọng nói sang giọng nói (speech-to-speech) hoặc cách truyền đạt giàu biểu cảm và thẻ đó có nêu rõ hỗ trợ tính năng đó cũng như liệt kê ngôn ngữ của công việc; nếu không có thẻ nào đáp ứng, hãy thông báo cho người dùng trước khi nhân bản. Mô tả lựa chọn đó dựa trên giá trị mà nó mang lại cho công việc. Trên thẻ sản xuất (production card), hãy mô tả bản nhân bản theo cách tương tự và hiển thị giá nhân bản thực tế; không thêm ID mô hình, tên nhà cung cấp, số dư tài khoản hay đề xuất nghe thử miễn phí.

### Bước D — Nghe thử miễn phí trước khi mua

Khi một thẻ đặt `constraints.preview_first_supported` thành `true`, bản nhân bản có thể được tạo dưới dạng nghe thử miễn phí với `preview_first: true`. Chỉ đề xuất tùy chọn này khi người dùng yêu cầu nghe thử giọng trước khi trả phí, hoặc khi một yêu cầu nhân bản có phí bị từ chối và thông báo từ chối có gợi ý tùy chọn này; tuyệt đối không hiển thị trên thẻ sản xuất. Trả lời các câu hỏi về giới hạn nghe thử hoặc thời gian lưu giữ dựa trên trường `limitations` của thẻ.

### Bước E — Xác nhận bắt buộc #2 (`beatra.voices.activate`)

Khi kết quả nhân bản hoặc một giọng trong danh sách có `status="pending_activation"`:

1. Phát bản nghe thử cho người dùng và nêu rõ thời hạn lưu giữ của bản này (`expires_at`). Khi kết quả có nêu khoản thiếu hụt kèm liên kết nạp tiền, hãy chuyển tiếp nguyên câu đó cùng liên kết giữ nguyên không thay đổi.
2. Hiển thị thẻ sản xuất cho bước kích hoạt kèm mức giá thực tế: `activation.price_credits` trong kết quả nhân bản, hoặc mục của giọng đó trong `beatra.voices.list` với `{"category": "cloned", "status": "pending_activation"}`. Nếu chưa có mức giá thực tế, không hiển thị bất kỳ con số nào và phải đọc danh sách trước.
3. Sau khi người dùng phê duyệt thẻ, gọi `beatra.voices.activate` một lần với `voice_id` và một `client_request_id` mới. Lệnh gọi này tính phí một lần và bắt đầu quá trình kích hoạt; tiếp theo hãy gọi `beatra.tasks.get`. Giọng đã ở trạng thái sẵn sàng (ready) sẽ không bị tính phí.
4. Khi gặp lỗi `insufficient_balance`, sẽ không có khoản phí nào bị trừ: hãy chuyển tiếp thông báo kèm liên kết nạp tiền của nó ([Thanh toán, lỗi và khôi phục](billing-errors-and-recovery.md)); sau khi người dùng báo đã nạp tiền xong, hãy gọi lại với cùng `client_request_id`, thao tác này tuyệt đối không bao giờ tính phí hai lần.
5. Nếu kích hoạt thất bại, khoản phí sẽ được hoàn lại tự động; sau khi đã kích hoạt thành công thì sẽ không được hoàn tiền, và giọng đã kích hoạt nếu bị xóa sẽ không thể khôi phục.

---

## 6. Chuyển đổi giọng nói (Speech-to-Speech), chép lời, hiệu ứng âm thanh (SFX) & hoàn thiện âm thanh

### Chuyển đổi diễn xuất giọng nói sang giọng nói (`beatra.speech.convert`)

- `{"capability": "speech_to_speech"}`
- Truyền tải chính xác nhịp thời gian, khoảng ngắt, tiếng cười, tiết tấu và đường nét cảm xúc của người nói từ bản ghi nguồn (`audio` / `source`, **1 s – 5 min**, `<= 50 MB`) sang giọng đích (`voice` có **`capabilities.supports_speech_to_speech == true`**).
- Các tùy chọn chính: `remove_background_noise=true` khi giọng dẫn (guide vocal) bị nhiễu, `format` (`mp3`/`wav`/`opus`/`pcm`), `stability` (`0–1`), `similarity_boost` (`0–1`), `style` (`0–1`), `use_speaker_boost`, `seed`.

### Chuyển giọng nói thành văn bản (`beatra.audio.transcribe`)

- `{"capability": "speech_to_text"}`
- Chép lời cho âm thanh hoặc video có thời lượng tối đa **60 phút** (`0.5 s – 3600 s`, `<= 100 MiB`).
- Hỗ trợ `language` (`"auto"` hoặc mã ngôn ngữ vùng cụ thể), **`diarize=true`** kèm tùy chọn `num_speakers` (`1–32`), **`tag_audio_events=true`** (gắn thẻ tiếng cười, tiếng vỗ tay, nhạc, tiếng thở dài, v.v.) và **`subtitles=true`** (mặc định) trả về các tệp **JSON / SRT / VTT** đã căn khớp thời gian mà không tính thêm phí phụ đề.

### Hiệu ứng âm thanh & âm nền liền mạch (`beatra.audio.generate_sfx`)

- `{"capability": "sound_effects"}`
- Tạo âm thanh foley, đoạn nhạc chuyển cảnh ngắn (stinger), âm thanh giao diện/chuyển cảnh hoặc âm nền môi trường từ `prompt` mô tả (`1–2,000` ký tự) với **`duration_seconds` 0.5 – 30.0 s**.
- Đặt **`loop=true`** để tạo các lớp âm nền lặp liền mạch (không gian quán cà phê, tiếng mưa, âm nền phòng tĩnh, tiếng rì rầm văn phòng) phù hợp để hòa âm nền hoặc lặp lại mượt mà qua `beatra.audio.process`. Điều chỉnh `prompt_influence` (`0.0–1.0`, mặc định `0.3`) và `format` (`mp3`/`wav`/`opus`/`pcm`).

### Hoàn thiện & xử lý âm thanh (`beatra.audio.process`)

Luôn sử dụng **`operation`** (không phải `action`) và **`source`**:

| Thao tác | Tra cứu mô hình (`beatra.models.list`) | Tham số chính xác | Ghi chú |
| --- | --- | --- | --- |
| `isolate_voice` | `{"capability": "audio_voice_isolation"}` | `source`, tùy chọn `format`, `sample_rate`, `bitrate_kbps`, `channels` | Tách lọc giọng nói sạch từ 4.6 s – 5 min (`<= 100 MB`); đầu ra mặc định `wav` |
| `separate_stems` | `{"capability": "audio_stem_separation"}` | Chỉ `source`, `mode` (`"two_stem"` hoặc `"multi_stem"`) | Đọc tùy chọn `pricing` có `dimensions.stem_mode` khớp với `mode` (hoặc tùy chọn không có `dimensions`); không chấp nhận tham số `format`/fade |
| `normalize_loudness` | `{"capability": "audio_process"}` | `source`, `loudness_lufs` (`-30` đến `-9`, mặc định `-14`), `true_peak_db` (`-9` đến `0`, mặc định `-1`), các trường hoàn thiện/định dạng tùy chọn | Hiệu chuẩn độ lớn âm lượng theo chuẩn phát sóng / nền tảng; mặc định **-14 LUFS** |
| `trim` | `{"capability": "audio_process"}` | `source`, `start_ms`, `end_ms` HOẶC `target_duration_ms` (loại trừ lẫn nhau) + các trường hoàn thiện/định dạng tùy chọn | Hỗ trợ fade/độ lớn âm lượng/định dạng trong cùng một lệnh gọi |
| `loop` | `{"capability": "audio_process"}` | `source`, `target_duration_ms` HOẶC `loop_count` (`2–100`), `loop_start_ms`, `loop_end_ms`, `crossfade_ms` (`50–3000`), `end_with_fade` + các trường hoàn thiện/định dạng tùy chọn | Rất phù hợp để biến một lớp nền `generate_sfx(loop=true)` dài 15–30 s thành lớp nền kéo dài nhiều phút |
| `fade` | `{"capability": "audio_process"}` | `source`, `fade_in_ms` và/hoặc `fade_out_ms` (`0–30000`), `fade_curve` (`tri`/`exp`/`log`/`qsin`) + các trường hoàn thiện/định dạng tùy chọn | Bắt buộc có ít nhất một trong hai tham số `fade_in_ms` / `fade_out_ms` |
| `convert_format` | `{"capability": "audio_process"}` | `source`, bắt buộc có **`format`** (`mp3`, `wav`, `ogg`, `flac`, `m4a` hoặc **`ulaw_8k_wav`**), tùy chọn `sample_rate`, `bitrate_kbps`, `channels` | Đối với định dạng tổng đài điện thoại **`ulaw_8k_wav`**, bỏ qua `sample_rate`/`channels` hoặc truyền chính xác `sample_rate=8000`, `channels=1` |

Lưu ý về các giới hạn đối với `beatra.audio.process` (chạy từng lệnh hoàn thiện một tại một thời điểm):
- `isolate_voice`: `4.6 s – 5 min` (`<= 100 MB`).
- `separate_stems`: tối đa `10 min`, `<= 100 MB`, `20 calls/day`.
- `trim`, `loop`, `fade`, `normalize_loudness`, `convert_format`: tệp nguồn và đầu ra tối đa `60 min` (`<= 300 MB`, kết quả tối thiểu `>= 1 s`), `50 calls/day` (các lần thử thất bại cũng được tính vào hạn mức hằng ngày).

---
## 7. Lỗi có thể khôi phục (`code` / `details.reason`)

Giải thích lỗi cho khách hàng bằng ngôn từ dễ hiểu theo ngôn ngữ của họ mà không để lộ tên công cụ, tên trường tham số hay chuỗi `code` / `details.reason` thô. Giữ nguyên đầy đủ lỗi có cấu trúc để ra quyết định khôi phục:

| `code` / `details.reason` | Hành động tiếp theo bắt buộc |
| --- | --- |
| `insufficient_balance` | Truyền đạt lại thông báo kèm nguyên vẹn URL nạp tiền. Nếu thông báo có nêu phương án khác để tiếp tục, hãy trình bày phương án đó và làm theo mục Thanh toán, lỗi và khôi phục; chỉ thử lại cùng yêu cầu với cùng `client_request_id` đã đóng băng sau khi người dùng xác nhận đã nạp tiền và không chọn phương án khác |
| `voice_model_incompatible` / `voice_not_found` / vượt quá giới hạn hội thoại | Chạy `beatra.speech.validate_dialogue`; chọn các giọng có `supports_dialogue=true` (`<= 10`, `<= 4` giọng nhân bản), chia nhỏ `<= 2,000` ký tự theo từng cảnh, hoặc chuyển sang dùng `beatra.speech.synthesize` theo từng đoạn |
| `voice_unsupported_for_speech_to_speech` | Chọn một giọng có `capabilities.supports_speech_to_speech == true` từ `beatra.voices.list` |
| `voice_pending_activation` | Giọng này là bản nghe thử miễn phí: kích hoạt theo §5 Bước E (giá trực tiếp trên thẻ, sau đó gọi `beatra.voices.activate` một lần sau khi người dùng phê duyệt) trước khi dùng để tạo giọng nói |
| `voice_activation_in_progress` / `voice_activation_busy` / `voice_preview_changed` | Không phát sinh thêm khoản phí nào: làm theo thông báo (theo dõi quá trình kích hoạt đang chạy bằng `beatra.tasks.get`, hoặc gọi lại `beatra.voices.activate`) |
| `invalid_request` (`param="confirmation_token"` khi xóa) | Khởi động lại quy trình xóa từ bước 1 của `beatra.voices.delete` để lấy token mới có hiệu lực 15 phút và xác nhận lại với người dùng |
| Mẫu nhân bản bị nhiễu / bị từ chối chất lượng nhân bản | Đề xuất làm sạch trước có tính phí bằng `beatra.audio.process` `operation="isolate_voice"` (hoặc yêu cầu bản thu âm khô sạch hơn) trước khi nhân bản lại |
| `idempotency_conflict` / `request_in_progress` / hết thời gian chờ mạng | CHỈ dùng lại cùng `client_request_id` cho payload yêu cầu giống hệt nhau (`request_in_progress`: thay vào đó hãy kiểm tra tác vụ hiện có); tạo ID mới nếu có bất kỳ tham số nào thay đổi |
| Tác vụ bất đồng bộ chạy lâu (`in_progress`) / `daily_limit` | Kiểm tra `beatra.tasks.get` (hoặc `beatra.tasks.list`) và tuyệt đối không gửi trùng lặp; với `daily_limit`, hãy đợi đến sau `00:00 UTC` (`08:00` giờ Bắc Kinh) |
