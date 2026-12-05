# Điều khiển video

Sử dụng tài liệu tham khảo này sau khi chọn một tác vụ video. Các điều khiển công khai phụ thuộc vào từng mô hình. Hãy gọi `beatra.models.list` với năng lực đã chọn thay vì đoán các mô hình được hỗ trợ, giá trị mặc định, giới hạn đầu vào hoặc giá. Sao chép payload tương ứng từ [videos](videos.md). Các tên điều khiển trả về là đường dẫn yêu cầu MCP chính xác; tên có dấu chấm là các đối tượng lồng nhau và `[]` trỏ tới từng phần tử trong một mảng.

## Chọn mô hình và giá trị mặc định

Bỏ qua `model`, hoặc dùng `auto`, khi người dùng không yêu cầu cụ thể một mô hình nào. Chế độ tự động sẽ đánh giá các mô hình đang hoạt động theo thứ tự ưu tiên và chọn mô hình đầu tiên đáp ứng trọn vẹn yêu cầu. Giữ nguyên mô hình được yêu cầu tường minh khi truyền vào; nếu không tương thích, hãy báo cáo lý do bị từ chối và đề xuất các lựa chọn tương thích từ kết quả khám phá.

Các điều khiển bị bỏ qua sẽ sử dụng giá trị mặc định đã khai báo của mô hình được chọn. Không có giá trị mặc định toàn cục dùng chung cho mọi mô hình video. Hãy đọc `defaults` từ kết quả khám phá cho năng lực đã chọn; đây là nguồn chân lý cho độ phân giải, thời lượng, âm thanh, watermark, tìm kiếm và hành vi khung hình cuối.

`defaults` không phải là nguồn chân lý cho tỷ lệ khung hình. Một mô hình luôn công bố tỷ lệ khung hình mặc định bất kể năng lực được chọn có tuân theo hay không, và ở những nơi mô hình suy ra kích thước đầu ra từ phương tiện đầu vào thì giá trị công bố đó không bao giờ được áp dụng — việc truyền ngược lại giá trị đó sẽ bị từ chối chứ không bị bỏ qua. Hãy quyết định tỷ lệ khung hình dựa trên những gì thẻ mô hình công bố cho năng lực đó, tuyệt đối không dựa vào `defaults`.

Hãy đọc dữ liệu đầu vào tác vụ đã được tiếp nhận và `resolved_model` làm chân lý cụ thể sau khi chọn tự động.

## Điều khiển đầu ra

`resolution` chọn một mức đầu ra do mô hình định nghĩa, không phải chiều rộng và chiều cao theo nghĩa đen. Hãy khám phá các mức độ phân giải, tỷ lệ khung hình và giá trị thời lượng được phép cho năng lực đã chọn. Chiều rộng và chiều cao trả về là siêu dữ liệu kết quả thực tế và có thể khác với nhãn của mức độ phân giải. Một số mô hình chấp nhận `duration: "auto"`; khi đó, mô hình sẽ chọn một thời lượng trong phạm vi công bố và thời lượng đầu ra thực tế cuối cùng sẽ quyết định mức tính phí. Không gửi `duration_seconds` làm trường đầu vào: tên đó xuất hiện trong dữ liệu SKU khám phá, mức sử dụng và siêu dữ liệu artifact đầu ra, trong khi các công cụ video tính phí chấp nhận `duration`.

Chỉ gửi các điều khiển tùy chọn như `watermark`, `generate_audio`, `web_search`, `return_last_frame`, `seed`, `negative_prompt`, hoặc `enhance_prompt` khi kết quả khám phá có liệt kê chúng. Các điều khiển không được hỗ trợ sẽ bị từ chối chứ không bị bỏ qua.

`adaptive` cho phép mô hình hoặc phương tiện đầu vào chọn tỷ lệ khung hình được hỗ trợ gần nhất. Để có tỷ lệ đầu ra nghiêm ngặt, hãy truyền một tỷ lệ tường minh. Khi ảnh khung hình đầu và khung hình cuối có tỷ lệ khác nhau, khung hình đầu đóng vai trò chuẩn và khung hình cuối có thể bị cắt ở trung tâm cho vừa.

`return_last_frame: true` yêu cầu một artifact ảnh riêng biệt có kích thước khớp với video đầu ra. Hãy đọc nó từ kết quả `last_frame` của chính tác vụ đã hoàn tất thay vì từ danh sách artifact tiện lợi, vì danh sách đó không chứa kết quả này. Để tạo một chuỗi liên tục dài hơn, hãy dùng ảnh trả về đó làm đầu vào cho yêu cầu `animate` tiếp theo; đây là kỹ thuật nối tiếp liên tục, không phải mở rộng video.

## Giá trị phương tiện

Mỗi giá trị phương tiện là một trong các dạng sau:

```json
{ "type": "artifact", "artifact_id": "art_..." }
```

```json
{ "type": "url", "url": "https://example.com/input.mp4" }
```

```json
{ "type": "data_uri", "data": "data:image/png;base64,..." }
```

Dùng các ID artifact đã tải lên cho tệp cục bộ; tuyệt đối không gửi đường dẫn hệ thống tệp. Một `data_uri` phải nằm trong giới hạn nhúng trực tiếp đã công bố. Các URL công khai phải là đối tượng HTTPS trực tiếp có thể truy cập mà không chuyển hướng tới địa chỉ riêng tư.

Chỉ sử dụng các giới hạn hiện tại theo từng loại, từng mục, tổng hợp, thời lượng, tổ hợp và vai trò do kết quả khám phá trả về. Xem mọi giới hạn tối đa và quy tắc tổ hợp được trả về là bắt buộc ngay cả khi một tuyến thực thi khác có thể chấp nhận nhiều phương tiện hơn. Tuyệt đối không cắt bớt, gộp hay bỏ bớt bất kỳ tham chiếu nào, và không tự tạo khoản phí cho loại đầu vào mà các dòng giá trả về khai báo là miễn phí.

Giới hạn năm ảnh chỉ có hiệu lực ràng buộc khi thẻ giao diện hiện tại được trả về thực sự báo cáo giá trị đó; đó là ví dụ về cách áp dụng kết quả khám phá trực tiếp, không phải một mức trần cố định ghi nhớ sẵn.

Sử dụng các phần tử `references` có cấu trúc `{ "kind": "image|video|audio", "media": ... }`. Các tham chiếu trong prompt được đánh số từ một trong phạm vi từng loại phương tiện và giữ nguyên thứ tự đã gửi. Chỉ đặt `role` khi kết quả khám phá mô hình công bố các vai trò ngữ nghĩa. Chỉ đặt tham chiếu giọng nói tại đúng đường dẫn `references[].reference_voice` khi kết quả khám phá công bố điều khiển đó.

Các vị trí riêng theo từng thao tác:

- `generate`: bắt buộc `prompt`, tùy chọn `audio` khi được công bố.
- `animate`: bắt buộc `image`, tùy chọn `prompt` và `driving_audio`.
- `enhance_prompt`: bắt buộc `prompt`, `duration`, và `aspect_ratio`; tùy chọn các khung hình nghiêm ngặt hoặc các tham chiếu ảnh, video và âm thanh theo thứ tự. Thao tác này trả về văn bản, không phải video, và bỏ qua đầu vào `model` vốn chỉ dùng cho mục đích tương thích.
- `interpolate`: bắt buộc `last_frame`, tùy chọn `first_frame`, `prompt`, và `driving_audio`. Yêu cầu chỉ có khung hình cuối đòi hỏi thẻ mô hình tương thích.
- `generate_from_references`: bắt buộc `references`, tùy chọn `prompt`; không có trường `first_frame` nghiêm ngặt.
- `edit`: bắt buộc `source_video` và `instruction`, tùy chọn `references` đa phương thức và `audio_setting`.
- `extend`: bắt buộc `video`, `direction`, `duration`, và `instruction`, cộng thêm `references` ảnh và âm thanh tùy chọn. Hướng là `before` hoặc `after`; các tham chiếu mở rộng không được chứa thêm video khác.

Đối với chỉnh sửa và mở rộng, `duration` là thời lượng đầu ra cuối cùng mục tiêu. Đây không phải là chỉ dẫn cắt ghép cục bộ hay cộng thêm một số giây chính xác. `audio_setting` điều khiển cách các mô hình chỉnh sửa được hỗ trợ xử lý âm thanh.

## Ước tính credit của khách hàng

Mỗi tùy chọn giá video trả về đều bao gồm một đối tượng `billable_quantity`. Đọc `basis` và `counted_inputs` của nó, sau đó áp dụng `(unit_price_credits * billable_quantity) / scale`. Định giá đầu ra thường sử dụng thời lượng đầu ra đã được tiếp nhận; thao tác mở rộng sử dụng thời lượng đầu ra cuối cùng được yêu cầu. Định giá đầu vào có thể sử dụng số giây video nguồn, số giây video tham chiếu, hoặc cả hai.

Khi kết quả khám phá trả về các dòng giá video đầu vào và video đầu ra tách biệt, hãy cộng cả hai thành phần. Không tự tạo khoản phí cho ảnh hoặc âm thanh miễn phí.

Đối với `capped_reference_video_seconds`, hãy tính số giây được đếm của từng video tham chiếu bằng bảng ánh xạ `per_video_cap_seconds_by_video_count` được trả về và tuân thủ mức tối đa tổng hợp được trả về. Không thay thế bằng các mức trần ghi nhớ sẵn. Mức sử dụng và hóa đơn của tác vụ ở trạng thái kết thúc vẫn là chân lý cuối cùng.

## Khắc phục lỗi tiếp nhận

- Lỗi `unsupported_option` ở một mô hình cụ thể không thể thử lại nếu không thay đổi tham số. `error.param` xác định trường gây lỗi. Trong `details.candidate_failures[]`, hãy kiểm tra `code` cụ thể: `unsupported_resolution`, `unsupported_duration`, `unsupported_aspect_ratio`, hoặc `unsupported_control`, cùng với `received` và `supported_values` khi có mặt.
- `no_eligible_model` có nghĩa là không có ứng viên tự động đang hoạt động nào có thể đáp ứng toàn bộ yêu cầu. Hãy kiểm tra mọi lỗi ứng viên không phụ thuộc mô hình trước khi nới lỏng một yêu cầu.
- `model_unavailable` có thể có nghĩa là mô hình được chỉ định hỗ trợ yêu cầu nhưng hiện không có tuyến hoạt động tương thích nào sẵn sàng. Lỗi này có thể thử lại; không âm thầm làm giảm mức các tham số tường minh.
- Lỗi `invalid_request` ở cấp lược đồ có nghĩa là bản thân cấu trúc payload không hợp lệ, chẳng hạn như có thêm video trong `references` của thao tác mở rộng hoặc dùng `duration: "auto"` khi mở rộng.

Các lỗi MCP sử dụng `isError: true` và mang đầy đủ lỗi công khai trong `structuredContent.error`. Hãy bảo toàn đối tượng đó để một agent có thể chỉ sửa đúng trường bị từ chối và gửi một yêu cầu logic mới với một `client_request_id` mới.
