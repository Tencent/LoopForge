# Cấu hình dự án WeChat: Tệp dùng chung và ghi đè cục bộ

Đọc trang này khi chỉnh sửa AppID, thư mục mã nguồn, thư viện cơ sở, thiết lập biên dịch, xác thực tên miền hoặc quan hệ đóng gói npm. Trang này được tổng hợp dựa trên kịch bản `project-config` và bảng trường trong Skill WeChat DevTools do người dùng cung cấp; phạm vi hỗ trợ cụ thể lấy theo công cụ phát triển hiện tại và [tài liệu cấu hình dự án chính thức](https://developers.weixin.qq.com/miniprogram/dev/devtools/projectconfig.html).

## Chỉnh sửa tệp trực tiếp

Các tác vụ loại này chỉ cần dùng công cụ tệp cục bộ là được, không cần gọi `wechatide`, cũng không cần kiểm tra cài đặt, khởi chạy IDE hay đăng nhập chỉ để chỉnh sửa JSON. Không sử dụng công cụ đọc/ghi cấu hình đã bị loại bỏ. Nếu sau đó thực sự cần biên dịch, xem trước hoặc tải lên, hãy chuẩn bị công cụ theo [Môi trường và kết nối](environment.md).

1. Tìm `project.config.json` tại thư mục gốc của dự án, đồng thời kiểm tra xem có tồn tại `project.private.config.json` hay không. Với dự án dùng framework, cần xác định thêm nguồn sinh cấu hình để tránh lần build tiếp theo ghi đè mất các thay đổi.
2. Hiểu rõ các trường dùng chung và giá trị thực tế sau khi được tệp private ghi đè, đặc biệt là `appid`, thư viện cơ sở và `setting`. Các thiết lập cùng tên đã có trong tệp riêng tư được ưu tiên hơn; không thể chỉ đọc tệp dùng chung mà kết luận môi trường đang có hiệu lực.
3. Chọn tệp theo bảng dưới đây, hợp nhất các trường cần thiết và đảm bảo JSON hợp lệ, giữ nguyên các trường không liên quan và các chỉnh sửa của người dùng. Không viết lại toàn bộ cấu hình thành mẫu ví dụ.
4. Kiểm tra xem phần ghi đè riêng tư có làm thay đổi mất hiệu lực hay không, nêu rõ tệp đã sửa, trường đã sửa và các lưu ý cần biên dịch lại hoặc mở lại dự án. Chỉ sửa cấu hình không đồng nghĩa với việc đã xác minh kết quả chạy thực tế.

| Tệp | Nội dung ghi vào | Nguyên tắc xử lý |
| --- | --- | --- |
| `project.config.json` | Thiết lập dùng chung cho cả nhóm, cùng các cấu hình ảnh hưởng đến biên dịch và sản phẩm đầu ra khi tải lên | Các công tắc sản phẩm đầu ra ghi tại đây; không dùng tệp private trên máy cục bộ để thay thế cấu hình nhóm |
| `project.private.config.json` | Tùy chọn gỡ lỗi và phát triển trên máy hiện tại | Trường cùng tên được ưu tiên; chỉ tạo khi chưa tồn tại và tác vụ thực sự cần thiết lập cục bộ |

## Các trường `setting` thường gặp

Các tên dưới đây đều nằm bên trong `setting`, không viết nhầm thành trường cấp cao nhất. Tài liệu gốc yêu cầu `es6` và `enhance` phải bật/tắt đồng thời; khi gặp dự án có sẵn cố ý dùng cấu hình khác nhau, hãy đối chiếu phiên bản công cụ và quy ước build trước, không tự ý sửa theo thói quen.

| Mục đích | Tệp | Trường và kiểu giá trị |
| --- | --- | --- |
| Kiểm tra tên miền hợp lệ và TLS | private | `urlCheck: boolean` |
| Tải lại nóng sau khi lưu | private | `compileHotReLoad: boolean` |
| Gỡ lỗi Skyline | private | `skylineRenderEnable: boolean` |
| Hỗ trợ dung lượng gói khi xem trước/gỡ lỗi trên thiết bị thật | private | `bigPackageSizeSupport: boolean` |
| Chấm điểm trải nghiệm, tệp giai đoạn phát triển và kiểm tra chất lượng | private | `autoAudits`, `ignoreDevUnusedFiles`, `ignoreCodeQuality`, đều là boolean |
| API Hook và hiển thị lỗi JSON | private | `useApiHook`, `checkInvalidKey`, đều là boolean |
| ES6 và biên dịch tăng cường | common | `es6`, `enhance`, đều là boolean |
| Nén khi tải lên | common | `minified`, `minifyWXSS`, `minifyWXML`, đều là boolean |
| Tự động bổ sung style, SWC, lọc tệp khi tải lên | common | `postcss`, `swc`, `ignoreUploadUnusedFiles`, đều là boolean |
| sourcemap và bảo vệ mã nguồn | common | `uploadWithSourceMap`, `uglifyFileName`, đều là boolean; chọn theo yêu cầu gỡ lỗi/phát hành của dự án |
| Plugin biên dịch | common | `useCompilerPlugins: string[]`, ví dụ `["typescript", "less"]`; tắt bằng `false` |
| Ánh xạ build npm thủ công | common | `packNpmManually: boolean` và `packNpmRelationList: object[]`; trường sau chỉ có hiệu lực khi trường trước là true |

Ở đây common chỉ cấu hình dùng chung. Chỉ sửa các trường liên quan đến tác vụ; ví dụ khi cài đặt phụ thuộc npm thất bại, không nên giải quyết bằng cách tắt kiểm tra chất lượng.

## Đường dẫn, danh tính và thư viện cơ sở

Đây thường là các trường cấp cao nhất của cấu hình dùng chung:

| Trường | Nội dung đối chiếu |
| --- | --- |
| `appid` | Mã định danh ứng dụng; nếu private đã cấu hình, hãy đối chiếu đích thực tế sau khi ghi đè. Đây không phải AppSecret, không thể thay thế bằng AppID khác để vượt qua lỗi phân quyền |
| `compileType` | `miniprogram`, `plugin` hoặc `game`, khớp với dự án hiện tại |
| `miniprogramRoot` | Vị trí mã nguồn Mini Program tương đối với thư mục gốc dự án; khi chưa cấu hình sẽ là thư mục gốc dự án. Định vị `app.json`, các trang và component trước rồi mới sửa |
| `pluginRoot` | Thư mục mã nguồn plugin; dùng cho `compileType=plugin` |
| `cloudfunctionRoot`, `cloudbaseRoot` | Tương ứng thư mục gốc dự án Cloud Function / CloudBase; chỉ sửa đường dẫn sẽ không tự động kích hoạt môi trường hay triển khai |
| `libVersion` | Phiên bản thư viện cơ sở; tài liệu gốc ghi nhận ba bí danh `latest`, `trial`, `widelyUsed` nếu ghi trong private sẽ không có hiệu lực. Khi tái hiện sự cố, hãy ghi lại phiên bản thư viện cơ sở thực tế được phân giải |
| `packOptions` | Quy tắc đóng gói `ignore`/`include`, include được ưu tiên hơn; sau khi sửa có thể cần mở lại dự án |
| `watchOptions.ignore` | Danh sách glob không hiển thị/theo dõi; sau khi sửa cần mở lại dự án |
| `scripts.beforeCompile`, `scripts.beforePreview`, `scripts.beforeUpload` | Lệnh shell cục bộ chạy trước hành động tương ứng trong IDE; kiểm tra hành vi thực tế của script có sẵn trước rồi mới quyết định có kích hoạt hành động đó hay không |

Mỗi mục quy tắc của `packOptions.ignore/include` gồm `type` và `value`. Các giá trị `type` được tài liệu gốc liệt kê gồm `folder`, `file`, `suffix`, `prefix`, `regexp`, `glob`; quy tắc đường dẫn tính tương đối theo `miniprogramRoot`, không hiểu nhầm theo thư mục gốc kho mã nguồn. Các cấu trúc đối tượng phức tạp như ánh xạ npm, Babel hãy điền theo cấu hình hiện có và tài liệu chính thức hiện hành, không đoán cấu trúc từ tên trường.

## Công tắc gỡ lỗi không phải năng lực trực tuyến

- `urlCheck=false` chỉ thay đổi hành vi kiểm tra của công cụ phát triển, không cấu hình tên miền hợp lệ trên trang quản trị Mini Program, cũng không chứng minh được yêu cầu mạng, chứng chỉ hay TLS trên điện thoại đã đạt.
- `skylineRenderEnable=true` là công tắc gỡ lỗi, không thể thay thế cấu hình kết xuất ứng dụng/trang, kiểm tra tương thích thư viện cơ sở và xác minh trên điện thoại.
- `bigPackageSizeSupport` không thể dùng làm bằng chứng cho việc tải lên chính thức hay yêu cầu dung lượng gói của nền tảng đã được đáp ứng.
- Ghi thành công AppID, thư mục cloud, thư viện cơ sở hoặc công tắc biên dịch chỉ chứng minh cấu hình đã được chỉnh sửa. Bước tiếp theo cần phân biệt kết quả build, trình giả lập, mã QR xem trước và thiết bị thật theo [Xác minh Mini Program](../miniprogram.md).
- Không điền AppSecret, khóa riêng tư tải lên, thông tin xác thực đăng nhập vào tệp cấu hình, script, tài liệu hoặc nhật ký; khi cần danh tính, hãy xử lý thông qua trạng thái đăng nhập sẵn có của máy chủ hoặc đường dẫn tệp thông tin xác thực mà chương trình cục bộ chấp nhận, không đọc ngược lại vào hội thoại.

Quay lại [Điểm vào WeChat DevTools](index.md).
