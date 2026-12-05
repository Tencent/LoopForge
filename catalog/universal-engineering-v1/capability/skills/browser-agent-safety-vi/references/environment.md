# Trước khi bắt đầu phiên

## Khả dụng của CLI

Nếu không tìm thấy `bsk`, hãy kiểm tra `PATH` và các bản cài đặt hiện có trước khi cài mới.
Trình cài đặt chính thức mặc định cài vào `~/.local/bin` (`bsk.exe` trên Windows); hãy kiểm tra
`BSK_INSTALL_DIR` nếu dùng vị trí tùy chỉnh. Tái sử dụng bản cài đặt hiện có bằng cách sửa
`PATH` hoặc dùng đường dẫn tuyệt đối của tệp thực thi. Nếu thiếu CLI, hãy làm theo
[hướng dẫn cài đặt](https://github.com/Tencent/BrowserSkill/blob/main/AGENT_INSTALL.md)
trên máy của Agent. Sau khi cài đặt hoặc sửa đường dẫn, hãy xác minh tệp thực thi
bằng `bsk --version` (hoặc đường dẫn tuyệt đối của tệp kèm `--version`).

## Kết nối từ xa

Để thiết lập hoặc ghép nối từ xa, hãy làm theo [hướng dẫn kết nối từ xa](https://github.com/Tencent/BrowserSkill/blob/main/docs/remote-extension-connection.md).

## Khởi động daemon cục bộ

Các lệnh cục bộ thông thường sẽ tự động khởi động daemon. Trong WorkBuddy/CodeBuddy, hoặc một host
có cơ chế thu dọn các tiến trình con của shell, hãy sử dụng quy trình sau trước khi chạy các lệnh phiên.
Điều này không làm thay đổi chính sách khởi động đối với các agent cục bộ khác.

### Tái sử dụng trước khi khởi động

Sử dụng cùng một tệp thực thi CLI và `BSK_HOME` hiện có của daemon trên host (hoặc giá trị
mặc định nếu chưa thiết lập). Đặt `BSK_AUTO_START=0` và chạy `bsk status --json`:

- **Trạng thái thành công:** tái sử dụng daemon. Trường `browsers` rỗng có nghĩa là tiện ích mở rộng
  cần được kết nối, chứ không phải cần thêm một daemon khác.
- **Thiếu daemon / không có trình lắng nghe:** kiểm tra xem đã có tác vụ nào của host đang khởi động
  daemon chưa. Kiểm tra tác vụ đó và chờ đến khi sẵn sàng; chỉ khởi chạy nếu chưa có tác vụ nào.
- **Lỗi quyền truy cập, hết thời gian chờ hoặc phản hồi không hợp lệ:** kiểm tra đường dẫn thực tế và quyền truy cập
  IPC. Những lỗi này không chứng tỏ rằng daemon không tồn tại.

`BSK_AUTO_START=0` chỉ tắt cơ chế tự khởi động ngầm. Nó vẫn cho phép chạy lệnh
`daemon start` tường minh, bao gồm tác vụ được quản lý bên dưới. Lặp lại cùng các biến môi trường đó trên
**mọi** lần gọi công cụ client; các phép gán biến môi trường trong shell có thể không được duy trì.
Không chọn thư mục mới hoặc thay đổi biến `HOME` toàn cục để né lỗi.
Đối với dịch vụ được quản lý từ bên ngoài, hãy giữ nguyên cấu hình và supervisor sở hữu nó.

### Khởi động được quản lý trong WorkBuddy/CodeBuddy

Sử dụng cơ chế chạy nền được quản lý trong lược đồ công cụ hiện tại, thường là Bash hoặc
PowerShell với `run_in_background: true`. Daemon chạy ở tiền cảnh
**bên trong** tác vụ nền đó. Đây là các tham số công cụ, không phải lệnh shell:

Bash, sử dụng thư mục daemon mặc định hiện có:

```json
{
  "command": "BSK_AUTO_START=0 bsk daemon start --foreground",
  "run_in_background": true
}
```

PowerShell, sử dụng thư mục daemon mặc định hiện có:

```json
{
  "command": "$env:BSK_AUTO_START = '0'; bsk daemon start --foreground",
  "run_in_background": true
}
```

Đối với thư mục tùy chỉnh, hãy đặt `BSK_HOME` thực tế trong cả lệnh khởi động lẫn các lần gọi
client. Bash dùng `BSK_HOME='/actual/path' BSK_AUTO_START=0 bsk ...`; PowerShell
dùng `$env:BSK_HOME = 'C:\actual\path'; $env:BSK_AUTO_START = '0'; bsk ...`.
Sử dụng đường dẫn CLI đã xác minh nếu cần. Cú pháp `& 'path/to/bsk.exe'` của PowerShell là một
toán tử gọi lệnh, không phải ký tự `&` ở cuối dòng trong Unix dùng để chạy nền một lệnh.

- Giữ lại ID tác vụ được trả về. Tác vụ daemon tiếp tục chạy là trạng thái bình thường: không chờ
  nó kết thúc hoặc hủy nó vì tưởng là tác vụ còn sót lại. Đọc trạng thái/đầu ra của nó bằng
  `TaskOutput` hoặc lệnh tương đương của công cụ, sử dụng truy vấn không chặn hoặc ngắn hạn.
- Không thay thế cơ chế thực thi nền được quản lý bằng `nohup`, `setsid`, `Start-Process`, `&` ở cuối lệnh, hoặc một lệnh
  sleep dài. Chỉ riêng `--foreground` là chưa đủ.
- Quyền truy cập đầy đủ hoặc tắt sandbox không đảm bảo vòng đời tiến trình. Hãy dùng
  cơ chế thực thi được host hỗ trợ; nếu sự cô lập ngăn cản IPC hoặc khả năng sống sót của
  tác vụ, hãy dùng ngoại lệ cho từng lần khởi chạy được cấp phép sẵn có. Không tự bịa
  tham số công cụ hoặc thay đổi quyền toàn cục. Giữ các lệnh gọi trình duyệt trong sandbox.

Các host khác có cơ chế dọn dẹp tiến trình con cần sử dụng cơ chế tác vụ bền vững tương đương của chúng.
Nếu không có cơ chế chạy nền nào khả dụng, hoặc công cụ từ chối/hạ cấp nó, không được
tuyên bố rằng tác vụ đã được khởi động. Nếu việc khởi động độc lập chưa từng thất bại trước đó và
không có bằng chứng về việc dọn dẹp tiến trình con, hãy thử `bsk daemon start` thông thường một lần,
sau đó xác minh từ một lần gọi riêng biệt với `BSK_AUTO_START=0`. Nếu không, hãy sử dụng
[hướng dẫn sandbox](https://github.com/Tencent/BrowserSkill/blob/main/docs/sandboxed-agents.md)
cho phương án dự phòng bằng terminal độc lập. Chỉ yêu cầu người dùng tự khởi chạy sau khi
xác định chắc chắn rằng host này không thể cung cấp đường dẫn khởi chạy bền vững hoạt động được;
hãy cung cấp sẵn câu lệnh đúng với shell, đường dẫn CLI và thư mục daemon thực tế của họ.

### Xác minh qua các lần gọi công cụ

Sau khi khởi chạy, hoặc nếu đã có tác vụ khởi động, hãy truy vấn trạng thái trong một **lần gọi
công cụ shell riêng biệt**. Ví dụ, tham số client PowerShell là:

```json
{
  "command": "$env:BSK_AUTO_START = '0'; bsk status --json"
}
```

Lặp lại phép gán `BSK_HOME` tùy chỉnh nếu đã dùng ở trên. Trong quá trình khởi động, thực hiện tối đa
năm lần kiểm tra với khoảng nghỉ một giây cho các trường hợp thiếu endpoint, tranh chấp phát hiện dịch vụ (discovery race) hoặc
lỗi quá thời gian tạm thời; dừng lại ngay khi gặp lỗi quyền truy cập hoặc lỗi giao thức. Chỉ riêng ID tác vụ, PID hoặc
dòng log `daemon ready` chưa chứng tỏ daemon đã sẵn sàng. Chỉ tiếp tục sau khi kiểm tra trạng thái thành công.
Nếu tác vụ thoát (bao gồm lỗi khóa tệp) hoặc không bao giờ đạt trạng thái sẵn sàng, hãy kiểm tra
đầu ra của nó và `bsk logs`, rồi kiểm tra lại trạng thái: có thể một tiến trình gọi khác đã khởi động
daemon. Hãy tái sử dụng nếu kết nối được; nếu không, hãy báo cáo lỗi quan sát được thay vì
lặp lại việc khởi chạy, xóa tệp thời gian chạy hoặc khởi động lại daemon dùng chung.

Tạo phiên và thực hiện thao tác trình duyệt tiếp theo trong các lần gọi công cụ riêng biệt
bằng ID phiên được trả về. Khi hoàn tất, chỉ dừng phiên của bạn; giữ cho
tác vụ daemon dùng chung tiếp tục chạy. Ở các lần sử dụng sau, hãy thăm dò lại thay vì dựa vào một
ID tác vụ cũ. Việc thoát do nhàn rỗi hoặc tắt host có thể đòi hỏi phải khởi chạy lại. Nếu daemon
đã bị thay thế, hãy kiểm tra trạng thái phiên trước khi tiếp tục; không phát lại các hành động một cách mù quáng.
Cảnh báo nhận dạng tiến trình cục bộ vẫn cho phép chạy các lệnh trình duyệt khi IPC hoạt động.
Đối với các lỗi khởi động khác, hãy thử lại một lần, sau đó dùng `bsk doctor`.

## Thời gian chờ nhàn rỗi

Các phiên và daemon cục bộ tuân theo các biến môi trường dự phòng khi
cờ CLI tương ứng bị bỏ qua:

- `BSK_SESSION_IDLE` (mặc định `5m`): Thời gian tồn tại của phiên không hoạt động trước khi
  daemon thu hồi phiên (ví dụ: `10m`, `30m`, `1h`). Bị ghi đè bởi
  `bsk daemon start --session-idle <DURATION>`.
- `BSK_DAEMON_IDLE` (mặc định `10m`): Tổng khoảng thời gian không hoạt động trước khi một
  daemon cục bộ không gắn kết thoát (ví dụ: `30m`, `2h`). Bị ghi đè bởi
  `bsk daemon start --daemon-idle <DURATION>`; bị bỏ qua trong `--mode server`.

Cả hai biến đều áp dụng cho khởi động tự động (`ensure_daemon`) cũng như các lần khởi động tường minh
`bsk daemon start`, `bsk daemon restart` và khởi động lại qua `bsk update`. Khi một
daemon đang chạy sẵn, hãy chạy `bsk daemon restart` để áp dụng các giá trị thời gian chờ mới.

## Kết nối tiện ích mở rộng

Nếu tiện ích mở rộng dự kiến vẫn bị ngắt kết nối sau các bước thiết lập phù hợp ở trên,
hãy chạy `bsk doctor` trên máy của Agent với cùng môi trường daemon đó và
làm theo các gợi ý xử lý lỗi của nó. Tiện ích mở rộng bị ngắt kết nối không chứng tỏ rằng nó bị thiếu.
Nếu cần cài đặt hoặc thực hiện các bước kết nối phía trình duyệt, hãy hướng dẫn người dùng tới
[hướng dẫn thiết lập tiện ích mở rộng](https://github.com/Tencent/BrowserSkill/blob/main/AGENT_INSTALL.md#4-connect-the-browser-extension).
Sau khi thiết lập hoặc sửa chữa, hãy chạy lại `bsk doctor` với cùng môi trường đó và xử lý
mọi kiểm tra `fail` còn lại trước khi bắt đầu phiên.

Khi gặp `pairing_required` hoặc gợi ý ghép nối cục bộ, hãy chạy `bsk daemon pair` với
cùng môi trường đó và nhờ người dùng dán liên kết riêng tư vào phần cài đặt
kết nối của tiện ích mở rộng. Chờ trạng thái Connected / Verified, sau đó kiểm tra lại bằng doctor.
Không đưa bí mật ghép nối vào nhật ký hoặc báo cáo chia sẻ. `already_paired` giữ nguyên
kết nối hiện tại; chỉ sử dụng `pair --replace BROWSER_ID` khi có chủ ý
thay thế. `replace_mismatch` cần một liên kết thông thường cho hồ sơ mới; thu hồi
thiết bị cũ không dùng đến một cách riêng biệt. Không bao giờ tự động bật skip/trust-local.
Các thư mục home bsk độc lập yêu cầu ghép nối riêng biệt.
