# Phát triển đám mây WeChat: Truy vấn, triển khai và đẩy tin nhắn

Đọc theo nhu cầu khi xử lý môi trường đám mây, cloud function, cơ sở dữ liệu, lưu trữ hoặc đẩy tin nhắn của WeChat Mini Program / Mini Game. Trang này được tổng hợp dựa trên `cloudbase-operator`, tài liệu tham khảo đẩy tin nhắn và `tools.yaml` của Skill Công cụ nhà phát triển WeChat do người dùng cung cấp, thuộc nhóm năng lực phát triển Mini Program phổ thông.

## Mục tiêu, ủy quyền và trạng thái

- Kết nối các công cụ hiện khả dụng theo [Môi trường và kết nối](environment.md). Phần bên dưới sử dụng tên tham số trong schema của công cụ; tùy chọn CLI thực tế cần đối chiếu qua `--help` của công cụ tương ứng, không tự đoán tùy chọn theo kiểu camelCase/snake_case.
- Cố định `appid + env` trước khi thao tác tài nguyên. `appid` có thể lấy từ người dùng hoặc cấu hình dự án đang hiệu lực đã đối chiếu; khi chỉ có đường dẫn dự án thì chạy `cloud_env_list(project=<đường dẫn tuyệt đối>)` trước. Nếu truyền đồng thời `appid` và `project`, công cụ này ưu tiên dùng `appid`.
- Tiếp tục sử dụng môi trường đã được chọn rõ ràng. Khi chưa rõ ràng thì liệt kê môi trường trước và xác nhận mục tiêu, không tự ý chọn với lý do "cái đầu tiên", "chỉ có một cái" hoặc tên giống dev; không đoán ID môi trường. Sau khi tác vụ đã được ủy quyền và mục tiêu, phạm vi đã rõ ràng thì tiếp tục thực thi, không lặp lại việc xác nhận qua chat cho từng bước.
- Triển khai, sửa đổi cơ sở dữ liệu, tải lên/xóa lưu trữ và thay đổi cấu hình đẩy tin nhắn sẽ ảnh hưởng đến tài nguyên bên ngoài. Chỉ gửi thực thi trong phạm vi người dùng đã ủy quyền, tuân thủ cơ chế xác nhận của chính IDE/công cụ; khi trả về `taskId` thì truy vấn tác vụ gốc theo [quy tắc bất đồng bộ tại trang đầu](index.md). Không gửi lại sau khi bị từ chối, hết thời gian chờ xác nhận hoặc bị hủy; khi gián đoạn truyền tải hoặc quá thời gian chờ khiến kết quả ghi chưa rõ ràng, phải kiểm tra tác vụ gốc và trạng thái mục tiêu trước để tránh ghi trùng lặp.
- Danh tính kế thừa trạng thái đăng nhập của máy chủ (host) hoặc giao diện tệp thông tin xác thực cục bộ. Khóa bí mật, khóa riêng tư, phiếu đăng nhập và thông tin xác thực tạm thời không được đưa vào hội thoại, tham số lệnh, mã nguồn, nhật ký (log) hoặc bộ nhớ mô hình. Không sao chép phiên web, tham số CGI tầng thấp hoặc giao diện chưa công khai để vượt qua quyền hạn của IDE.

## Môi trường và Cloud Function

| Mục đích | Công cụ | Tham số schema chính |
| --- | --- | --- |
| Liệt kê môi trường | `cloud_env_list` | `appid` hoặc `project`; ưu tiên chỉ định rõ AppID |
| Liệt kê cloud function | `cloud_fn_list` | `env`, cùng với `appid` hoặc `project` |
| Kiểm tra trạng thái hàm | `cloud_fn_info` | Các tham số trên và `names`, trong đó `names` là chuỗi tên hàm phân tách bằng dấu phẩy |
| Triển khai toàn bộ một hàm | `cloud_fn_deploy` | `appid`, `env`, đường dẫn thư mục tuyệt đối `path`; tham số boolean tùy chọn `remote-npm-install` |
| Triển khai gia tăng | `cloud_fn_inc_deploy` | `appid`, `env`, `path`, `file`; `file` là đường dẫn tệp hoặc thư mục tương đối so với thư mục hàm đó |

Khi cần định vị hàm hiện có, hãy list trước rồi mới info. Tên thư mục hàm chính là tên hàm mục tiêu triển khai, không coi thư mục cha chứa nhiều hàm là thư mục của một hàm đơn lẻ. Khi phụ thuộc cần cài đặt npm trên đám mây thì bật `remote-npm-install`, đồng thời đối chiếu `package.json` của hàm; không thể chỉ dựa vào việc có `node_modules` cục bộ mà cho rằng phụ thuộc trên đám mây đã sẵn sàng. Khi danh sách phụ thuộc thay đổi thì ưu tiên triển khai toàn bộ để tránh việc tải lên tệp gia tăng bỏ sót bước cài đặt.

Yêu cầu triển khai được tiếp nhận không đồng nghĩa với triển khai hoàn tất; cần đánh giá theo kết quả tác vụ cuối cùng và trạng thái hàm mục tiêu. Khi đã được ủy quyền và cần xác minh hành vi nghiệp vụ, hãy tiếp tục kiểm tra lời gọi thực tế, nhật ký và nhánh thất bại, không coi "triển khai hàm thành công" là toàn bộ chuỗi nghiệp vụ đã thành công. Khi môi trường chưa được kích hoạt hoặc không có quyền thì báo cáo điều kiện tiên quyết thực tế, không thử lại theo vòng lặp.

## Cơ sở dữ liệu đám mây

Các công cụ dưới đây truyền tường minh `appid + env` rồi mới chỉ định collection. Khi đọc, hãy dùng điều kiện hẹp, chỉ lấy các trường cần thiết và giới hạn số lượng kết quả trước để tránh đưa dữ liệu người dùng không liên quan vào ngữ cảnh.

| Công cụ | action / Tham số |
| --- | --- |
| `cloud_db_read_struct` | `action`: `listCollections`, `describeCollection`, `checkCollection`, `listIndexes`, `checkIndex`; điền `collectionName`, `indexName` tùy theo thao tác, có thể dùng `limit`, `offset` |
| `cloud_db_read_doc` | `collectionName`; tùy chọn `query`, `projection`, `sort`, `limit`, `offset`. `sort` là một mảng, ví dụ `[{"key":"createdAt","direction":-1}]` |
| `cloud_db_write_struct` | `action`: `createCollection`, `updateCollection`, `deleteCollection`; `collectionName`; khi cập nhật, `updateOptions` sử dụng `CreateIndexes`/`DropIndexes`, cấu trúc bên trong lấy theo tài liệu trợ giúp thực tế |
| `cloud_db_write_doc` | `action`: `insert`, `update`, `delete`; `collectionName`. Khi chèn dùng mảng `documents`; khi cập nhật/xóa dùng `query`; nội dung cập nhật đặt trong `update`, có thể dùng `isMulti` và `upsert` khi cập nhật |

Kiểm tra cấu trúc trước rồi mới đọc các tài liệu khớp với mục tiêu. Khi cập nhật, ưu tiên sử dụng các toán tử như `$set`, `$inc`, `$unset` để giữ nguyên các trường không liên quan. Trước khi cập nhật/xóa phải xác định rõ phạm vi bộ lọc; điều kiện lọc rỗng, thao tác nhiều bản ghi, xóa collection hoặc xóa chỉ mục không được để giá trị mặc định của công cụ quyết định thay người dùng. Không thực thi lại thao tác chèn không lũy đẳng hoặc `$inc` chỉ vì thử lại.

Với tham số JSON phức tạp, hãy tạo tệp cục bộ và truyền vào qua các tùy chọn `--*-file` như `--query-file` khi CLI hỗ trợ; không ghép nối JSON chưa escape hoặc giá trị nhạy cảm trực tiếp trong shell. Việc dùng tệp đầu vào cũng không có nghĩa là được phép ghi thông tin xác thực vào kho mã nguồn.

## Lưu trữ đám mây

| Công cụ | action | Tham số chính |
| --- | --- | --- |
| `cloud_query_storage` | `list`, `info`, `url`, `read` | `appid`, `env`, `cloudPath`; tùy chọn `maxAge` chỉ định số giây hiệu lực của liên kết tạm thời |
| `cloud_manage_storage` | `upload`, `download`, `delete` | `appid`, `env`, `cloudPath`; upload/download dùng `localPath`; thao tác thư mục dùng `isDirectory` |

Dùng list/info kiểm tra đường dẫn trước; phân biệt rõ đường dẫn đám mây, Cloud FileID và đường dẫn cục bộ. `download` sẽ ghi tệp cục bộ nên cần kiểm tra đường dẫn đích và tệp hiện có trước; upload/delete sẽ thay đổi dữ liệu trên đám mây. Khi xóa thư mục bắt buộc phải xác định rõ phạm vi thư mục và dùng `isDirectory`, tránh biến nhầm thao tác trên một tệp thành xóa toàn bộ tiền tố.

Liên kết tạm thời trong `url` hoặc kết quả tải lên chỉ dùng cho tác vụ hiện tại, không mã hóa cứng làm địa chỉ tài nguyên vĩnh viễn và cũng không ghi vào tài liệu dài hạn; không suy diễn khả năng truy cập vĩnh viễn dựa trên các trường gợi ý như `publicUrl`, `note`. Khi nghiệp vụ cần định danh bền vững, hãy dùng các định danh được hỗ trợ do công cụ thực tế trả về như FileID và lấy địa chỉ truy cập theo cơ chế của nền tảng.

## Đẩy tin nhắn và phản hồi chăm sóc khách hàng

### Truy vấn trước, cấu hình sau

| Công cụ | Tham số và ý nghĩa |
| --- | --- |
| `cloud_query_msg_push` | `appid`, `action=list` truy vấn cấu hình hiện tại, khi tác vụ nhắm tới môi trường cụ thể thì truyền `env` để lọc; `action=listSupportedEvents` truy vấn ràng buộc tin nhắn/sự kiện hợp lệ, có thể không truyền `env` |
| `cloud_manage_msg_push` | Bắt buộc `appid`, `env`, `function_name`, `action`; các hành động quản lý thông thường gồm `subscribe`, `unsubscribe`, `setEnable`, `ensureCloudFunctionMode` |
| Đăng ký theo loại tin nhắn | Khi `msg_type` là `text`, `image`, `voice`, `video`, `miniprogrampage`, không truyền `event_types` |
| Đăng ký theo sự kiện | `msg_type=event`, dùng mảng `event_types` điền tường minh các sự kiện mục tiêu đã truy vấn được |
| Bật/tắt đăng ký | `action=setEnable` kết hợp với `enable: true/false` |

Cùng một cặp `(MsgType, Event)` chỉ có thể liên kết với một cloud function, việc liên kết lại sẽ thay thế hàm cũ; hãy kiểm tra các liên kết hiện có và ảnh hưởng đến tác vụ trước. **Không sử dụng ví dụ subscribe lược bỏ tham số**: `msg_type` mặc định của công cụ này là `event`, việc bỏ qua danh sách sự kiện có thể mặc định đăng ký các sự kiện liên quan đến thanh toán ảo; tác vụ chăm sóc khách hàng dạng text phải chỉ định rõ `msg_type=text`, không được kích hoạt nhầm đăng ký nghiệp vụ khác.

Khi truy vấn cần chú ý `pushMode`. Ở chế độ Cloud Hosting (云托管), các liên kết cloud function hiện có có thể không còn hiệu lực, và các thao tác subscribe/unsubscribe/setEnable thông thường sẽ bị từ chối. Chuyển về chế độ cloud function bằng `ensureCloudFunctionMode`, nhưng việc chuyển chế độ có thể ảnh hưởng đến phía nhận hiện tại nên phải thực hiện trong phạm vi được ủy quyền của tác vụ hiện tại.

Schema được cung cấp còn liệt kê `ensureContainerMode` và `setContainerCallback`, nhưng không khai báo tham số đường dẫn callback của container. Chỉ sử dụng khi phần trợ giúp của phiên bản công cụ cài đặt thực tế hỗ trợ rõ ràng các tham số cần thiết, nếu không hãy thao tác qua bảng điều khiển đẩy tin nhắn trong IDE; không đoán tên trường đường dẫn. Khi phía thượng nguồn báo xung đột phiên bản cấu hình, hãy list lại để đọc trạng thái, đối chiếu mục tiêu rồi mới quyết định có gửi hay không; không tự bịa ra tham số `version` chưa được schema khai báo.

### Nghiệm thu phản hồi tự động chăm sóc khách hàng

1. Triển khai cloud function phía nhận cùng các phụ thuộc cần thiết. Giá trị trả về của cloud function đẩy tin nhắn không tự động trở thành phản hồi chăm sóc khách hàng; để phản hồi cần dùng `cloud.openapi.customerServiceMessage.send` gửi tới đối tượng nhận do sự kiện lần này cung cấp, đồng thời khai báo `customerServiceMessage.send` trong `permissions.openapi` của tệp `config.json` thuộc hàm. Điều kiện gọi, giới hạn thời gian và tần suất tuân theo yêu cầu năng lực chính thức hiện hành và kết quả trả về thực tế.
2. Triển khai hàm mục tiêu, xác nhận phụ thuộc đã sẵn sàng trên đám mây; liên kết rõ ràng loại tin nhắn/sự kiện. Không in toàn bộ tin nhắn người dùng, phiếu danh tính hoặc toàn bộ payload callback vào nhật ký.
3. Mini Program cung cấp lối vào chăm sóc khách hàng theo yêu cầu, ví dụ `open-type="contact"`; kích hoạt tin nhắn trên thiết bị thật trong kịch bản nghiệp vụ hợp lệ, sau đó đối chiếu nhật ký trên đám mây và phản hồi thực tế nhận được. Khi không có công cụ nào cung cấp khả năng truy vấn nhật ký ổn định, hãy kiểm tra trong nhật ký cloud function tại bảng điều khiển CloudBase của IDE, không đi vòng xuống CGI tầng thấp.
4. Phân biệt rõ bốn kết quả: triển khai hàm, liên kết thành công, kích hoạt trên điện thoại và gửi phản hồi tới nơi. `upload` chỉ tải gói mã nguồn lên, không tự động chứng minh đã thiết lập bản trải nghiệm, gửi xét duyệt hoặc phát hành chính thức; xem đường dẫn xem trước nhanh trên điện thoại và mã QR tại [Xác minh Mini Program](../miniprogram.md).

Báo cáo cần giữ lại các mục thành công/thất bại, `appid + env` mục tiêu, tên tài nguyên và trạng thái tác vụ; lọc bỏ dữ liệu cá nhân không liên quan và thông tin xác thực tạm thời trong kết quả trả về. Thành công một phần không được gộp chung thành thành công toàn bộ, kết quả chưa rõ không được ghi là đã hoàn tác (rollback).

Quay lại [Trang đầu Công cụ nhà phát triển WeChat](index.md).
