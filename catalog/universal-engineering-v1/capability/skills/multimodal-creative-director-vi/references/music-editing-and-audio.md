# Chỉnh sửa nhạc và xử lý âm thanh

Cách thiết lập độ dài bài hát, giữ nguyên giọng ca sĩ xuyên suốt nhiều bài hát, chỉnh sửa một bản nhạc, tạo các tệp bổ sung của bản nhạc đó, cũng như hoàn thiện hoặc tách âm thanh bằng Beatra. Hướng dẫn riêng của Skill này sẽ cho biết bước nào trong số này được dùng và dùng khi nào; tệp này hướng dẫn cách gọi các bước đó cho đúng.

## Trước tiên, kiểm tra xem tài khoản này có hỗ trợ chúng hay không

Chạy lệnh `tools` của client đi kèm một lần cho mỗi cuộc hội thoại, trước thẻ nhạc đầu tiên. Các công cụ và trường sau chỉ tồn tại khi `tools` liệt kê `beatra.music.edit` và `beatra.audio.process`:

- các trường `duration_seconds`, `duration_fit`, `persona_id` và `references` của `beatra.music.generate`;
- mọi thao tác `beatra.music.edit`;
- mọi thao tác `beatra.audio.process`.

Khi chúng không được liệt kê, không gửi các trường đó (một dịch vụ cũ hơn sẽ bỏ qua chúng, khiến bài hát không có độ dài như bạn đã hứa), bỏ qua các bước cần đến chúng, và giữ độ dài dưới dạng chỉ dẫn trong prompt. Chỉ khi người dùng yêu cầu thứ mà các bước này mang lại, hãy nói trong một câu rằng tùy chọn này hiện chưa khả dụng. Mọi thứ khác trong Skill này hoạt động như trước.

Các công cụ ca sĩ (`beatra.music.personas.list`, `create_from_song`, `enroll_voice`, `verify_voice`) chỉ tồn tại khi `tools` liệt kê chúng; khi chúng không được liệt kê, hãy bỏ qua các bước gọi chúng. `create_persona` trong `beatra.music.edit` vẫn hoạt động như trước.

## Giá cả và xác nhận

Đọc từng mức giá từ `beatra.models.list` ngay trước thẻ sản xuất, theo capability của bước đó:

| Bước | Capability | Cách tính phí |
|---|---|---|
| Bài hát hoặc nhạc không lời | `text_to_music` (hoặc `reference_audio_to_music` với `reference_audio`) | theo tác vụ |
| `music.edit` `extend` | `music_extend` | theo tác vụ |
| `music.edit` `replace_section` | `music_replace_section` | theo tác vụ |
| `music.edit` `add_vocals` | `music_add_vocals` | theo tác vụ |
| `music.edit` `add_instrumental` | `music_add_instrumental` | theo tác vụ |
| `music.edit` `deliverable` `kind=lyrics_timing` | `music_lyrics_timing` | theo tác vụ |
| `music.edit` `deliverable` `kind=video_mp4` | `music_video` | theo tác vụ |
| `music.edit` `deliverable` `kind=wav` | `music_wav` | theo tác vụ |
| `audio.process` `separate_stems` | `audio_stem_separation` | theo tác vụ, tùy theo `mode` (bên dưới) |
| `audio.process` `isolate_voice` | `audio_voice_isolation` | theo mỗi phút đầu vào đã bắt đầu |
| `music.edit` `create_persona` (hoặc `beatra.music.personas.create_from_song`) | `music_persona` | theo tác vụ |
| `beatra.music.personas.enroll_voice` | `music_voice_enrollment` | miễn phí |
| `beatra.music.personas.verify_voice` | `music_voice_persona` | theo tác vụ |
| `music.edit` `deliverable` `kind=cover_image` | `music_cover_image` | theo tác vụ |
| `audio.process` `trim`, `loop`, `fade`, `normalize_loudness`, `convert_format` | `audio_process` | theo tác vụ |

Giá của một lần tách âm thanh phụ thuộc vào `mode` của nó: `multi_stem` có thể tốn phí cao hơn `two_stem`. Danh sách `pricing` của mô hình chứa một tùy chọn cho mỗi mức giá: hãy dùng tùy chọn có `dimensions` mang `stem_mode` bằng với `mode` bạn sẽ gửi; khi không có tùy chọn nào nêu tên mode đó, tùy chọn không có `dimensions` sẽ được áp dụng.

Mọi bước đều tính phí, và mỗi bước là một lệnh gọi trả phí riêng biệt. Một bài hát hoặc bản nhạc không lời mới từ `beatra.music.generate` tuân theo quy tắc xác nhận riêng của Skill này; đối với mọi bước chỉnh sửa hoặc xử lý âm thanh, hãy hiển thị thẻ sản xuất kèm mức giá trực tiếp và chờ người dùng xác nhận. Một lần phê duyệt không bao giờ bao gồm một chuỗi các bước trả phí; một thẻ gói (pack card) liệt kê từng mục với `client_request_id` riêng chỉ được tính là một lần phê duyệt tại những nơi Skill này quy định. Khi người dùng yêu cầu một bước hoàn thiện (cắt, lặp, làm mờ âm lượng, độ lớn âm lượng, định dạng) cùng với bài hát hoặc bản chỉnh sửa ngay trước đó, hãy liệt kê bước đó trên thẻ dưới dạng một dòng riêng với mức giá trực tiếp và `client_request_id` riêng; khi đó sự phê duyệt sẽ bao gồm chính xác các dòng có trên thẻ. Tính dòng đó vào tổng chi phí của thẻ và vào số lượng lệnh gọi trả phí của thẻ. Bước này hoàn thiện cho một bản thu (take): bản mà Skill này chỉ định, hoặc bản mà người dùng chọn sau khi nghe; chỉ chạy bước này sau khi bản thu đó đã được bàn giao.
Chỉ đề cập đến các giới hạn hằng ngày (bên dưới) trước một lô xử lý có thể sử dụng hơn khoảng một nửa giới hạn hằng ngày (trim, loop, fade, độ lớn âm lượng và định dạng dùng chung một giới hạn), hoặc khi nhận được `daily_limit`.

Mỗi lệnh gọi đều cần một `client_request_id`: dùng ID mới cho mỗi yêu cầu mới, và chỉ dùng lại cùng một ID để gửi lại chính xác các đối số giống hệt nhau. Việc gửi lại cùng các đối số với cùng một ID sẽ trả về tác vụ đầu tiên và không tính thêm phí.

Bàn giao tác vụ của mọi bước theo cùng cách như một bài hát: thăm dò (poll) tác vụ, báo cáo từng đầu ra theo đúng cách gọi của người dùng (bản nhạc nền, giọng hát, tệp lời bài hát, tệp phụ đề; vai trò của đầu ra sẽ cho biết đó là loại nào), thời lượng hoặc dung lượng thực tế, loại MIME, URL hoặc ID artifact, và `billing.net_charged_credits`.

## Độ dài: `duration_seconds` và `duration_fit`

- `duration_seconds` (10–360) yêu cầu `beatra.music.generate` tạo theo độ dài mục tiêu. Ở mức 30 giây trở lên, kết quả sẽ nằm trong khoảng ±10% so với mục tiêu. Mục tiêu dưới 30 giây sẽ được tạo ở mức 30 giây rồi cắt xuống độ dài mục tiêu kèm đoạn nhỏ dần ở cuối (fade-out) ngắn, bất kể `duration_fit` đặt là gì. Đối với thời lượng dưới 10 giây (nhạc hiệu sting, âm thanh logo), hãy yêu cầu 10 giây rồi cắt bằng `beatra.audio.process` `trim`.
- Đối với bài hát có lời, mục tiêu dưới 30 giây hoặc `exact` sẽ cắt ngang phần hát tại mốc mục tiêu. Hãy gửi `duration_seconds` từ 30 trở lên sao cho vừa với lời bài hát, không kèm `duration_fit`, và chỉ cắt sau đó bằng `trim` khi người dùng chấp nhận mất phần cuối.
- Đối với nhạc không lời, thêm `duration_fit: "exact"` khi người dùng cần đúng độ dài chính xác (quảng cáo 15 giây, khung phát 30 giây): bản nhạc sẽ được cắt về đúng mục tiêu kèm đoạn fade-out ngắn. `"approx"` (mặc định) giữ nguyên độ dài đã tạo.
- Một bản nhạc đã bị cắt (bất kỳ mục tiêu nào dưới 30 giây, hoặc `exact`) không thể lấy được bản WAV, đồng bộ thời gian lời bài hát, ảnh bìa, video hoặc persona (`editable`, bên dưới). Khi người dùng có thể cần một trong các tệp đó, hãy yêu cầu 30 giây trở lên không kèm `exact`, để họ chọn bản thu, tạo các tệp đó từ bản thu chưa cắt, rồi mới cắt bản thu và bản WAV của nó về đúng độ dài chính xác bằng `beatra.audio.process` `trim` (tệp WAV vẫn giữ nguyên là WAV). `trim` chỉ xử lý âm thanh: đồng bộ thời gian lời bài hát và video vẫn giữ mốc thời gian của bản thu chưa cắt. Lệnh `trim` tạo ra một tệp mới và giữ nguyên tệp nguồn như cũ, vì vậy bản thu chưa cắt vẫn có thể tạo các tệp đó về sau.
- `duration_seconds` không thể kết hợp với `references` hoặc `reference_audio`. Để tạo nhạc từ các tham chiếu hoặc bản thu tham chiếu mà vẫn đạt được độ dài mong muốn, hãy tạo không kèm `duration_seconds`, sau đó điều chỉnh kết quả bằng `beatra.audio.process` `trim` hoặc `loop`.
- Luôn báo cáo độ dài thực tế từ kết quả (`clips[].audio.duration_seconds`). Một clip sẽ mang `requested_duration_seconds` khi đã gửi mục tiêu. Cảnh báo `duration_short` có nghĩa là bài hát kết thúc sớm hơn mục tiêu quá 3 giây: hãy thông báo điều đó. Kết quả nằm trong khoảng ±10% so với mục tiêu vẫn giữ nguyên độ dài thực tế. Với mức thiếu hụt lớn hơn, hãy đề xuất `extend` cho bài hát, và chỉ đề xuất `loop` cho nhạc nền: vòng lặp (loop) sẽ phát lại bản nhạc từ đầu.
- Đối với độ dài trên 360 giây, hoặc nhạc nền phải chạy nhiều phút, hãy tạo một đoạn ngắn hơn rồi `loop` nó (bên dưới).

## Một ca sĩ xuyên suốt nhiều bài hát: personas

- Sau khi người dùng thích giọng hát của một bài hát, `beatra.music.edit` với `operation: "create_persona"` sẽ lưu lại ca sĩ đó (tối đa 50 lần mỗi ngày cho mỗi tài khoản). Việc lưu lại cùng một bài hát sẽ trả về cùng một persona và bị tính phí lại, vì vậy hãy tái sử dụng `persona_id` bạn đã có. Gửi `source` (artifact của bài hát), `persona_name`, `persona_description` (mô tả chất giọng ca sĩ nghe như thế nào), tùy chọn `persona_style`, và tùy chọn một khoảng giọng hát 10–30 giây (`vocal_start_ms`, `vocal_end_ms`). Nếu không có khoảng này, Beatra sẽ chọn đoạn ca sĩ đang hát.
- `persona_id` từ kết quả sẽ được đưa vào các lệnh gọi `beatra.music.generate` tiếp theo dưới dạng `persona_id`, để các bài hát sau hướng tới cùng ca sĩ đó. Một ca sĩ được lưu từ bài hát sẽ có giọng gần giống giọng trong bài đó chứ không giống hệt hoàn toàn: hãy đề nghị người dùng nghe thử xuyên suốt cả bộ bài hát. Giữ lại ID này trong suốt cuộc hội thoại.
- Chỉ có thể lưu persona từ một bản nhạc do Beatra tạo ra từ văn bản: không thể lưu từ bản cover của âm thanh tải lên, bản nhạc tạo từ `references` âm thanh hoặc video, hay bản nhạc xây dựng trên một tệp tải lên. Nguồn như vậy sẽ bị từ chối với lỗi `persona_source_from_upload`.
- `persona_id` không thể kết hợp với `references`.

## Ca sĩ đã lưu

- `beatra.music.personas.create_from_song` và `beatra.music.edit` với `operation: "create_persona"` là cùng một thao tác trả phí; chỉ gọi một trong hai.
- Khi người dùng yêu cầu một ca sĩ đã lưu trong cuộc hội thoại trước đó, hãy gọi `beatra.music.personas.list` để tìm thay vì dựa vào `persona_id` nhớ mang máng.
- Chỉ truyền `persona_id` cho mô hình `beatra.music.generate` mà thẻ của nó có liệt kê `persona_id` trong `controls`.

## Tạo ca sĩ từ chính giọng hát của người dùng

Khi người dùng yêu cầu tạo bài hát bằng chính giọng của họ, hãy dùng ca sĩ đã được tạo sẵn từ giọng của họ nếu `beatra.music.personas.list` hiển thị một ca sĩ như vậy; nếu không, hãy tạo mới:

1. Chỉ chấp nhận chính giọng hát của người dùng, không chấp nhận giọng của người khác ngay cả khi có sự cho phép. Xác nhận điều này trước khi tải lên bất kỳ tệp nào và gửi `consent_attested: true`.
2. `beatra.music.personas.enroll_voice` (miễn phí) nhận bản thu giọng hát mộc (a cappella) của người dùng và trả về một cụm từ xác minh. Hiển thị cụm từ đó chính xác như kết quả trả về; người dùng sẽ thu âm lại cụm từ đó bằng chính giọng của họ.
3. `beatra.music.personas.verify_voice` (trả phí) sẽ kích hoạt ca sĩ. Trước tiên hãy hiển thị thẻ sản xuất kèm mức giá `music_voice_persona` trực tiếp. Nếu xác minh thất bại, phí sẽ được hoàn lại: lấy một cụm từ mới với cùng `enrollment_id` và đề nghị người dùng thu âm lại; mỗi lần xác minh mới là một lần gửi trả phí riêng trên một thẻ mới. Khi kết quả có kèm một bài hát mẫu, hãy trình bày bài hát đó.
4. Thời lượng, số lần thử và giới hạn số lượng ca sĩ được lấy từ các thẻ `music_voice_enrollment` và `music_voice_persona` cũng như từ từng kết quả.

## Chỉnh sửa một bản nhạc: `beatra.music.edit`

`source` là bản nhạc: một artifact từ `beatra.music.generate` hoặc từ lần chỉnh sửa trước, một tệp âm thanh đã tải lên, hoặc một URL. Mỗi lệnh gọi trả về toàn bộ bài hát mới dưới dạng các clip mới; bản gốc vẫn giữ nguyên như cũ.

| Thao tác | Tác dụng | Các trường |
|---|---|---|
| `extend` | Tiếp tục bài hát từ `continue_at_ms` (nằm trong bản nhạc; mặc định: 1 giây trước khi kết thúc) | `prompt`, `lyrics` cho phần mới (lời do người dùng viết hoặc phê duyệt), `title`, `vocal_gender`; `instrumental` cho bài hát đã tải lên |
| `replace_section` | Viết lại một khoảng thời gian và giữ nguyên phần còn lại | `start_ms`, `end_ms` (tối thiểu 10 giây, tối đa một nửa bản nhạc), `section_lyrics` (bắt buộc trừ trường hợp bản nhạc không lời Beatra chưa cắt: gửi các dòng lời hiện tại của khoảng đó khi chỉ thay đổi phần hát), `full_lyrics` (toàn bộ lời bài hát với các dòng của khoảng đó đã được thay thế: gửi trường này bất cứ khi nào lời của đoạn đó thay đổi, vì mặc định là lời cũ của bản nhạc; bắt buộc khi `editable` không phải native), `prompt` |
| `add_vocals` | Hát đè lên một bản nhạc không lời | `lyrics` (bắt buộc), `prompt`, `vocal_gender` |
| `add_instrumental` | Đệm nhạc cho một bản thu chỉ có giọng hát | `prompt` (bắt buộc: phong cách nhạc đệm) |
| `create_persona` | Lưu ca sĩ (xem ở trên) | `persona_name`, `persona_description`, `persona_style`, khoảng giọng hát |
| `deliverable` | Tạo một tệp bổ sung (bên dưới) | `kind`, `video_options` |

- Chỉ gửi các trường của thao tác bạn gọi; trường của thao tác khác sẽ bị từ chối.
- `vocal_gender` là `"m"` hoặc `"f"`. Nó làm tăng khả năng ra giọng đó, nhưng không đảm bảo chắc chắn.
- Thao tác `extend` không thể được chỉ định độ dài phần mới là bao nhiêu: hãy báo cáo thời lượng trả về làm độ dài thực tế.
- Host không thể nghe âm thanh. Hãy lấy điểm bắt đầu và kết thúc của một đoạn từ đồng bộ thời gian lời bài hát nếu có; nếu không, hãy hỏi người dùng đoạn đó bắt đầu và kết thúc ở phút và giây nào theo trình phát của họ hiển thị ("điệp khúc 1:05 đến 1:35"), quy đổi sang mili-giây và nêu rõ khoảng bạn đã dùng.
- `add_vocals` và `add_instrumental` luôn chấp nhận nguồn dài tối đa 8 phút và dung lượng tối đa 200 MB; `extend` và `replace_section` trên bản nhạc có `editable` không phải native cũng áp dụng giới hạn này.
- `replace_section` có thể làm thay đổi độ dài bài hát. Khi điều đó xảy ra, kết quả sẽ mang cảnh báo `section_length_changed` kèm số giây cũ và mới: hãy báo cho người dùng, vì mọi thứ được cắt theo mốc thời gian cũ (video, phụ đề) sẽ cần căn chỉnh lại thời gian.
- Không bao giờ tự ý nối chuỗi các lần chỉnh sửa: mỗi lần một chỉnh sửa, nghe thử, rồi người dùng quyết định bước tiếp theo. Không kéo dài (`extend`) một bài hát liên tiếp nhiều lần trong một lượt.
- Trường `editable` của clip cho biết Beatra có thể xử lý bản nhạc đó một cách tự nhiên (native) hay không: `{"native": true}` đối với các bản nhạc do Beatra tạo ra; `null` đối với bản nhạc đã bị cắt (xem mục Độ dài), bất kỳ kết quả `beatra.audio.process` nào, bài hát tải lên, hoặc bản nhạc cũ hơn. `extend`, `replace_section`, `add_vocals` và `add_instrumental` vẫn hoạt động trên các bản nhạc `null`. `deliverable` và `create_persona` cần `{"native": true}`; trên bất kỳ bản nhạc nào khác, chúng sẽ bị từ chối với lỗi `native_edit_unavailable` kèm bước tiếp theo của nó.
### Các tệp bổ sung cho bản nhạc đã chọn: `operation: "deliverable"`

Chỉ đề xuất các tệp này sau khi người dùng đã chọn một bản thu (take). Mỗi lần gọi chỉ dùng một `kind`:

| `kind` | Vai trò đầu ra | Công dụng |
|---|---|---|
| `lyrics_timing` | `lrc`, `srt` | Căn thời gian lời bài hát cho trình phát nhạc (LRC) và phụ đề cho trình dựng video (SRT). Cần một bài hát có giọng hát; bản nhạc không lời sẽ bị từ chối với lỗi `instrumental_has_no_lyrics`. |
| `cover_image` | `cover` | Ảnh bìa bổ sung (50 lượt mỗi ngày trên mỗi tài khoản). |
| `video_mp4` | `video` | Video bài hát phát trên nền ảnh bìa (MP4). `video_options.author` và `video_options.brand_text` (mỗi trường tối đa 50 ký tự) sẽ hiển thị trong video. |
| `wav` | `wav` | Phiên bản WAV do chính mô hình tạo nhạc xuất ra, dùng để chỉnh sửa hoặc phát hành. Đây không phải bản phối đã master: tuyệt đối không gọi là bản đã master. |

Với bản nhạc có `editable: null` cần định dạng WAV, hãy dùng `beatra.audio.process` với `operation: "convert_format"`, `format: "wav"` để thay thế. Đó là tệp WAV của cùng dữ liệu âm thanh đó, không phải phiên bản chất lượng cao hơn: hãy nói rõ điều này. Để giữ cả phiên bản WAV lẫn bản cắt hoặc bản lặp, hãy tạo tệp WAV từ bản thu nguyên vẹn chưa cắt, tuyệt đối không tạo từ bản đã cắt hoặc đã lặp, sau đó mới cắt hoặc lặp trên tệp WAV đó: thao tác `trim` sẽ giữ nguyên định dạng WAV; hãy truyền `format: "wav"` khi dùng `loop`, nếu không kết quả trả về sẽ là định dạng FLAC.

## Hoàn thiện và tách âm thanh: `beatra.audio.process`

`source` là một tệp âm thanh: một bản nhạc Beatra, một tệp tải lên, hoặc một URL. Mỗi lần gọi thực hiện một `operation` chính. `trim`, `loop`, `fade`, `normalize_loudness`, và `convert_format` chấp nhận các bước hoàn thiện tùy chọn trong cùng một lần gọi, luôn được áp dụng theo thứ tự sau: thao tác chính → làm mờ (`fade_in_ms`, `fade_out_ms`, `fade_curve`) → độ lớn âm thanh (`loudness_lufs`, `true_peak_db`) → định dạng (`format`, `sample_rate`, `bitrate_kbps`, `channels`); đầu ra của chúng có vai trò là `main`. `bitrate_kbps` yêu cầu `format` phải được đặt thành `mp3`, `ogg`, hoặc `m4a` trong cùng lần gọi. `isolate_voice` chỉ nhận các trường định dạng, và `separate_stems` chỉ nhận `mode`.

| Thao tác | Tác dụng | Các trường |
|---|---|---|
| `trim` | Giữ lại một khoảng thời lượng | `start_ms` (mặc định là 0), và `end_ms` hoặc `target_duration_ms`, nằm trong phạm vi của tệp (khoảng hoặc đích vượt quá điểm kết thúc của tệp sẽ bị từ chối; hãy dùng `loop` để kéo dài âm thanh) |
| `loop` | Lặp lại một khung đoạn tới độ dài mong muốn | `target_duration_ms` (cắt kết quả tại thời lượng đích) hoặc `loop_count` (2–100: khung đoạn sẽ phát tổng cộng bấy nhiêu lần, và kết quả kết thúc đúng tại điểm cuối của khung đoạn); khung đoạn `loop_start_ms`, `loop_end_ms` (từ 4 giây đến 60 phút; mặc định: toàn bộ tệp); `crossfade_ms` (50–3000); `end_with_fade` (mặc định là true: một đoạn nhỏ dần ngắn ở cuối, trừ khi bạn truyền `fade_out_ms`, khi đó giá trị này sẽ quyết định) |
| `fade` | Làm lớn dần ở đầu và nhỏ dần ở cuối | `fade_in_ms`, `fade_out_ms` (mỗi trường 0–30000), `fade_curve` |
| `normalize_loudness` | Đặt độ lớn âm thanh tích hợp | `loudness_lufs` (−30 đến −9, mặc định −14), `true_peak_db` (−9 đến 0, mặc định −1) |
| `convert_format` | Thay đổi định dạng tệp | `format`: `mp3`, `wav`, `ogg`, `flac`, `m4a`, hoặc `ulaw_8k_wav` (âm thanh điện thoại 8 kHz); `sample_rate` (8000, 16000, 22050, 24000, 32000, 44100, hoặc 48000); `bitrate_kbps` (64, 128, 192, 256, hoặc 320; chỉ dùng với `format` là mp3, ogg, hoặc m4a; m4a tối đa 256; ogg dao động quanh mức này); `channels` |
| `separate_stems` | Tách lớp một bài hát | `mode`: `two_stem` (các vai trò `vocals`, `instrumental`) hoặc `multi_stem` (các vai trò `stem:vocals`, `stem:drums`, `stem:bass`, `stem:guitar`, `stem:piano`, `stem:other`) |
| `isolate_voice` | Loại bỏ nhạc nền và tiếng ồn phía sau giọng nói (vai trò đầu ra `voice`) | chỉ các trường định dạng |

Giới hạn và những gì cần báo cáo:

- `trim`, `loop`, `fade`, `normalize_loudness`, `convert_format`: tính phí theo từng lần gọi, tệp nguồn tối đa 60 phút và 300 MB, kết quả tối đa 60 phút, 50 lần gọi mỗi ngày trên mỗi tài khoản (các lần gọi thất bại cũng được tính), và chỉ xử lý từng tác vụ một (hãy chờ tác vụ đang chạy bằng `beatra.tasks.get`). Các trường làm mờ, độ lớn âm thanh và định dạng được gửi trong cùng một lần gọi sẽ không tính thêm phí riêng.
- Thao tác `loop` trả về `metrics.seam_score` (0–1; càng cao thì mối nối càng mượt). Hãy diễn đạt bằng ngôn ngữ dễ hiểu kèm độ dài thực tế ("độ mượt tại điểm nối khi lặp lại: 0.91 trên 1, điểm càng cao càng mượt"). Theo kinh nghiệm thực tế, nếu dưới khoảng 0.85 thì điểm nối có thể bị nghe thấy: hãy đề xuất một khung đoạn khác hoặc giá trị `crossfade_ms` dài hơn. Giá trị này là `null` khi kết quả không dài hơn khung đoạn, tức là không có phần nào bị lặp lại: để có kết quả ngắn hơn khung đoạn, hãy dùng `trim`.
- Khi game engine hoặc trình phát tự lặp lại chính tệp đó, hãy truyền `loop_count` (số lần lặp nguyên gần nhất với mục tiêu) thay cho `target_duration_ms`, cùng với `end_with_fade: false`: khi đó tệp sẽ kết thúc đúng tại điểm cuối của khung lặp, giúp điểm khởi phát lại của engine nối đúng hai điểm giống như các lần lặp bên trong nó, chỉ là không có crossfade. Hãy báo cáo độ dài thực tế.
- Một bản thu được tạo với `duration_seconds` dưới 30, hoặc với `exact`, vốn đã kết thúc bằng một đoạn nhỏ dần ngắn, và việc lặp lại hoặc trình phát tự lặp sẽ lặp lại đoạn nhỏ dần đó ở mọi mối nối. Đối với nhạc nền sẽ dùng để lặp hoặc do engine hay trình phát tự lặp lại, hãy truyền `duration_seconds` từ 30 trở lên mà không dùng `duration_fit`, sau đó tạo độ dài mong muốn bằng `loop` hoặc `trim`. Khi một bản thu như vậy đã bị cắt sẵn, hãy đặt điểm kết thúc khung lặp (`loop_end_ms`) trước 2 giây cuối cùng của nó.
- Phần độ lớn âm thanh trả về `loudness_lufs` và `true_peak_db` đo được thực tế; với âm thanh có nhiều đỉnh biên độ cao (peaky), kết quả có thể nhỏ hơn mức mục tiêu và `metrics.peak_limited` có giá trị true. Hãy báo cáo các giá trị đo được thực tế, không báo cáo giá trị mục tiêu.
- `separate_stems`: bài hát tối đa 10 phút và 100 MB, 20 lần mỗi ngày trên mỗi tài khoản. Mỗi lần tách đều là một tác vụ tính phí mới, kể cả đối với tệp đã tách trước đó: khi người dùng yêu cầu lại các stem đã được cung cấp trong cuộc hội thoại này, hãy gửi lại các tệp đó thay vì tách lại. Các stem được tách bằng mô hình: hãy lưu ý rằng vẫn có thể nghe thoáng thấy một chút âm thanh của phần này lọt sang phần khác (trong bản nhạc đệm vẫn còn vương vết giọng hát): điều đó là bình thường khi tách lớp. Stem `vocals` của một bản nhạc không lời sẽ gần như im lặng, còn dàn dây, synth, pad và giai điệu chiptune sẽ nằm trong stem "other" (`stem:other`). Các stem trả về ở định dạng gốc của quá trình tách: hãy chuyển đổi từng tệp bằng `convert_format` khi cần định dạng khác (mỗi stem là một lần gọi tính phí riêng).
- `isolate_voice`: âm thanh tối đa 2 phút, tính phí theo mỗi phút đã bắt đầu xử lý; hãy cắt ngắn tệp dài hơn trước khi dùng.

## Các lỗi cần xử lý

Hãy giải thích cho người dùng biết vấn đề xảy ra bằng ngôn ngữ tự nhiên, dễ hiểu theo ngôn ngữ của họ, không kèm tên công cụ hay tên trường. Chỉ làm theo `details.next_step` khi nó chỉ định một công cụ mà Skill này sử dụng và có mặt trong danh sách `tools`. Đọc lý do từ `details.reason`; các giới hạn dưới đây đi kèm với mã lỗi `rate_limited`.
Sau khi bị từ chối, hãy sửa lại nội dung mà bước tiếp theo chỉ ra trước khi gửi lại, kèm theo một `client_request_id` mới cho các tham số đã thay đổi; đối với các lý do cần chờ rồi thử lại dưới đây, hãy gửi lại sau khi đã chờ.

| `details.reason` | Cách xử lý |
|---|---|
| `option_not_available` | Tùy chọn này hiện chưa khả dụng: hãy tiếp tục mà không dùng nó. |
| `option_not_supported_for_model` | Mô hình đã chọn không hỗ trợ các trường này: hãy bỏ chúng đi và giữ nguyên mô hình đã chọn, hoặc hỏi người dùng trước khi chuyển sang bước tiếp theo để dùng một mô hình có hỗ trợ. |
| `conflicting_options` | Làm theo bước tiếp theo; tuyệt đối không bỏ qua bản tham chiếu, lời bài hát hoặc ca sĩ của người dùng nếu chưa hỏi ý kiến. |
| `invalid_time_range`, `section_too_short`, `section_too_long` | Đọc thời lượng của tệp nguồn và truyền vào một khoảng hợp lệ; thông báo lỗi sẽ cho biết giá trị nào sai (khoảng vượt quá điểm kết thúc, kết quả dưới 1 giây, khung lặp dưới 4 giây hoặc trên 60 phút, crossfade hoặc các đoạn làm mờ quá dài). Tác vụ cũng có thể thất bại theo cách này khi âm thanh sau giải mã hơi ngắn hơn thời lượng niêm yết: hãy kết thúc khoảng sớm hơn một chút. |
| `source_not_beatra_music`, `native_edit_unavailable` | Bản nhạc này không phải là bản thu nguyên vẹn chưa cắt do Beatra tạo ra. Để lấy WAV, hãy dùng `convert_format`. Căn thời gian lời bài hát, ảnh bìa, video và nhân vật giọng hát (persona) đều cần một bản thu nguyên vẹn chưa cắt do Beatra tạo: hãy đề xuất tạo chúng từ một bản thu như vậy, hoặc thông báo bản nhạc này không thể nhận được các tệp đó. |
| `source_wrong_type` | Nguồn không phải là tệp âm thanh: hãy gửi tệp âm thanh của bài hát (tệp lời bài hát và video không phải là âm thanh). |
| `persona_source_from_upload`, `persona_not_found` | Hãy dùng một bản nhạc được tạo ra từ hệ thống, hoặc tạo nhân vật giọng hát (persona) trước. |
| `persona_unavailable` | Không thể lưu bản thu này làm ca sĩ: hãy báo cho người dùng và đề xuất một bản thu khác. |
| `instrumental_has_no_lyrics`, `lyrics_required` | Hãy dùng một bài hát có giọng hát, hoặc hỏi người dùng cung cấp lời bài hát. |
| `audio_too_long`, `audio_too_large` | Hãy dùng tệp ngắn hơn hoặc dung lượng nhỏ hơn, theo chỉ dẫn của bước tiếp theo. |
| `output_too_large` | Hãy yêu cầu kết quả ngắn hơn hoặc một định dạng nén chẳng hạn như mp3. |
| `bitrate_needs_lossy_format`, `bitrate_too_high` | Chỉ truyền `bitrate_kbps` với định dạng mp3, ogg hoặc m4a, và tối đa 256 đối với m4a. |
| `daily_limit` | Đã đạt giới hạn hằng ngày: hãy thử lại sau 00:00 UTC (08:00 giờ Bắc Kinh). |
| `one_at_a_time`, `admission_busy` | Một tác vụ âm thanh khác của người dùng đang chạy hoặc đang khởi động: hãy chờ tác vụ đó bằng `beatra.tasks.get`, sau đó thử lại. |
| `audio_silent`, `audio_duration_unknown`, `source_not_ready` | Hãy kiểm tra hoặc tải lại tệp. |

Một tác vụ thất bại sau khi đã được tiếp nhận sẽ được hoàn phí; hãy báo cáo lỗi thất bại cùng khoản hoàn phí mà tác vụ hiển thị, và chỉ đề nghị thử lại khi người dùng muốn.
