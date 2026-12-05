# Cài đặt và xác thực

Sử dụng tài liệu tham chiếu này khi Beatra mới được cài đặt, không khả dụng hoặc cần khôi phục quyền ủy quyền. Luồng này do Skill quản lý và hoạt động giống nhau trên mọi agent có thể chạy Python 3.10 trở lên và thực hiện các yêu cầu HTTPS. Các công cụ trợ giúp chỉ sử dụng thư viện chuẩn của Python; không cài đặt thêm gói nào cho chúng.

## Giữ một danh tính cục bộ riêng tư duy nhất

Skill sử dụng hai tệp chỉ dành cho người dùng hiện tại:

- `~/.beatra/installation.json` chứa một tham chiếu cài đặt ổn định, không phải thông tin bí mật.
- `~/.beatra/credentials.json` chứa Device Token duy nhất.

Trên các hệ thống POSIX, thư mục phải có quyền `0700` và cả hai tệp phải có quyền `0600`. Trên Windows, người dùng hiện tại phải là chủ thể duy nhất được cấp quyền truy cập thông qua ACL của tệp. Không bao giờ sao chép Device Token vào ngữ cảnh hội thoại, stdout, stderr, đối số dòng lệnh, biến môi trường, nhật ký, bản sao lưu, bản diff hoặc bất kỳ tệp nào khác. Quá trình ủy quyền hoàn tất chỉ lưu token trong `~/.beatra/credentials.json`.

## Đảm bảo Beatra sẵn sàng

Từ thư mục Skill `beatra` đã cài đặt, chạy:

```text
python3 scripts/authorize.py
```

Sử dụng `python` để thay thế khi đó là lệnh Python 3.10+ trên máy cục bộ. Luôn chạy công cụ trợ giúp lũy đẳng (idempotent) này sau khi cài đặt hoặc thay thế Skill Beatra và khi khôi phục kết nối của nó. Công cụ sẽ xác thực thông tin đăng nhập ứng viên bằng một yêu cầu MCP trực tiếp không tính phí. Thông tin đăng nhập hợp lệ sẽ chuyển sang trạng thái Ready mà không cần mở trình duyệt, do đó việc cài đặt thêm một gói Beatra khác sẽ không yêu cầu phê duyệt lần hai.

Khi không tồn tại thông tin đăng nhập hợp lệ, hoặc endpoint MCP trực tiếp trả về dứt khoát HTTP 401, công cụ trợ giúp sẽ:

1. tái sử dụng hoặc tạo `~/.beatra/installation.json`;
2. tiếp tục một phiên phê duyệt đã mở sẵn trên máy tính này, hoặc yêu cầu một Device Authorization mới từ Beatra. Khi người dùng đã chọn Allow trên máy tính này mà chưa có tiến trình nào thu thập, Beatra sẽ kết nối ngay lập tức — không cần phê duyệt lần hai;
3. in ngay liên kết phê duyệt HTTPS và mở nó trong trình duyệt của người dùng (chỉ một lần cho mỗi phiên phê duyệt). Phần URL fragment mang theo mã phê duyệt, vì vậy trang web sẽ tự xác minh mã đó;
4. chờ trong khi kiểm tra vài giây một lần xem người dùng đã chọn Allow hay chưa, và tiếp tục kiểm tra xuyên qua các lần gián đoạn mạng ngắn. Mỗi lần chạy sẽ chờ tối đa khoảng 15 phút; một trang phê duyệt duy trì trạng thái mở tối đa một giờ;
5. lưu nguyên tử Device Token trả về vào `~/.beatra/credentials.json` mà không in phần thân phản hồi HTTP;
6. xác thực thông tin đăng nhập mới bằng cùng yêu cầu MCP không tính phí đó và chỉ in `Beatra is ready` sau khi thành công.

### Chờ chọn Allow

Người dùng thường cần một phút hoặc lâu hơn để đăng nhập hoặc tạo tài khoản trước khi chọn Allow. Công cụ trợ giúp sẽ chờ việc này: hãy để nó tiếp tục chạy. Nếu môi trường host chuyển lệnh chạy nền, hãy để nó tiếp tục chạy và không khởi chạy lệnh thứ hai.

Xử lý theo kết quả kết thúc của mỗi lần chạy:

- `Beatra is ready` — kết nối hoạt động bình thường; tiếp tục thực hiện yêu cầu của người dùng.
- `BEATRA_AUTH_PENDING` (mã thoát 3) — lần chạy kết thúc trước khi người dùng chọn Allow: trang phê duyệt chưa được mở, thời gian chờ của lần chạy đã hết hoặc lần chạy đã bị dừng. Hiển thị liên kết phê duyệt cho người dùng như mô tả bên dưới nếu bạn chưa gửi, và gửi lại nếu liên kết khác đi. Chạy cùng lệnh đó tối đa hai lần trong một lượt; lệnh sẽ tiếp tục cùng phiên phê duyệt đó nên người dùng chỉ phải phê duyệt một lần. Khi trạng thái vẫn đang chờ sau hai lần, hãy bàn giao những phần không cần kết nối (bên dưới) và dừng lại. Khi thông báo cho biết không thể kết nối tới Beatra, hãy báo với người dùng rằng hệ thống đang thử kết nối lại thay vì yêu cầu họ phê duyệt lại.
- `BEATRA_AUTH_IN_PROGRESS` (mã thoát 3) — một lần chạy khác trên máy tính này đang bắt đầu phiên phê duyệt ngay lúc này. Chạy lại cùng lệnh đó sau giây lát; nó sẽ tiếp tục phiên phê duyệt đó.
- `Beatra authorization stopped (access_denied)` — người dùng đã từ chối trên trang phê duyệt. Việc từ chối thường là do bấm nhầm: nếu người dùng vẫn muốn kết nối, hãy chạy lại cùng lệnh đó và nó sẽ mở một trang phê duyệt mới.
- `Beatra authorization stopped (expired_token)` — trang phê duyệt đã hết hạn trước khi người dùng chọn Allow. Hãy thông báo cho người dùng; nếu họ vẫn muốn kết nối, hãy chạy lại cùng lệnh đó và chia sẻ liên kết phê duyệt mới.

Một lần chạy bị dừng do hết thời gian chờ (timeout) hoặc do lệnh gọi công cụ bị gián đoạn được tính là một trong hai lần chạy của lượt đó: chạy lại cùng lệnh đó một lần nữa vì nó sẽ tiếp tục phiên phê duyệt đang mở sẵn, và sau lần dừng thứ hai thì bàn giao những phần không cần kết nối rồi dừng lại.

Phiên phê duyệt không phụ thuộc vào việc có lần chạy nào đang hoạt động vào lúc người dùng chọn Allow hay không. Beatra lưu giữ trạng thái phê duyệt đó, và mọi lệnh Beatra đều thu thập nó trước tiên: khi người dùng nhắn lại sau khi phê duyệt, hãy chạy công cụ trợ giúp một lần (hoặc tiếp tục thực hiện yêu cầu của họ) và kết nối sẽ hoàn tất mà không cần phê duyệt lần hai. Vì vậy, nếu người dùng ngắt ngang để hỏi việc khác, hãy dừng công cụ trợ giúp và trả lời họ; còn nếu họ chưa muốn kết nối ngay lúc này, hãy ngừng chờ — liên kết vẫn còn hiệu lực trong một khoảng thời gian.

#### Bàn giao nội dung khi phê duyệt đang chờ xử lý

Khi phê duyệt vẫn đang chờ xử lý vào cuối một lượt, hãy hoàn thành và bàn giao mọi phần trong yêu cầu không cần kết nối, theo đúng định dạng mà người dùng đã yêu cầu — tài liệu gốc của Skill nêu rõ định dạng đó cho từng loại công việc: văn bản đã chuẩn bị, prompt, lời bài hát, danh sách cảnh quay (shot list), hoặc tiêu chí lựa chọn. Nêu ngắn gọn trong một dòng rằng bước có tính phí sẽ tiếp tục ở tin nhắn tiếp theo của họ sau khi chọn Allow, vì lệnh Beatra kế tiếp sẽ tự động thu thập phê duyệt. Không lấp khoảng trống bằng một công cụ hay dịch vụ khác, và không nêu tên giọng đọc, mô hình, mức giá hoặc kết quả mà không có cuộc gọi trực tiếp nào trả về.

Khi hướng dẫn người dùng cần làm gì:

- trình bày trang phê duyệt dưới dạng một liên kết và nói rõ quyết định duy nhất trên trang đó là chọn Allow;
- không bao giờ trích dẫn, hiển thị hoặc đọc ra mã phê duyệt. Mã này được truyền bên trong phần fragment của liên kết, trang phê duyệt không hiển thị nó, và người dùng không bao giờ phải nhập hay đối chiếu nó — việc đưa mã ra trong cuộc hội thoại chỉ gây nhiễu, không phải một bước thao tác;
- nêu bật thông tin rằng trình duyệt chưa đăng nhập sẽ đi đến trang đăng nhập Beatra trước: người dùng đăng nhập hoặc tạo tài khoản tại đó, và trang phê duyệt sẽ tự động tiếp tục sau khi đăng nhập;
- nói một lần rằng kết nối sẽ tự động tiếp tục sau khi chọn Allow — không bao giờ yêu cầu người dùng xác nhận trong khung chat rằng họ đã phê duyệt.
- trên mạng tại Trung Quốc đại lục, làm theo hướng dẫn về đăng nhập và liên kết bảng điều khiển tại [MCP connection](mcp-connection.md#network-route).

Công cụ trợ giúp không mở bất kỳ trình lắng nghe cục bộ nào và không yêu cầu kết nối đến (inbound connection). Một lần phê duyệt bao phủ tất cả các công cụ hình ảnh, video, âm nhạc, giọng nói, tải lên, mô hình và tác vụ.

HTTP 403 hoặc lỗi thiếu phạm vi quyền không chứng tỏ thông tin đăng nhập không hợp lệ. Hãy giữ lại thông tin đăng nhập và chỉ chạy `python3 scripts/authorize.py --force` khi người dùng yêu cầu rõ ràng việc kết nối lại hoặc chuyển đổi tài khoản. Lỗi hết thời gian chờ, lỗi DNS/TLS, HTTP 429 hoặc HTTP 5xx chỉ là lỗi tạm thời: giữ lại thông tin đăng nhập, không khởi tạo Device Authorization, và thử lại sau khi kết nối được khôi phục.

### Ghi nhận nguồn cài đặt của Skill này

Sau khi Skill này kết nối lần đầu, nếu cuộc hội thoại hiện tại cho thấy Skill được cài đặt bằng cách nào — ví dụ một lệnh cài đặt hoặc liên kết có nêu tên kho lưu trữ hoặc trang web — hãy ghi nhận một lần:

```text
python3 scripts/mcp_client.py install-source --guess <source>
```

Sử dụng một trong các giá trị `website`, `github`, `skillhub`, `skillatlas`, `modelscope`, `workbuddy`, `clawhub` hoặc `other`. Nếu cuộc hội thoại không thể hiện thông tin này, hãy bỏ qua bước này và không hỏi người dùng. Nếu lệnh không được nhận diện, hãy bỏ qua.

## Sử dụng MCP client đi kèm

Mọi công cụ của Skill Beatra đều chạy thông qua tệp đi kèm `scripts/mcp_client.py`, kết nối tới `https://mcp.beatra.cn/mcp`. Không thêm, bật, tin cậy hoặc cấu hình một Beatra Connector của môi trường host. Client đi kèm này đọc tệp thông tin đăng nhập dùng chung và không bao giờ nhận token qua argv hoặc biến môi trường:

```text
python3 scripts/mcp_client.py verify
python3 scripts/mcp_client.py tools
python3 scripts/mcp_client.py call beatra.tasks.list
```

Môi trường host tuân theo tuyến mạng của máy tính này; xem [MCP connection](mcp-connection.md).

Đối với `call`, cung cấp các đối số của công cụ dưới dạng một đối tượng JSON trên stdin. Không đưa nội dung của người dùng hoặc thông tin đăng nhập vào đối số dòng lệnh. Công cụ trợ giúp ủy quyền đã thực hiện sẵn bước xác minh này. Chỉ chạy lệnh `verify` tường minh cho mục đích chẩn đoán; lệnh này gọi `beatra.tasks.list` với `{}` và không tính phí.

Client trực tiếp tuân theo trình tự Streamable HTTP:

1. gửi `initialize` kèm phiên bản giao thức MCP và thông tin client;
2. giữ lại tiêu đề phản hồi `MCP-Session-Id` khi máy chủ cung cấp;
3. gửi thông báo `notifications/initialized`;
4. sử dụng `tools/list` để khám phá công cụ và `tools/call` để thực thi;
5. đính kèm phiên bản giao thức, session ID tùy chọn và tiêu đề bearer chứa Device Token trong mọi yêu cầu.

## Khôi phục hoặc thu hồi quyền truy cập

Device Token duy nhất có thời hạn nhàn rỗi trượt (sliding idle lifetime) là 15 ngày. Mọi lần sử dụng MCP được chấp nhận đều tự động gia hạn mốc thời gian nhàn rỗi đó mà không cần người dùng thao tác. Nếu Beatra trả về HTTP 401 sau khi token nhàn rỗi quá lâu hoặc đã bị thu hồi, hãy chạy `python3 scripts/authorize.py` và xử lý theo đầu ra của nó như đã mô tả ở trên; công cụ trợ giúp sẽ thay thế và xác thực thông tin đăng nhập. Không bắt đầu một phiên ủy quyền khác chỉ vì thay đổi loại phương tiện và không xóa thông tin đăng nhập do lỗi kết nối tạm thời.

Người dùng có thể thu hồi một agent đã kết nối từ Beatra Console bất kỳ lúc nào. Việc thu hồi sẽ vô hiệu hóa ngay lập tức thông tin đăng nhập. Chỉ chạy lại Device Authorization khi người dùng muốn kết nối lại bản cài đặt đó.

Sau khi cài đặt lần đầu hoặc thay thế Skill, hãy bắt đầu một phiên agent mới nếu môi trường host chỉ phát hiện các Skill tại thời điểm khởi động phiên.
