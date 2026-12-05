# Chi tiết tương tác

- Các dấu hiệu hover như `[hover first: Shoes | Bags]`, `[has-submenu]`, hoặc
  `[expanded]` giúp nhận diện phần tử kích hoạt. Hãy hover lên phần tử kích hoạt,
  quan sát, rồi dùng ref của mục vừa hiển thị. Các nhãn được liệt kê không phải là
  ref; đừng nhấp vào phần tử kích hoạt trừ khi bạn muốn thực hiện hành động của
  chính nó. Nếu thiếu một điều khiển mong đợi và không có dấu hiệu nào chỉ ra
  phần tử kích hoạt, hãy thử `observe --probe-hover` một lần. Lệnh này chạm vào
  trang đang chạy và tốn vài giây; hãy dùng hover có mục tiêu ngay khi đã xác định
  được phần tử kích hoạt.
- `scroll-to` trả về vùng giới hạn đã bị cắt bởi phần tử cha theo pixel CSS của
  viewport cấp cao nhất. Hiển thị một phần là đủ; các mục tiêu bị ẩn hoặc bị cắt
  hoàn toàn sẽ thất bại. Lệnh này không kiểm tra sự che khuất. `wheel` gửi các
  giá trị delta có dấu (ít nhất một giá trị khác không), chứ không đảm bảo một
  khoảng cách cuộn cố định. Mục tiêu tùy chọn sẽ được cuộn vào khung nhìn trước;
  nếu không chỉ định mục tiêu, thao tác nhập sẽ rơi vào tâm của viewport. Hãy
  quan sát để kiểm tra phản hồi của trang.

### Thao tác kéo

Sử dụng `bsk drag <source-ref-or-selector> --to <target-ref-or-selector> --session <id>`,
hoặc thay `--to` bằng `--dx <pixels> --dy <pixels>` đối với thanh trượt, tay nắm
thay đổi kích thước và thao tác lia khung nhìn. Ưu tiên dùng ref từ lần quan sát
VOM mới nhất. Bộ chọn phải khớp với đúng một phần tử duy nhất trên toàn bộ tài
liệu chính và các frame con; các mục tiêu trong shadow DOM bắt buộc phải dùng ref.

`--hold 500ms` chờ sau khi nhấn và trước khi di chuyển; `--duration 800ms` điều
khiển tốc độ di chuyển. Cả hai đều bị giới hạn tối đa 5s mỗi tham số. `--button`
và `--modifiers` hoạt động tương tự như lệnh click. `--from-offset-x/y` và
`--to-offset-x/y` điều chỉnh các điểm đầu/cuối từ điểm thao tác hiển thị của
chúng theo pixel CSS của viewport cấp cao nhất. Độ lệch bên trong các
out-of-process frame không được hỗ trợ. Hãy sử dụng đúng nút kéo/tay nắm thực tế
khi có mặt.

Theo chính sách mục tiêu, thao tác kéo theo điểm đích với `--to` chỉ cần
`--context`; thao tác kéo chỉ theo độ dịch chuyển với `--dx`/`--dy` còn yêu cầu
biên nhận `--observation` dùng một lần của sync. Theo chính sách nghiêm ngặt, cờ
tùy chọn `--observation-id <id>` của lệnh drag sẽ từ chối bản đồ ref đã bị thay
thế; hãy dùng token từ lần observe/snapshot/continuation tương ứng. Không cờ quan
sát nào thay thế được `--context`. Không bao giờ thay thế một quan sát mới hơn
vào một quyết định cũ.

Cả hai điểm đầu và cuối đều phải hiển thị sau bước chuẩn bị. Thao tác kéo không
tự động cuộn khi đang giữ, không vượt qua ranh giới tab, và không tổng hợp cử chỉ
cảm ứng. Các ref trực quan gắn với ảnh chụp màn hình canvas không phải là mục
tiêu DOM; bộ chọn canvas có thể nhận thao tác kéo chuột. Các dấu hiệu VOM
`[draggable]`, `[drag-handle]` và `[drop-target]` chỉ là gợi ý dựa trên bằng
chứng, không đảm bảo ứng dụng sẽ chấp nhận cử chỉ. Một số mục tiêu tùy biến
không có dấu hiệu nào có thể phát hiện được và cần một bộ chọn đã biết trước.

Thành công có nghĩa là chuỗi tín hiệu đầu vào đã được truyền đi, chứ không phải
thao tác thả đã được chấp nhận. Hãy quan sát sau đó và xác minh giá trị, thứ tự
hoặc đích đến. Việc hủy thao tác sẽ nhả tín hiệu đầu vào đang giữ tại vị trí cuối
cùng của nó; nó không thể hoàn tác các trình xử lý của trang. Sau trạng thái
`effect_state=unknown`, hãy quan sát trước khi quyết định có thử lại hay không.

### Chọn theo kiểu nhấp–di chuyển–nhấp

Một số lịch và lưới chọn vùng thực hiện chọn bằng cách nhấp và nhả tại điểm đầu,
sau đó di chuyển **mà không giữ nút chuột nào**, rồi nhấp vào điểm cuối. Thao tác
kéo giữ chuột là một tương tác riêng biệt; nó có thể truyền tín hiệu đầu vào
thành công mà không chọn được ô nào. Hãy dựa vào hướng dẫn trên trang, hành vi
quan sát được hoặc các trình xử lý đã biết để xác định chế độ. Đừng tự động thử
lại một thao tác kéo giữ thất bại bằng hai lần nhấp.

Đối với một điều khiển click–move–click đã biết và đã xác định được cả hai điểm
đầu/cuối, hãy dùng một hành động có giới hạn duy nhất (yêu cầu các peer tương
thích protocol 2.0):

```sh
bsk drag @e3 --to @e8 --mode click-move-click --session <id> --context ID
bsk cooperate sync --session <id>
```

Lệnh này sẽ nhấp/nhả điểm đầu, di chuyển với `buttons=0`, kiểm tra lại điểm
đích, rồi nhấp/nhả điểm cuối. `--duration` điều khiển quá trình di chuyển (mặc
định 500ms). Nó bắt buộc phải có `--to` và `--hold` bằng 0;
`--mode press-move-release` là chế độ kéo giữ mặc định. Cả hai lần nhấp dùng
chung một ngữ cảnh và một thao tác; nếu bị ngắt quãng, chuỗi thao tác còn lại sẽ
dừng. Lần nhấp đầu tiên có thể vẫn còn hiệu lực sau khi xảy ra lỗi. Hãy sync và
kiểm tra trước khi thực hiện hành động khác; không bao giờ giả định có hoàn tác
hoặc bắt đầu lại cử chỉ từ một vùng chọn đang được kích hoạt sẵn.

Khi tìm hiểu một lưới chưa quen, hãy dùng chuỗi `click start → sync → hover end → sync → click end → sync`,
với một context/ref mới cho mỗi hành động. Lần nhấp đầu tiên có thể chỉ đánh dấu
ô bắt đầu; phần tô sáng mở rộng sau khi di chuyển chính là tiến triển, ngay cả
khi chưa có hộp thoại nào mở ra. Đừng yêu cầu người dùng trợ giúp chỉ vì lần nhấp
đầu tiên chưa mở ra một biểu mẫu.

VOM báo cáo `[selected]`/`[unselected]` cho trạng thái chọn truy cập tường minh.
`[selected:class]` và `[selected:data]` báo cáo chính xác các gợi ý về kiểu
dáng/dữ liệu trên điều khiển, chứ không phải bằng chứng về một lượt đặt chỗ đã
chốt hay một loại cử chỉ cụ thể. Hãy so sánh các ô được tô sáng trước và sau
khi di chuyển. Các mục có thể nhấp nhưng không có tên kèm `data-index` dạng số
có thể hiển thị là `"item 14"`; chỉ số này là bằng chứng DOM thô, không phải thời
gian hay nhãn điểm đầu/cuối. Hãy xác định tiêu đề hàng và tiêu đề thời gian của
nó trước khi thao tác. Đừng suy luận ô được chọn đầu tiên hay hướng của dải chọn
từ một vùng tô sáng tĩnh. Hãy xác minh riêng biệt dải chọn/biểu mẫu hiển thị cuối
cùng và thông báo thành công nghiệp vụ cuối cùng khi được yêu cầu.

### Điền vào trường nhập liệu

`fill` hỗ trợ các trường nhập văn bản đang bật và có thể chỉnh sửa, textarea và
gốc trình soạn thảo contenteditable, cũng như các trường nhập `date`, `time`,
`datetime-local`, `month` và `week`. Hãy sử dụng các định dạng giá trị của trình
duyệt tương ứng như `2026-10-14`, `14:30`, `2026-10-14T14:30`, `2026-10` và
`2026-W42`. Dùng `bsk upload` cho các trường nhập tệp.

Hãy nhắm vào toàn bộ phần tử gốc cho phép chỉnh sửa, không phải một thẻ
paragraph hoặc span bên trong, ngay cả khi phần tử con đó có `tabindex` hoặc
lặp lại `contenteditable`. Các mục tiêu không được hỗ trợ sẽ bị từ chối mà không
cần focus hay thay đổi chúng; công cụ không bao giờ tự động nâng một mục tiêu con
lên trình soạn thảo cha của nó.

Mặc định, `fill` sẽ thay thế toàn bộ văn bản trong mục tiêu. `--no-clear` nối
thêm vào cuối văn bản hiện có. Giá trị rỗng sẽ xóa sạch nội dung mục tiêu trừ khi
`--no-clear` được thiết lập. Các trường nhập ngày/giờ luôn thay thế giá trị của
chúng: `--no-clear` bị từ chối, và giá trị phải hợp lệ cũng như nằm trong giới
hạn `min`/`max` của trường nhập. Hãy dùng ref của gốc trình soạn thảo từ một lần
quan sát mới. Sau khi xảy ra lỗi hoặc bị hủy giữa chừng, hãy quan sát trước khi
thử lại: các sự kiện nhập liệu hoặc chỉnh sửa trước đó có thể đã xảy ra rồi.
Trạng thái của framework văn bản đa dạng thức và hành vi hoàn tác đòi hỏi các
kiểm tra đặc thù theo từng ứng dụng.

## Chờ phần tử

`wait-for-element` thăm dò định kỳ một selector/ref bên trong tiện ích mở rộng.
`hidden` nghĩa là vắng mặt hoặc không hiển thị; `detached` đòi hỏi sự vắng mặt
hoàn toàn khỏi DOM. Cả hai đều bao gồm trường hợp vắng mặt ngay từ đầu. `visible`
không đồng nghĩa với việc phần tử đã được bật, không bị che khuất hay ứng dụng đã
sẵn sàng. Hãy chọn một tín hiệu sẵn sàng thực sự sau hành động; một lớp phủ
vắng mặt hoặc đang ẩn có thể đơn giản là chưa bắt đầu tải. Bộ chọn kiểm tra kết
quả khớp đầu tiên trong tài liệu chính, sau đó đến các frame con theo thứ tự
frame: hãy giới hạn phạm vi bộ chọn lớp phủ vào thành phần của nó, ví dụ
`#orders-panel .el-loading-mask`. Dùng các ref mới cho mục tiêu trong shadow-root.
Các ref không xác định/bị vô hiệu/khác tab và lỗi CDP vẫn là lỗi đối với mọi
trạng thái. Điều hướng toàn bộ tài liệu sẽ vô hiệu hóa các ref cũ: hãy dùng
`wait-for-navigation`, rồi `observe`. Một out-of-process iframe bị gỡ bỏ có thể
làm vô hiệu hóa phiên CDP của nó; để chờ frame đó bị gỡ bỏ, hãy nhắm vào phần tử
`<iframe>` trong tài liệu cha thay vì một ref bên trong nó.

Hết thời gian chờ trả về `satisfied: false`, vẫn kèm mã thoát CLI bằng 0. Đừng
bao giờ chỉ dựa vào `&&`. `attached`/`visible` phản ánh lần thăm dò hoàn tất
cuối cùng, hoặc `null` khi chưa có lần thăm dò nào hoàn tất. Việc chờ đợi không
tạo ra các ref mới.

Trong một phiên hiện có, sau khi quan sát và xác định được phần tử kích hoạt cùng
bộ chọn trạng thái sẵn sàng, ví dụ Bash này sẽ kích hoạt, chờ đợi, kiểm tra kết
quả rồi quan sát:

```bash
# Replace session, context and selectors with values from the latest sync.
session=abcd
context=current-context-id
bsk click '#run-search' --session "$session" --context "$context" || exit 1
result=$(bsk wait-for-element '#search-results' --state visible \
  --timeout 20s --session "$session" --json) || exit 1
if ! jq -e '.satisfied == true' <<<"$result" >/dev/null; then
  printf 'Results not ready: %s\n' "$result" >&2
  exit 1
fi
bsk cooperate sync --session "$session"
```

Sử dụng `--state hidden` cho một lớp phủ tải đang hiển thị sẵn, bất kể nó sẽ bị
ẩn tại chỗ (`v-loading`) hay bị gỡ bỏ (`Loading.service`). Sử dụng `detached` khi
cần phần tử thực sự bị gỡ khỏi DOM. Quan sát sau khi thành công trước khi dùng
các ref mới. Kết thúc phiên khi thành công cũng như khi gặp lỗi theo đúng yêu
cầu quy trình của tác vụ. API này giúp giảm số vòng gọi khứ hồi của bên gọi và
chuẩn hóa các bước kiểm tra trạng thái; nó không đảm bảo độ trễ thấp hơn cũng
như không tránh được cơ chế tiết lưu tiến trình nền của trình duyệt.

### Quy trình quan sát hiệu quả

Đối với một hành động đã quyết định và trạng thái kết quả của nó, hãy sử dụng
[chế độ xem theo bước và bộ nhớ đệm](step-and-cache.md).

Phần tốn kém của một tác vụ nhiều bước có thể nằm ở số vòng gọi khứ hồi của bên
gọi và việc diễn giải trang lặp đi lặp lại, ngay cả khi từng lệnh gọi CLI riêng
lẻ rất nhanh. Sau khi quyết định một hành động từ bằng chứng hiện tại, hãy chạy
hành động đó cùng lệnh sync tiếp theo trong một lần gọi công cụ. Kiểm tra lỗi
của hành động trước khi tiếp tục. Các hành động DOM theo chính sách mục tiêu có
thể tái sử dụng ngữ cảnh điều khiển của chúng; chỉ cần thêm một lần sync khi
quyết định tiếp theo đòi hỏi bằng chứng trang mới, chứ không phải chỉ vì hành
động trước vừa hoàn tất. Có thể chờ một bộ chọn trạng thái sẵn sàng đã biết ở
giữa hành động đó và lệnh sync; hãy kiểm tra `satisfied`, không dùng lệnh ngủ cố
định hoặc liên tục trả về một trang đang tải cho mô hình.

Trên các trang có các nút dự phòng đánh số lặp đi lặp lại, hãy thu gọn các điều
khiển nằm ngoài những dòng xung quanh một mục tiêu đã biết trong **phần hiển
thị CLI**. Hãy dùng văn bản nguyên văn từ một lần quan sát trước đó và giữ lại
đủ số dòng xung quanh để phục vụ việc ra quyết định:

```sh
bsk cooperate sync --session <id> --match-text 'known row label' \
  --context-lines 40 --save-full /absolute/new-observation.json
```

`--match-text` có thể lặp lại nhiều lần, khớp chính xác từng ký tự và phân biệt
chữ hoa/thường. Đây là cơ chế thu gọn hiển thị mang tính bảo toàn, không phải bộ
lọc văn bản thông thường, công cụ tìm kiếm hay bộ chọn hàng. Chỉ các điều khiển
dự phòng đánh số thuần túy không có trạng thái (`button "item N"`) nằm ngoài các
vùng khớp mới có thể bị lược bớt. Toàn bộ văn bản nghiệp vụ, điều khiển có tên,
gợi ý trạng thái/giá trị/ngữ cảnh, phần tử tổ tiên và dàn ý khung nhìn/lớp vẫn
được hiển thị. Các biểu mẫu, hộp thoại, cảnh báo và trạng thái hoàn chỉnh đều
được giữ lại, bao gồm cả các điều khiển đánh số bên trong chúng. Điều này giúp
tránh việc phải đoán xem câu chữ theo ngôn ngữ cụ thể nào đang diễn đạt một giới
hạn, khoản phí hay cảnh báo.

Mọi truy vấn đều phải khớp; nếu không, toàn bộ khung nhìn trả về sẽ được hiển
thị kèm `fallback_reason: no_match`. Các kết quả khớp trùng lặp vẫn được giữ
hiển thị và được đếm trong `matches_per_query`; đừng tự suy đoán để chọn kết quả
đầu tiên. Các định dạng chưa biết và các khung nhìn có kích thước bị phình to sau
khi xử lý cũng sẽ quay về văn bản gốc. Điều này có thể làm giảm mức độ nén trên
một số trang, bao gồm trang kết quả chuyến bay vốn có các điều khiển được đặt
tên mang đầy đủ ý nghĩa.

Để tìm kiếm văn bản nguyên văn nói chung, hãy kiểm tra bản quan sát đã lưu ở cục
bộ:

```sh
bsk view /absolute/new-observation.json --find 'known row label' --line-count 80
```

Khi có bất kỳ dòng nào bị lược bớt, `observation.truncated` là true đối với các
trình đọc cũ. `observation.capture_truncated` báo cáo việc cắt ngắn ở lần chụp
gốc, trong khi `presentation.filtered` xác định các phần bị lược bớt ở cục bộ.
`presentation.complete` chỉ là true khi cả hai đều không xảy ra. `next_cursor` ở
backend thuộc về cơ chế phân trang khi chụp, không thuộc về việc lọc hiển thị.
Hãy kiểm tra bản phản hồi đầy đủ đã lưu hoặc chạy sync không kèm `--match-text`
để xem các điều khiển bị lược bớt; không bao giờ suy diễn sự vắng mặt, tình
trạng còn chỗ, khoảng thời gian hoặc giá trị nghiệp vụ từ một mục đánh số bị
lược bớt. Các ref gốc, ID quan sát/ngữ cảnh, hoạt động và chính sách bảo vệ đã
thương lượng đều không thay đổi. Kiểm tra mục tiêu và các điều kiện tường minh
không thể sửa chữa một quyết định đã bỏ sót các quy tắc hiện có. Hãy sử dụng
khung nhìn đầy đủ cho các quyết định nghiệp vụ cuối cùng và khâu xác minh.

`--save-full` lưu tạm toàn bộ phản hồi trả về trước khi lọc, rồi xuất bản một
cách nguyên tử ra một tệp JSON cục bộ mới (quyền Unix 0600). Các lệnh gọi thất
bại sẽ không để lại tệp đích nào; các tệp đã tồn tại, kể cả khi có nhiều tiến
trình ghi đồng thời, không bao giờ bị ghi đè. `--max-tokens` vẫn giới hạn bản
chụp gốc, vì vậy một phản hồi đã lưu vẫn có thể bị cắt ngắn ngay từ lúc chụp.
Hãy đọc một phần khác ở cục bộ thay vì chụp snapshot mới chỉ để thay đổi cách
hiển thị. Các ref đã lưu mang tính lịch sử: chỉ sử dụng chúng khi ngữ cảnh và
tài liệu của chúng vẫn còn hiệu lực hiện hành. Một khung nhìn đã lưu không làm
mới quyền điều khiển hay cập nhật các dữ kiện nghiệp vụ; hãy sync sau khi có can
thiệp/điều hướng và quan sát các thay đổi liên quan đến quyết định.
Đối với một hành động gặp từ chối đồng bộ tạm thời ngay sau đó, hãy dùng `bsk cooperate sync --settle --session <id>`. Lệnh này thực hiện tối đa ba lần thử đồng bộ chỉ đọc, mỗi lần thử lại được thực hiện sau `cooperate wait` (mặc định 1s cho mỗi lần chờ; `--timeout-ms` giới hạn tổng ngân sách thời gian ổn định). Lệnh chỉ thử lại đối với `cooperation_sync_required` (và trường hợp thay thế tài liệu giữa chừng khi đang quan sát) với `effect_state: none`. Các trường hợp hiệu ứng không xác định, hủy bỏ, người dùng dừng và các lỗi khác được trả về mà không thử lại. Trên các trang nặng có luồng chính tạm thời bị đứng vượt quá ngân sách frame mặc định 3s, hãy truyền `--timeout-ms` (tối đa `25000`) cho `bsk sync`, `cooperate sync` hoặc `cooperate enable` để kéo dài hạn chót phản hồi cho mỗi frame trong khi vẫn loại bỏ các frame con ẩn im lặng sau 3s. Một lần chờ báo cáo `state.mode: unavailable` sẽ sử dụng các lần thử đồng bộ còn lại, cho phép điều hướng hoặc các frame chậm hoàn tất. Nếu cả ba lần thử đều thất bại, lỗi đồng bộ cuối cùng sẽ được trả về cùng mã thoát khác 0; CLI không tự bịa ra lỗi frame hay gợi ý tải lại một trang đang tải. Quyền điều khiển của con người hoặc một lần chờ bị dừng vẫn trả về `settle.outcome: not_ready` và không có ngữ cảnh hành động; hãy tiếp tục quy trình bàn giao lại quyền phối hợp trừ khi người dùng đã dừng tác vụ. Việc con người giữ quyền chủ động một cách tường minh được ưu tiên hơn phạm vi bao phủ không khả dụng trong trạng thái trả về. Hãy kiểm tra `settle`, quyền sở hữu và ngữ cảnh, không chỉ mã thoát. Điều này không chứng minh ứng dụng đã sẵn sàng: hãy dùng tín hiệu hoàn tất tải được quan sát thấy nếu có. Tuyệt đối không chạy lại thao tác nhấp chuột, kéo thả hoặc gửi biểu mẫu trước đó chỉ vì đồng bộ bị từ chối.

`frame_unobservable` có nghĩa là một tài liệu đang hoạt động vẫn thiếu phạm vi bao phủ tương tác sau một lần sửa chữa trình thu thập có mục tiêu. Hãy tải lại một lần; nếu tình trạng vẫn tiếp diễn, hãy dùng các lệnh chỉ đọc như `get-html` hoặc `snapshot`. `page_load_failed` có nghĩa là trang chính tải thất bại: hãy kiểm tra URL và mạng của trang, sau đó tải lại. Không lý do nào trong hai lý do này được thử lại bởi `--settle`. Một frame không phản hồi kịp thời có thể chỉ đang bận, nên thông báo từ chối của nó vẫn giữ là `cooperation_sync_required` và nêu tên frame đó trong `data.frames` (các thao tác tab sẽ thêm `tab_id`). Nếu cùng một frame đó tiếp tục lỗi, hãy dùng `navigate`, `reload`, `navigate-back` hoặc `navigate-forward` để rời khỏi trang bị kẹt, dùng các lệnh chỉ đọc, hoặc dừng phiên; việc dừng phiên cũng trả lại các tab đã mượn. Các frame con bị lỗi, tài liệu không hoạt động và các frame con không thể thu thập khi đang ẩn (`hidden_frame`: không hiển thị, không có diện tích, vô hình, nằm ngoài màn hình `position: fixed`, hoặc `pointer-events: none`, và không được focus) được liệt kê trong `frame_gaps` mà không chặn đồng bộ; các frame đang hoạt động khác phải giữ nguyên khả năng quan sát được. Các URL chẩn đoán của frame chỉ giữ lại origin và đường dẫn HTTP(S). Các URL khác chỉ hiển thị giao thức của chúng, và các URL sai định dạng hiển thị `[unavailable]`. Trước lần đồng bộ thành công đầu tiên, status/wait báo cáo `control_policy: null` vì phiên vẫn chưa chọn chính sách nào.

Hãy dùng chế độ xem đầy đủ thông thường để khám phá khi bạn chưa biết nhãn hữu ích nào. Giữ lại đủ bằng chứng để chọn hành động tiếp theo; không xuất toàn bộ mã đánh dấu khi một lần quan sát có mục tiêu là đủ. Dừng lại khi đã xác minh thành công. Khi đo tốc độ, hãy báo cáo cả thời gian thực tế đầu-cuối (end-to-end wall time) lẫn thời gian thực thi CLI; chỉ riêng một kết quả quan sát nhỏ hơn không chứng minh được sự tăng tốc đầu-cuối.

### Quan sát phân trang

Không có giới hạn token mặc định. Với `observe --max-tokens <n>`, hãy đi theo `next_cursor`/`@more` được trả về khi vẫn còn nội dung liên quan:

```sh
bsk observe --cursor <token> --session <id>
```

Theo chính sách mục tiêu (target policy), các DOM ref trước đó vẫn giữ nguyên qua các lần đọc tiếp; các visual ref hết hạn ở mỗi trang. Chính sách nghiêm ngặt (strict policy) thay thế toàn bộ bản đồ ref, vì vậy hãy sử dụng các ref của trang hiện tại trước khi tiếp tục. Việc đọc tiếp sẽ đọc từ cùng một ảnh chụp, không làm mới hay di chuột (hover); không kết hợp nó với việc thay đổi độ sâu hoặc dò tìm bằng hover. Lệnh observe/snapshot mới hoặc danh tính trang thay đổi sẽ làm mất hiệu lực việc đọc tiếp; khi đó hãy quan sát lại từ đầu.

## Công cụ chẩn đoán và các công cụ khác

Sử dụng `console` / `network` cho việc chẩn đoán chỉ đọc có giới hạn; đi theo các con trỏ trình tự được trả về. Lần đọc `console` đầu tiên và `debug start` sẽ bật báo cáo console của trang cho tab đó cho đến khi tab được giải phóng; các trang web có cơ chế kiểm tra chống gỡ lỗi (anti-debugging) có thể phát hiện điều này và tải lại trang, vì vậy hãy bỏ qua chúng ở đó trừ khi tác vụ thực sự cần. Trước lần đọc console đầu tiên, Chrome chỉ có thể phát lại các thông báo được lưu giữ từ tài liệu hiện tại; các tài liệu trước đó và một số ngăn xếp ngoại lệ có thể không khả dụng. Để lưu giữ thông báo xuyên suốt quá trình điều hướng, hãy đọc `console` trước khi tái hiện sự cố. `emulate --device iphone-14` chỉ ảnh hưởng đến một tab; `--off` sẽ khôi phục lại. `window resize` thay đổi kích thước cửa sổ bên ngoài, chứ không phải kích thước viewport chính xác. Lệnh này chấp nhận sai số trong phạm vi 2 px so với yêu cầu trên mỗi trục, nhờ đó tỷ lệ hiển thị phân số (ví dụ Windows 10 ở mức 125%) không làm thất bại thao tác thay đổi kích thước mà trình duyệt đã thực hiện, đồng thời lệnh kiểm tra xem viewport của tab mục tiêu có thay đổi theo hay không. Nếu tab mục tiêu không hoạt động, hãy chọn nó trong Agent Window và đồng bộ trước khi thay đổi kích thước. Một viewport giả lập cố định có thể cần điều chỉnh `emulate` riêng; lệnh resize không xóa chế độ giả lập hoặc focus cửa sổ. Khi thao tác resize báo cáo kết quả chưa được xác nhận, hãy kiểm tra kích thước thực tế và đồng bộ trước khi quyết định bước tiếp theo. `evaluate` là giải pháp cuối cùng: hãy kiểm tra trường JSON `.ok`, vì một ngoại lệ trong script vẫn có thể trả về mã thoát CLI là 0. Tuyệt đối không thực thi evaluate với thông tin bí mật. Trên một trang liên tục thay đổi, hãy nêu rõ những gì script phụ thuộc vào bằng `--expect` thay vì thử lại; `--unverified` bỏ qua hoàn toàn bước kiểm tra trang và được đặt ở cuối cùng ([scripts](cooperation.md#scripts)). `record start` ghi lại các hành động của người dùng; hãy đọc phần trợ giúp của lệnh trước và tuyệt đối không ghi lại các trang ngân hàng, SSO hoặc trình quản lý mật khẩu. Sử dụng `bsk --help` để tìm các lệnh điều hướng/lịch sử, tab, chờ và cửa sổ.
