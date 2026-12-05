# Công cụ Nhà phát triển WeChat: Phiên bản, điểm vào và môi trường chạy

Trang này điều chỉnh tương thích cho `wechatide-skill` **0.3.11** do người dùng cung cấp (đối chiếu ngày 2026-10-08), dùng để gọi giao diện công cụ `wechatide` mới của Công cụ Nhà phát triển WeChat. Đây không phải là phụ thuộc tổng thể của Dev God: việc viết mã, điều chỉnh cấu hình cục bộ, kiểm tra tĩnh và các bài kiểm thử không phụ thuộc IDE vẫn có thể tiếp tục, chỉ các thao tác IDE tương ứng mới bị chặn do thiếu hụt môi trường. Xem quy trình nghiệp vụ tại [Tiểu chương trình WeChat](../miniprogram.md).

## Yêu cầu phiên bản: phân biệt hướng dẫn cài đặt gốc, ngưỡng của gói này và phiên bản giao thức

| Hạng mục | Kết quả đối chiếu lần này | Cách sử dụng |
|---|---|---|
| Hướng dẫn cài đặt do người dùng cung cấp | Nightly Electron Build **2.02.2607032 trở lên** | Là yêu cầu gốc tham chiếu trong lần này; không được dùng nó để thay thế ngưỡng kiểm tra cao hơn hiện tại của gói này |
| Kiểm tra cài đặt của bản gốc 0.3.11 | `MIN_COMPATIBLE_VERSION` trong `install-root.mjs` là **2.02.2607152**; `check-installation.mjs` chấp nhận bản Electron bằng hoặc cao hơn giá trị này, đồng thời yêu cầu CLI phải khả dụng | Chỉ riêng số phiên bản đạt ngưỡng không đồng nghĩa với việc đăng nhập, giao thức và mọi công cụ đều khả dụng |
| Chọn gói tải xuống của bản gốc 0.3.11 | `resolve-download.mjs` chỉ chọn gói **lớn hơn hẳn 2.02.2607152** | Cài đặt mới hoặc sửa lỗi tương thích đều lọc theo mức này; khi sửa lỗi tương thích, ưu tiên bản Nightly đạt ngưỡng |
| Phiên bản giao thức Skill mà mô-đun này tương thích | **0.3.11**, lấy từ `SKILL.md` gốc ở upstream, không phải `skill.yaml` | `check_wechatide_status --skill-version` bắt buộc phải truyền giá trị này, **không được truyền phiên bản sản phẩm của chính Dev God** |

Trước khi cập nhật môi trường, hãy đối chiếu phiên bản, hệ điều hành và kiến trúc được cung cấp tại thời điểm đó từ [Trang tải xuống chính thức](https://developers.weixin.qq.com/miniprogram/dev/devtools/download.html) và [Nhật ký cập nhật Nightly](https://developers.weixin.qq.com/miniprogram/dev/devtools/log#nightly). Nội dung ghi nhận ở đây là yêu cầu thực tế của gói 0.3.11 được cung cấp, không khẳng định đây là ngưỡng cố định vĩnh viễn của trang chính thức. Nếu tài liệu chính thức phiên bản mới nâng cao yêu cầu, hãy đối chiếu các thay đổi trước rồi mới cập nhật mô-đun này, không chỉ sửa mỗi chuỗi phiên bản.

Trong quy tắc chọn gói của upstream, chữ số cuối `0 / 1 / 2` của phiên bản lần lượt chỉ bản Ổn định / RC / Nightly. Khi cài đặt thông thường, ưu tiên bản Ổn định đạt ngưỡng; khi thiếu, upstream sẽ lùi về RC, Nightly và cần nêu rõ kênh phân phối thực tế. Khi bản RC hiện tại đã xác định thiếu giao diện cần thiết, hoặc xuất hiện lỗi không tương thích công cụ/tham số rõ ràng sau `agent_ahead`, hãy chuyển sang bản Nightly đạt ngưỡng; việc mở cổng CLI cũ không thể thay thế cho nâng cấp giao diện này. Không được tự đoán hoặc ghép nối URL gói cài đặt.

## Kết nối lần đầu và khi lệnh không khả dụng

Bản tương thích này **không đóng gói các script installer từ upstream**, không được thực thi `skills/installer/scripts/*` không tồn tại. Khi chuẩn bị gọi giao diện mới lần đầu, hoặc khi gọi thất bại báo lệnh không khả dụng, hãy dùng các kiểm tra chỉ đọc sẵn có của host để xác nhận các mục sau; không được cài đặt phần mềm chỉ vì mới nạp Dev God.

1. Xác nhận vị trí cài đặt thực tế. Đường dẫn phổ biến trên macOS là `/Applications/wechatwebdevtools.app`; đường dẫn tùy chỉnh lấy theo thông tin người dùng/host đã biết, thư mục mặc định không tồn tại không đồng nghĩa với việc chưa cài đặt. Trên Windows cũng đối chiếu thư mục cài đặt thực tế tương tự.
2. Phân biệt runtime và phiên bản. Dấu hiệu NW.js cũ trên macOS là `Contents/Resources/package.nw/package.json`, còn phiên bản Electron lấy từ `Contents/Resources/app.asar.unpacked/package.json`; trên Windows tương ứng là `code/package.nw/package.json` và `resources/app.asar.unpacked/package.json`. Chỉ đọc trường phiên bản cần thiết, không kết xuất toàn bộ thư mục cài đặt và cấu hình. NW.js cũ không hỗ trợ bản tương thích này; không được tiếp tục gửi lệnh gọi giao diện mới chỉ vì tên công cụ giống nhau.
3. Xác nhận điểm vào mới: trên macOS là `<App>/Contents/MacOS/wechatide`, trên Windows là `<thư mục cài đặt>/wechatide.cmd`. Các lệnh cũ `cli`, `cli.bat`, `wechatidecli` không cùng giao thức, không thể dùng thay thế trực tiếp cho lệnh này. Quy trình cũ có thể sử dụng riêng theo tài liệu của chính nó, nhưng bằng chứng và tham số phải tách biệt.
4. Khi không tìm thấy trong `PATH` nhưng điểm vào tại thư mục cài đặt khả dụng, ưu tiên dùng đường dẫn tuyệt đối đã xác nhận; không tải lại hoặc cài đặt lại vì lý do này. Script tạo symlink ở upstream sẽ ghi vào `/usr/local/bin`, `~/.local/bin`, shell rc hoặc `PATH` người dùng Windows; mô-đun này không tự động thực hiện các sửa đổi đó.
5. Chỉ khi tác vụ thực sự cần IDE và bản cài đặt bị thiếu/không tương thích, mới nêu rõ phần thiếu hụt cụ thể rồi xử lý tải xuống hoặc cài đặt theo ủy quyền của người dùng. Nếu chỉ yêu cầu tải xuống thì không chạy bộ cài đặt. Chọn hệ điều hành và kiến trúc thực tế theo gói chính thức; quy trình cài đặt macOS ở upstream yêu cầu `.pkg`. Nếu bản cài từ DMG có sẵn đạt chuẩn về phiên bản và điểm vào, không yêu cầu cài lại chỉ vì định dạng gói. Trên Linux/môi trường không có giao diện desktop, không giả định là có gói desktop được hỗ trợ.

`wechatide` cần môi trường thực thi có thể truy cập desktop cục bộ của máy. Nếu sandbox của host chặn quyền truy cập này, hãy tuân thủ cơ chế phân quyền của host; không được tự ý vượt qua lớp cô lập và không thử đi thử lại cùng một đường dẫn không khả dụng. Hãy tiếp tục các công việc lập trình có thể hoàn thành độc lập, đồng thời liệt kê rõ các bước kiểm chứng cần thực hiện trong môi trường desktop.

## Kiểm tra trạng thái theo từng phiên làm việc

Kiểm tra một lần trước khi sử dụng các công cụ nghiệp vụ IDE này lần đầu trong phiên làm việc hiện tại. `<clientName>` sử dụng tên sản phẩm thực tế của host và giữ đồng nhất với hộp thoại cấp quyền; các tham số lệnh và đường dẫn phải được trích dẫn đúng theo shell của host.

```text
wechatide -c <clientName> check_wechatide_status --skill-version 0.3.11
```

Nếu `PATH` chưa sẵn sàng, hãy thay tên lệnh bằng đường dẫn tuyệt đối đã xác nhận của `wechatide`. Ví dụ trên không chứa thông tin xác thực; nếu điểm vào có bật xác thực, hãy xử lý bằng cấu hình bảo mật của host theo mục tiếp theo. Khi tham số thay đổi, hãy tra cứu phần trợ giúp của chính công cụ đã cài đặt trước, không đoán tên công cụ hay thêm tham số không tồn tại.

Đánh giá theo thứ tự: **lệnh gọi có thành công không → quan hệ phiên bản giao thức → trạng thái đăng nhập → xác thực của điểm vào tương ứng**. Thông thường chỉ được tiếp tục khi có `equal` hoặc `agent_ahead`, `loginExpired: false` và thỏa mãn xác thực tại điểm vào đó; không được suy diễn là thành công nếu gặp trường không xác định hoặc kiểm tra thất bại.

| Giá trị trả về / Hiện tượng | Cách xử lý |
|---|---|
| `versionRelation: skip_check` | Truyền bổ sung phiên bản giao thức upstream `0.3.11`; không được coi việc bỏ qua kiểm tra là đã sẵn sàng |
| `equal` | Tiếp tục đối chiếu đăng nhập và xác thực điểm vào |
| `agent_ahead` | Ghi nhận rủi ro tương thích cụ thể do mô-đun này có thể đi trước IDE; nếu các điều kiện còn lại đều đạt thì có thể tiếp tục. Chỉ đề xuất nâng cấp khi phát sinh lỗi tương thích rõ ràng như thiếu công cụ/tham số, không được dựa vào trường này để cài đặt lặp đi lặp lại |
| `agent_behind` | `skillPath` trả về chỉ dùng làm nguồn tài liệu cập nhật; đọc các giao diện liên quan và thay đổi ở phiên bản mới, cập nhật bản tương thích của mô-đun này rồi kiểm tra lại. **Không được ghi đè toàn bộ thư mục của Dev God, cũng không được ghi mô-đun này ngược vào thư mục cài đặt IDE**. Không chỉ sửa `--skill-version` để giả mạo khớp phiên bản; các thao tác liên quan đến IDE phải chờ cập nhật tương thích, còn tác vụ thuần mã nguồn vẫn tiếp tục |
| `loginExpired: true` | Sử dụng quy trình đăng nhập chính thức và để người dùng quét mã hoàn tất, sau khi thành công thì kiểm tra lại. Không được đọc vé đăng nhập hoặc quét tệp xác thực cục bộ |
| `success: false` và `loginExpired: false` | Ghi nhận lỗi mạng/trạng thái sau khi đã che thông tin nhạy cảm và thử lại có giới hạn; không kết luận ngay là hết hạn đăng nhập, cũng không đăng nhập lại liên tục ngay lập tức |
| Lệnh không tồn tại, điểm vào không thể thực thi, runtime hoặc phiên bản không tương thích | Quay lại phần chẩn đoán cài đặt/điểm vào ở trên; chỉ rõ đang bị kẹt ở bước nào |

Trong cùng một phiên làm việc và cùng một môi trường hợp lệ, sau khi kiểm tra thành công thì các bước nghiệp vụ dùng lại kết quả đó; chỉ đối chiếu lại khi đăng nhập hết hiệu lực, IDE được cập nhật/khởi động lại, kết nối thay đổi hoặc có lỗi tương thích rõ ràng, không kiểm tra lặp lại trước mỗi lần biên dịch. Lưu giữ đường dẫn tuyệt đối của dự án, trạng thái không nhạy cảm và mã tác vụ chờ xử lý; không ghi dữ liệu xác thực vào bản bàn giao.

## Xử lý riêng biệt thông tin xác thực CLI và MCP

Ủy quyền tên ứng dụng khách, token tùy chọn của CLI và MCP Token là các bước kiểm tra khác nhau, không thể thay thế cho nhau.

| Điểm vào | Quy tắc của bản gốc 0.3.11 | Cách xử lý của bản tương thích này |
|---|---|---|
| `wechatide -c` / skill-call | Không kiểm tra token khi chưa bật token CLI; chỉ yêu cầu khi có `cliTokenRequired: true`, trường tương thích `tokenRequired: true` hoặc `cli_token_required` | Không chặn lệnh gọi CLI không có token chỉ vì `mcpTokenRequired: true`; khi thực sự yêu cầu token, sử dụng cấu hình bảo mật của host hoặc chương trình cục bộ đọc từ tệp thông tin xác thực ngay bên trong tiến trình |
| `wechatide mcp` / Inspector / MCP HTTP | Bắt buộc phải có MCP Token độc lập; lấy từ cấu hình MCP sao chép tại mục "Cài đặt → Bảo mật" trong Công cụ Nhà phát triển | Người dùng tự hoàn tất thiết lập trong giao diện cấu hình bảo mật của host; tuyệt đối không gửi Token trong cấu hình cho mô hình. Khi gặp `mcp_token_invalid`, hãy cập nhật cấu hình này, không dùng token CLI để thay thế |

**Thông tin xác thực tuyệt đối không được đi vào hội thoại, bộ nhớ mô hình, kho mã nguồn, báo cáo, văn bản câu lệnh hoặc đầu ra công cụ.** Không áp dụng theo yêu cầu "để Agent ghi nhớ CLI Token" của upstream; không đòi hỏi dạng văn bản thuần, không lục tìm tệp xác thực nội bộ của IDE. Chỉ cho phép chương trình đọc tệp nội bộ rồi gọi công cụ, hoặc kênh xác thực bảo mật mà host đã cung cấp truyền giá trị thực tế; không được tự bịa ra rằng CLI chính thức có tham số `--token-file`.

Mô-đun này không cung cấp trình bao bọc thông tin xác thực. Nếu công cụ hiện tại yêu cầu token nhưng kênh bảo mật của host hoặc chương trình truyền thông tin xác thực cục bộ chưa được cấu hình, hãy báo cáo chính xác điểm vào nào đang thiếu kết nối xác thực và tạm dừng thao tác tại điểm vào đó; không dùng Token giữ chỗ, giá trị rỗng hoặc ghép Token vào câu lệnh để cố vượt qua. Tiếp tục các công việc của dự án không phụ thuộc vào xác thực này.

## Cần ghi nhận gì khi hoàn tất kết nối môi trường

Chỉ báo cáo phiên bản IDE đã xác nhận, runtime, đường dẫn điểm vào, quan hệ phiên bản giao thức, trạng thái sẵn sàng đăng nhập/xác thực, cùng các thao tác cụ thể đã thực thi thành công. Phân biệt rõ giữa "trường phiên bản đạt ngưỡng", "kiểm tra trạng thái thông qua" và "xem trước/tự động hóa thực tế thành công"; không tầng nào có thể thay thế tầng kế tiếp, và càng không thể thay cho việc kiểm chứng trên thiết bị điện thoại thật.
