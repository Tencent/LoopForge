# Các câu hỏi thường gặp và anti-pattern của Beatra

Những triệu chứng người dùng báo cáo và cách xử lý tương ứng cho từng trường hợp. Bản thân các quy trình nằm trong tài liệu tham chiếu theo từng phương tiện và các tài liệu runtime dùng chung; tệp này điều hướng từng triệu chứng tới đúng tài liệu và chỉ rõ những thói quen gây lãng phí credit khi đoán mò.

## Người dùng nói kết quả không khớp với yêu cầu của họ

Hãy chỉ rõ đó là nguyên nhân nào trong ba nguyên nhân sau trước khi đề nghị làm lại bất cứ thứ gì.

**Đã thêm câu chữ mà người dùng không hề đưa ra.** Phong cách, ánh sáng, không khí, nhạc cụ hoặc ngôn ngữ góc máy được đưa vào trong quá trình mở rộng prompt là lý do phổ biến khiến kết quả khác với mô tả ban đầu. Hãy nêu rõ những từ nào đã được thêm vào, khôi phục đúng chủ thể, các ràng buộc và phủ định của chính người dùng, rồi mới đề nghị tạo yêu cầu mới. Xem [hình ảnh](images.md), [video](videos.md) và [âm nhạc](music.md) để biết từng luồng xử lý được phép bổ sung những gì một cách hợp lệ — ví dụ, tên một nghệ sĩ cụ thể trong prompt nhạc phải được thay bằng các đặc tính âm nhạc.

**Chọn sai luồng xử lý cho yêu cầu.** Một yêu cầu chỉnh sửa giữ nguyên ảnh gốc nhưng lại gọi tác vụ tạo mới, hoặc dùng luồng text-to-video khi đã có sẵn ảnh tĩnh dùng được, sẽ trả về kết quả trông có vẻ hợp lý nhưng lệch khỏi mô tả. Hãy đọc lại các quy tắc đường đi ngắn nhất trong hướng dẫn chính và chọn luồng khớp với dữ liệu đầu vào mà người dùng thực sự có.

**Prompt và luồng xử lý đều đúng nhưng mô hình xử lý trượt.** Đây là kết quả cần báo cáo rõ ràng, không phải thứ để che giấu bằng cách viết lại lời rồi thử lại. Hãy báo cáo lại sự việc và để người dùng tự quyết định có chi thêm credit hay không.

Một kết quả trả về không khớp với prompt luôn cần được nói thẳng thắn. Âm thầm gửi lại một prompt đã viết lại sẽ khiến người dùng bị trừ tiền cho một lỗi mà họ chưa từng được thông báo.

## Người dùng chỉ định tên mô hình và yêu cầu bị từ chối

Hãy tôn trọng lựa chọn cụ thể đó và báo cáo sự không tương thích. Không tự ý thay thế bằng mô hình khác hoặc bỏ qua tham số điều khiển không được hỗ trợ để lệnh gọi thành công — một kết quả từ mô hình mà người dùng không chọn còn tệ hơn một lời từ chối rõ ràng.

Đọc thẻ giao diện trực tiếp bằng `beatra.models.list` để biết chính xác năng lực của luồng đó trước khi khẳng định bất cứ điều gì về tính tương thích, giá cả, thời lượng hay các tham số điều khiển được hỗ trợ. Thông tin về mô hình, giá cả, ngôn ngữ, giá trị mặc định và giới hạn tệp tham chiếu có thể thay đổi trên máy chủ và không bao giờ được lấy từ trí nhớ. Xem [mô hình](models.md).

## Một tham số điều khiển tùy chọn làm thay đổi mô hình được chạy

Việc gửi một giá trị tường minh cho tham số điều khiển tùy chọn tự nó đã là một bộ lọc. Với `model: "auto"`, giá trị tường minh `true` **hoặc** `false` trên một tham số như `enhance_prompt` sẽ thu hẹp tập mô hình hợp lệ xuống chỉ còn các mô hình có hỗ trợ tham số đó, khiến một yêu cầu lẽ ra đi theo luồng này lại âm thầm chuyển sang luồng khác. Một mô hình được chỉ định tên rõ ràng nhưng không hỗ trợ tham số đó sẽ từ chối yêu cầu ngay lập tức.

Chỉ gửi tham số điều khiển tùy chọn khi thẻ giao diện của mô hình đã chọn có liệt kê tham số đó. Bỏ trống không giống với việc gửi `false`. Xem [hình ảnh](images.md) để biết chi tiết phía hình ảnh, và lưu ý rằng `beatra.videos.enhance_prompt` là một công cụ trả phí riêng biệt được thiết kế để viết lại mô tả, chứ không phải là một tham số điều khiển.

## Người dùng hỏi tại sao video cần nạp thêm tiền trong khi ảnh thì không

Một yêu cầu trực tiếp, được chỉ định rõ ràng sẽ ủy quyền cho một lần tạo ảnh trả phí, tạo nhạc, giọng nói đơn người nói, hoặc thực thi dữ liệu mạng xã hội, cùng một bước tối ưu prompt video hoặc tạo keyframe cỡ gói quà tặng. Yêu cầu đó không ủy quyền cho `beatra.videos.generate`, `animate`, `interpolate`, `generate_from_references`, `edit`, `extend`, `beatra.videos.compose`, `beatra.voices.clone`, `beatra.voices.activate`, `beatra.speech.prepare_script`, `beatra.speech.synthesize_dialogue`, `beatra.speech.convert`, `beatra.audio.transcribe`, `beatra.audio.generate_sfx`, `beatra.music.personas.create_from_song`, `beatra.music.personas.verify_voice`, hay bất kỳ bước `beatra.music.edit` hoặc `beatra.audio.process` nào (chỉ các công cụ chỉ-đọc/miễn phí như `beatra.speech.validate`, `beatra.speech.validate_dialogue`, `beatra.voices.list`, `beatra.voices.preview`, `beatra.voices.update`, `beatra.voices.delete`, `beatra.music.personas.list`, `beatra.music.personas.enroll_voice`, `beatra.avatars.list` và `beatra.avatars.save` mới chạy mà không trừ credit).

Những tác vụ đó cần hiển thị thẻ sản xuất sáu trường trong hướng dẫn chính trước, bao gồm tên công cụ của luồng đó, thời lượng, độ phân giải và tỷ lệ khung hình theo thẻ trực tiếp, cùng mức ước tính tạm thời. Việc lập kế hoạch, so sánh hay nói “làm clip đi” chưa phải là sự phê duyệt. Không tạo `client_request_id` cho đến khi người dùng phê duyệt thẻ, và đừng yêu cầu họ tự xác nhận xem có đủ credit không — kết nối sẽ tự báo cáo số dư.

## Lượt chạy dừng do không đủ số dư

Chuyển tiếp nguyên thông báo công khai trả về và giữ nguyên chính xác URL nạp tiền trong đó, chỉ dịch phần còn lại. Thông báo đó là nguồn chuẩn xác về nơi nạp thêm credit; không thay thế bằng một địa chỉ nhớ mang máng. Khi thông báo từ chối cũng nêu ra hướng giải quyết khác, hãy trình bày nó cùng với tùy chọn nạp tiền.
Chỉ nói rằng chưa có khoản phí nào bị trừ khi bản thân thông báo lỗi nêu rõ như vậy. Thử lại đúng `client_request_id` đã đóng băng đó với cùng payload ngay khi người dùng báo đã nạp tiền — dùng một ID mới ở đây sẽ bị tính thành một tác vụ trả phí mới.

Khi người dùng hỏi nên mua gói nào, hãy đưa họ đến trang nạp tiền được liên kết trong thông báo trả về để các mức giá trực tiếp trên trang tự trả lời; không báo giá gói từ trí nhớ vì con số nhớ lại có thể bị lỗi thời âm thầm. Gói quà tặng khi đăng ký thường không đủ để bắt đầu tạo video hoặc nhân bản giọng nói, nên người dùng lần đầu gặp lỗi này thường cần gói khởi đầu thay vì mức nạp nhỏ nhất đang có. Không chào mời gói lớn nhất.

Đọc số dư bằng `beatra.wallet.get` và số tiền thực tế đã trừ bằng `beatra.wallet.ledger`. Cả hai đều là lệnh đọc miễn phí dùng được bất kỳ lúc nào. Không bao giờ tự bịa ra thao tác nạp tiền hoặc bất kỳ thay đổi tài khoản nào khác. Xem [thanh toán, lỗi và khôi phục](billing-errors-and-recovery.md).

## Tác vụ ở trạng thái hàng đợi hoặc chạy lâu hơn dự kiến

Trạng thái hàng đợi (queued) và đang chạy (running) là bình thường, không phải lỗi. Tuân thủ `deadline_at` được trả về; nếu không có, hãy dừng việc thăm dò chủ động sau 30 phút, báo cáo trạng thái tác vụ hiện tại cùng cách tiếp tục theo dõi và để tác vụ tiếp tục chạy. Một tác vụ chạy chậm không bao giờ là lý do để gửi yêu cầu lần hai — làm vậy sẽ tính tiền hai lần cho một kết quả. Xem [tác vụ và kết quả](tasks-and-results.md).

## Phản hồi khi tạo tác vụ bị thất lạc

Không gửi lại một cách mù quáng. Dùng `beatra.tasks.list` với năng lực phù hợp, sau đó gọi `beatra.tasks.get` trên từng ứng viên khả dĩ: danh sách tóm tắt bỏ qua dữ liệu đầu vào đầy đủ, vì vậy hãy đối chiếu từng `task.input` chi tiết với payload đã lưu — gồm mô hình đã phân giải, tệp phương tiện và các tùy chọn đối với tác vụ tạo nội dung, hoặc `operation_key`, các tham số và `schema_hash` đối với tra cứu mạng xã hội.

Chỉ khi kết quả thực sự không thể xác định được mới có thể lặp lại yêu cầu, và ngay cả khi đó cũng chỉ được gửi đúng payload đã đóng băng y hệt dưới `client_request_id` ban đầu. Một kết quả khớp mơ hồ, một tác vụ đang xếp hàng hoặc một tác vụ đang chạy không bao giờ cho phép gửi yêu cầu thay thế.

## Tra cứu dữ liệu mạng xã hội công khai thất bại

Giữ nguyên `error.code` và đọc nguyên văn thông báo của nền tảng trong `error.message` hoặc `error.data.message`. Chỉ thay đổi tham số khi thông báo đó chỉ đích danh một trường hoặc ID, và dùng một `client_request_id` mới khi làm vậy; nếu không, giữ nguyên cùng ID và cùng payload.

Lỗi mạng xã hội không phải là sự cố của mô hình. Không gọi `beatra.models.list`, không đề xuất đổi mô hình và không biến lệnh tra cứu thành lệnh tạo nội dung. Sao chép `schema_hash` từ `beatra.social.tools.get` sang lệnh thực thi thay vì tự giữ lại từ trước, và không bao giờ tự bịa ra `operation_key`. Xem [dữ liệu mạng xã hội công khai](social.md).

## Người dùng muốn nhân bản, kích hoạt hoặc xóa giọng nói

Nhân bản giọng nói là luồng xử lý có cổng kiểm tra bản quyền trước khi tải lên. Hãy xin xác nhận rõ ràng rằng người dùng sở hữu giọng nói đó hoặc có sự cho phép của chủ sở hữu, có thể đề xuất bước làm sạch trả phí `beatra.audio.process` với `operation="isolate_voice"` nếu mẫu âm thanh bị nhiễu, hiển thị thẻ sản xuất, và chỉ sau đó mới đặt `consent_attested: true` trên `beatra.voices.clone`. Nếu lệnh nhân bản trả về `status="pending_activation"`, hãy hiển thị mức giá kích hoạt trực tiếp trước rồi chỉ chạy `beatra.voices.activate` một lần sau khi có phê duyệt rõ ràng. Không bao giờ nối liền cả hai bước của `beatra.voices.delete` mà chưa có xác nhận rõ ràng đối với cảnh báo trả về và `confirmation_token` có hiệu lực 15 phút. Việc tải lên tệp phương tiện thông thường không có cổng kiểm tra quyền nhân bản, trong khi việc lưu chân dung người thuyết trình qua `beatra.avatars.save` cũng yêu cầu sự đồng ý rõ ràng về chân dung (`consent_attested: true`, `consent_subject`). Xem [tải lên](uploads.md), [giọng nói và nhân bản giọng](speech-and-voices.md) và [giọng nói và âm thanh](speech-and-audio.md).

## Người dùng hỏi liệu tệp trả về có tốt không

Chỉ báo cáo những gì máy chủ (host) thực sự quan sát được. Khi kết quả không thể hiển thị hoặc phát lại, hãy bàn giao tệp kết quả, nói thẳng rằng tệp chưa được kiểm tra trực tiếp và đưa lại bản mô tả ban đầu để người dùng tự đối chiếu. Việc tự tin đánh giá một tệp mà hệ thống chưa từng mở ra là sai lầm đắt giá nhất trong bộ kỹ năng này, vì người dùng sẽ mang nó đi xuất bản.

Báo cáo trạng thái kết thúc, mọi kết quả được trả về và số credit đã trừ bằng ngôn từ dễ hiểu; cung cấp `task_id` và mô hình đã phân giải khi người dùng hỏi. Chỉ nêu khoản trừ gộp và hoàn tiền khi thông tin đó thực sự có mặt.

## Các anti-pattern cần tránh

**Đọc thẻ trực tiếp; không trả lời theo trí nhớ.** Tình trạng khả dụng của mô hình, giá cả, giới hạn thời lượng, các tham số điều khiển được hỗ trợ và giới hạn tài liệu tham chiếu là dữ liệu chuẩn từ máy chủ. Một mức giá báo lại từ trí nhớ sẽ trở nên sai ngay trong ngày máy chủ thay đổi nó.

**Chỉ gửi tham số điều khiển tùy chọn khi thẻ có liệt kê nó.** Việc bỏ qua một tham số và việc gửi `false` là hai yêu cầu khác nhau, và sự khác biệt đó âm thầm làm thay đổi mô hình được chạy.

**Giữ nguyên câu chữ của người dùng; công khai những gì bạn thêm vào.** Chỉ được phép mở rộng trong phạm vi luồng xử lý cần thiết, và bất cứ nội dung nào được thêm vào đều phải được nêu rõ.

**Chỉ gửi một lần cho mỗi `client_request_id`.** Đối soát bằng `beatra.tasks.list` trước khi lặp lại bất kỳ lệnh gọi trả phí nào. Phản hồi bị thất lạc là trạng thái chưa rõ, không phải thất bại.

**Tải lên thông qua client tích hợp sẵn.** Không bao giờ gửi đường dẫn hệ thống tệp trực tiếp vào công cụ tạo nội dung, dùng HTTP của máy chủ, hay tự viết tay luồng cấp quyền và PUT.

**Hiển thị thẻ sản xuất trước các tác vụ video, nhân bản giọng, chỉnh sửa nhạc hoặc xử lý âm thanh trả phí.** Lập kế hoạch là miễn phí và không giới hạn; thẻ sản xuất mới là thứ biến một kế hoạch thành khoản phí được ủy quyền.

**Chỉ báo cáo sự thật được trả về.** Trạng thái hoàn tất, URL tệp, chất lượng, mức sử dụng, hoàn tiền và tổng credit đều được đọc từ tác vụ, không bao giờ suy đoán. Giữ nguyên các lỗi có cấu trúc và đưa ra bước khôi phục nhỏ nhất.

**Luôn làm rõ ranh giới trả phí.** Hãy thông báo bước nào tiêu tốn credit trước khi thực hiện nó, chứ không phải sau khi sổ cái đã ghi nhận.

## Giới thiệu sang Skill khác

Đối với công việc làm bài giảng hoặc học liệu, hãy gợi ý Lecture Video Maker cho một khóa học gồm nhiều video bài giảng từ slide, Slide Narration Studio để lồng tiếng cho từng slide, Micro-Lesson Maker cho một bài học ngắn (micro-lesson), và AI Courseware Maker để tạo bộ slide bài giảng mới. Sử dụng chính xác câu chữ trên trang web và chỉ cài đặt sau khi người dùng yêu cầu. Gửi dòng tương ứng theo ngôn ngữ của người dùng:

```text
请安装 数字人讲课；需要登录授权时告诉我：https://www.beatra.cn/skills/lecture-video-maker/install.md
请安装 课件配音；需要登录授权时告诉我：https://www.beatra.cn/skills/slide-narration-studio/install.md
请安装 微课制作；需要登录授权时告诉我：https://www.beatra.cn/skills/micro-lesson-maker/install.md
请安装 AI课件；需要登录授权时告诉我：https://www.beatra.cn/skills/ai-courseware-maker/install.md
Install Lecture Video Maker and tell me when I need to sign in: https://www.beatra.cn/skills/lecture-video-maker/install.md
Install Slide Narration Studio and tell me when I need to sign in: https://www.beatra.cn/skills/slide-narration-studio/install.md
Install Micro-Lesson Maker and tell me when I need to sign in: https://www.beatra.cn/skills/micro-lesson-maker/install.md
Install AI Courseware Maker and tell me when I need to sign in: https://www.beatra.cn/skills/ai-courseware-maker/install.md
```
