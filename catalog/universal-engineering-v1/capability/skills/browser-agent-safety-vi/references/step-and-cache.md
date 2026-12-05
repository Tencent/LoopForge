# Một hành động, nhiều hành động đã quyết định, và một bản quan sát có thể tái sử dụng

Dùng `step` khi một hành động đã được quyết định từ bằng chứng hiện tại. Nó gọi hành động đó đúng một lần, tùy chọn chờ một CSS selector đã biết hiển thị, rồi đồng bộ hóa. Nó sử dụng chính sách bảo vệ đã thương lượng của phiên theo giao thức 2.0 (mặc định là `target`, hoặc `strict` khi phiên đã chọn `--policy strict` ở lần đồng bộ ban đầu); lỗi đồng bộ sau đó không hoàn tác một hành động đã hoàn tất.

```sh
bsk step --session SID --context CURRENT --action click \
  --params '{"ref":"e3"}' --until-visible '#details-panel' \
  --wait-timeout-ms 5000 --save-full /absolute/new-step.json
```

Thay thế mọi ref/selector ví dụ bằng bằng chứng quan sát thực tế. `--params` sử dụng các trường giao thức hiện có: `ref` hoặc `selector`; `key` cho press; `value` cho fill; `values` cho select; `source`, `target`/`delta`, `mode` cho drag; `url` cho navigate. Các hành động được hỗ trợ gồm click, press, fill, hover, select, drag, scroll-to, wheel và navigate. Không có shell hay script nào được thực thi. Session, tab, context, `--observation` và `--expect` là các cờ CLI; `--depends-on` chỉ dành cho chính sách strict. Các trường không xác định và các mục tiêu xung đột nhau sẽ thất bại trước khi thực hiện hành động. Mỗi lệnh chỉ cấp quyền cho một hành động, không bao giờ là một chuỗi các quyết định.

Đọc riêng biệt `action`, `readiness`, và `post`. `post.context_id` là ngữ cảnh điều khiển hiện tại; nó vẫn có thể tái sử dụng cho các hành động DOM theo chính sách target. `post.observation_id` định danh baseline của chế độ strict và `post.observation` là VOM kết quả. `ok` có nghĩa là các giai đoạn được yêu cầu đã hoàn tất, không có nghĩa là việc đặt chỗ/đơn hàng đã thành công. Hãy xác minh biểu mẫu/các giá trị thực tế trước khi tuyên bố hoàn thành. Khi không có `--until-visible`, trạng thái trả về vẫn có thể là trạng thái trung gian; không có mức độ sẵn sàng nào được khẳng định.

Sử dụng một tín hiệu khẳng định trước đó chưa hiển thị, chẳng hạn như một bảng điều khiển mới mở đã biết. Khả năng hiển thị của selector không phải là bộ phát hiện chuyển trạng thái, và API chờ hiện có chỉ kiểm tra phần tử khớp đầu tiên của nó. Không sử dụng một selector quá rộng có thể khớp với một node đang hiển thị không liên quan. Một mục tiêu bị thiếu chỉ tiêu tốn ngân sách thời gian chờ giới hạn (1–25000 ms), sau đó trả về trạng thái mới nhất với `ok:false` và mã thoát khác 0; hãy kiểm tra trạng thái đó để tìm hộp thoại đăng nhập/lỗi bất ngờ. Không lặp lại hành động vì lý do hết thời gian chờ. Lỗi hành động, bao gồm cả hiệu ứng không xác định, sẽ dừng bước đó và được giữ nguyên mà không thử lại hay nhập liệu tiếp theo. Việc hủy/người dùng dừng trong khi chờ sẽ kết thúc bước. Riêng thao tác đồng bộ có thể phục hồi tối đa ba lần bằng cách sử dụng các quy tắc `--settle` chỉ đọc hiện có. Trạng thái tạm giữ chờ người dùng thao tác (human hold) không trả về ngữ cảnh và không phải là thành công.

Quá trình chờ và đồng bộ vẫn giữ nguyên trên tab thực tế của hành động. Các luồng làm việc có cửa sổ bật lên (popup)/tab mới đòi hỏi kiểm tra và lựa chọn tường minh; `step` không tự động đi theo một tab đang hoạt động bất kỳ. Một step đã lưu chứa kết quả hành động của nó ngay cả khi quá trình chờ/đồng bộ sau đó thất bại. Các đường dẫn đầu ra được kiểm tra trước khi thực hiện hành động; lỗi xuất kết quả được báo cáo cùng với kết quả hành động, tuyệt đối không xem đó là bằng chứng cho thấy hành động đã không xảy ra.

## Nhiều hành động đã quyết định

Theo chính sách target, gửi cùng lúc các hành động được hỗ trợ đã được quyết định từ một lần đồng bộ, chẳng hạn như các trường của một biểu mẫu hoặc các bộ lọc của một báo cáo, thông qua `plan` khi chúng có thể dùng chung một ngữ cảnh. `plan` chạy chúng theo thứ tự rồi đồng bộ hóa, nhờ vậy một lượt của mô hình thay thế cho một lượt mỗi hành động. Sử dụng các lệnh gọi riêng lẻ trong các trường hợp bên dưới.

```sh
bsk plan --session SID --context CURRENT --until-visible '#summary' --steps '[
  {"action":"fill","ref":"e3","value":"Ada"},
  {"action":"select","ref":"e4","values":["ZJ"]},
  {"action":"wait-for-element","selector":"#city option[value=HZ]","state":"attached"},
  {"action":"select","ref":"e5","values":["HZ"],"expect":[{"target":"@e4","field":"value","equals":"ZJ"}]},
  {"action":"click","ref":"e6"}
]'
```

Một bước gồm `action` cộng với các trường mà `step --params` nhận cho hành động đó, và `expect` tùy chọn. Các hành động gồm click, fill, select, press, hover, scroll-to, wheel và drag, cộng thêm `wait-for-element` (`ref` hoặc `selector`, `state`, `timeout_ms`) cho một điều kiện mà các bước sau cần. Một plan chứa tối đa 20 bước; chia các chuỗi dài hơn thành nhiều lô và kiểm tra trạng thái trả về của mỗi lô trước khi tiếp tục. Mọi bước đều đi qua các kiểm tra điều khiển, mục tiêu và `expect` giống hệt như lệnh riêng của nó, ngay trước khi nhập liệu.

- Chỉ đưa vào những gì đã được quyết định. Một bước phụ thuộc vào những gì một bước trước đó tiết lộ, hoặc phụ thuộc vào một trang mà bước trước đó thay thế, thuộc về lần gọi tiếp theo.
- Bước đầu tiên không hoàn thành sẽ dừng plan, không có gì được thử lại, và các bước đã hoàn thành vẫn giữ nguyên trạng thái đã xong: một plan không phải là một giao dịch (transaction). Đọc `completed`, `stopped` (cùng với `effect_state` của nó) và `not_run`, rồi lập kế hoạch lại từ `post`, vốn bị lược bỏ sau một yêu cầu dừng, một hộp thoại gốc của trình duyệt (native dialog), một lần hết thời gian chờ hoặc mất kết nối. Tuyệt đối không lặp lại một bước có `effect_state` là `unknown`, hoặc bước đã báo cáo `dialog_pending`.
- Gửi một hành động không thể đảo ngược như gửi biểu mẫu hoặc thanh toán trong lệnh gọi riêng của nó sau khi đọc trạng thái, trừ khi `expect` trên bước đó bảo vệ các dữ kiện mà nó phụ thuộc vào.
- Chỉ bước đầu tiên mới có thể không gắn mục tiêu (untargeted), và nó cần `--observation`. Trước một hành động không gắn mục tiêu khác, hãy đồng bộ và kiểm tra lại trang. Điều hướng, script và các hành động không được `plan` hỗ trợ (như focus và blur) chạy trong các lệnh gọi riêng biệt.
- Theo chính sách strict, dùng một hành động theo sau bởi đồng bộ; không gộp nhiều đầu vào vào một plan, vì mỗi ngữ cảnh chỉ cấp quyền cho một hành động.

## Xem bằng chứng hiện có cục bộ

Lưu phản hồi hoàn chỉnh trước khi thu gọn hiển thị. Cờ `--match-text` tùy chọn trên `step` hoặc `cooperate sync` chỉ thu gọn các nút dự phòng đánh số thuần túy không có trạng thái nằm ngoài các cửa sổ khớp; văn bản nghiệp vụ, các phần tử điều khiển có tên/có trạng thái và toàn bộ biểu mẫu/hộp thoại vẫn hiển thị. Dùng `view --find` để tìm kiếm văn bản nguyên văn tổng quát, hoặc đọc một phần khác mà không cần thêm một lần chụp trình duyệt hay một bản đồ ref mới:

```sh
bsk view /absolute/new-step.json --find 'known label' --line-count 80
bsk view /absolute/new-step.json --start-line 200 --line-count 80
```

`view` thực hiện không lần gọi trình duyệt nào. Nó đánh dấu đầu ra là `historical:true`, báo cáo tất cả các số dòng khớp nguyên văn (bao gồm cả các dòng trùng lặp), phạm vi dòng được hiển thị, các phần lược bỏ cục bộ và phần cắt bớt ban đầu. Nó trả về `source_context_id`, không bao giờ trả về một `context_id` có thể thực thi hành động. Kết quả không khớp không phải là bằng chứng cho thấy nội dung vắng mặt trên trang trực tiếp. Bộ nhớ đệm không thể khôi phục nội dung bị thiếu từ lần chụp ban đầu. Ưu tiên chụp không giới hạn cho các trang lớn, rồi xem cục bộ (`view` chấp nhận các tệp `step`, `cooperate sync`, hoặc `bsk sync --json` đã lưu); việc thay đổi `--max-tokens` ở một lần đồng bộ sau sẽ làm mất hiệu lực tái sử dụng VOM trong bộ nhớ đệm và kích hoạt `baseline_reason: "token_budget_changed"`.

Để mang một baseline đã lưu đi qua một lần đồng bộ không thay đổi:

```sh
bsk cooperate sync --session SID --baseline /absolute/new-step.json \
  --save-full /absolute/new-sync.json
```

`step` chấp nhận `--baseline` tương tự. Việc tái sử dụng đòi hỏi một ngữ cảnh tiền nhiệm chính xác, cùng phiên và cùng tab, lịch sử hoạt động đầy đủ, `kind:unchanged` và không có thay đổi trường dữ liệu nào. CLI thêm VOM hiện có vào phản hồi đó và đánh dấu ngữ cảnh chụp ban đầu của nó bằng `observation_origin.kind:reused`. Ngữ cảnh mới được cấp vẫn chỉ đến từ lần đồng bộ trực tiếp. Các trường hợp không khớp, sai khác trường dữ liệu, tệp đã lọc và thiếu lịch sử sẽ không tái sử dụng văn bản trong bộ nhớ đệm; hãy kiểm tra trạng thái trả về. Một baseline mới luôn được ưu tiên sử dụng.

Theo chính sách target, một lần đồng bộ cũng có thể trả lời `kind:delta` kèm `observation_patch.lines` khi hoạt động trang duy nhất kể từ bản tiền nhiệm là thay thế tại chỗ văn bản đang hiển thị. `changes` sau đó liệt kê từng thay thế `kind:text` với `previous_value`, `value` và các `lines` VOM đánh số từ 1 mà nó chạm tới, còn `previous_observation_id` chỉ định chính xác phiên bản mà bản vá áp dụng lên. Khi `--baseline` trỏ tới phiên bản đó, CLI áp dụng bản vá, lưu bản quan sát đã hợp nhất thông qua `--save-full` (`observation_origin.kind:merged`, `cache_reuse.reason:exact_text_delta_predecessor`) và loại bỏ văn bản trang khỏi stdout (`cache_reuse.observation:saved`); hãy đọc nó bằng `view`. Nối chuỗi lần đồng bộ tiếp theo từ tệp mới lưu này. Nếu không có bản tiền nhiệm chính xác thì không có gì được hợp nhất: hãy tự áp dụng bản vá theo dòng hoặc đồng bộ lại để lấy một baseline.

Bất kỳ thứ gì phần mở rộng không thể diễn đạt dưới dạng bản vá như vậy sẽ trả về một `baseline` mới kèm theo `baseline_reason`, ví dụ `structure_changed`, `refs_replaced`, `frame_replaced`, `focus_changed`, `human_activity`, `text_log_gap`, `text_outside_observation`, `text_ambiguous`, `token_budget_changed` hoặc `token_budget_shift`. Truyền cùng một giá trị `--max-tokens` trên `step` và `plan` cũng như `sync` xuyên suốt các lần gọi bạn muốn vá. Các trang có frame con, và văn bản bên trong các phần tử điều khiển, tiêu đề, nhãn, trường biểu mẫu, hàng bảng hoặc mục danh sách, luôn đi theo nhánh baseline.

Đối với bộ chọn ngày chỉ đọc, hãy nhấp để mở bộ chọn thay vì điền trực tiếp vào nó. Nếu VOM chỉ phơi bày một phần tử điều khiển bao ngoài, hãy kiểm tra ref đã quan sát đó bằng `get-html --ref` và sử dụng một selector không gây nhầm lẫn tìm thấy tại đó. Đọc phần khác của một tệp hiện có trước khi chụp lại trang. Đây là các mẫu điều khiển tổng quát, không phải quy tắc riêng của trang web.

Để so sánh hiệu năng, hãy đếm riêng số lần gọi công cụ, các RPC bên dưới và các lần trả về baseline đầy đủ. `step.rpc_calls` bao gồm action/wait/sync, trong khi `view.browser_calls` bằng không. Các lần chụp nội bộ của cơ chế bảo vệ không được đo bằng các bộ đếm này. Tính cả thời gian phục hồi và các vòng khứ hồi giữa mô hình/công cụ vào tổng thời gian thực tế (wall time); báo cáo riêng thời gian thiết lập, biên dịch, xuất chẩn đoán và thời gian chờ con người.
