# Phát triển và xác minh Mini Program

Đọc trang này cho các tác vụ Mini Program. Trước tiên phân biệt nền tảng đích như WeChat, Alipay; quy trình công cụ dưới đây dành cho WeChat, các nền tảng khác điều chỉnh theo công cụ chính thức của nền tảng đó, không thể áp dụng trực tiếp API `wx.*`.

## Quy trình Công cụ nhà phát triển WeChat tích hợp sẵn

Khi cần tạo/nhập dự án WeChat, biên dịch, tải lên bản xem trước, tự động hóa trình mô phỏng, lấy log và ảnh chụp màn hình hoặc phát triển đám mây (Cloud Development), hãy đọc [Cổng công cụ WeChat](wechat-devtools/index.md), sau đó chỉ đọc chuyên đề tương ứng. Mô-đun này được tích hợp dựa trên `wechatide-skill 0.3.11` do người dùng cung cấp, bao gồm bảng đăng ký công cụ và điều kiện tiên quyết khi sử dụng, không yêu cầu cài đặt thêm Skill gốc. Cả Mini Program và Mini Game đều có thể truy cập, nhưng phạm vi áp dụng của trang, canvas và công cụ build phải đối chiếu theo tham số tương ứng.

Bộ giao diện mới này yêu cầu Công cụ nhà phát triển phiên bản Electron; mốc cơ sở kiểm tra cài đặt của gói nguồn lần này là **2.02.2607152**, cao hơn **Nightly 2.02.2607032** trong hướng dẫn cũ. Chi tiết về lựa chọn tải xuống cài đặt và mối quan hệ phiên bản xem tại [Môi trường và phiên bản](wechat-devtools/environment.md); không thể chỉ dựa vào số phiên bản hoặc việc đã cài đặt GUI để khẳng định bộ giao diện mới khả dụng. Việc sửa mã nguồn thông thường, chỉnh sửa cấu hình và quy trình `miniprogram-ci` hiện có không bị cấm do thiếu bộ giao diện mới này; tiếp tục thực hiện các phần có thể xác minh độc lập.

## Xác định mã nguồn và cấu hình đích

- Với dự án WeChat thuần (native), kiểm tra `project.config.json`, `miniprogramRoot`, `app.json`, trang/thành phần và WXML/WXSS. Với các framework như Taro, uni-app, trước tiên đọc phần phụ thuộc, script build và cấu hình framework, sửa mã nguồn rồi biên dịch ra thư mục đích WeChat, không sửa trực tiếp sản phẩm đầu ra vốn sẽ bị ghi đè.
- Xác nhận AppID, thư viện cơ sở, chế độ kết xuất, gói con, trang khởi động và tham số; cấu hình riêng tư cục bộ có thể ghi đè cấu hình dùng chung, cần phán đoán theo giá trị thực tế có hiệu lực. AppID là mã định danh ứng dụng, không tương đương với AppSecret, khóa riêng tư tải lên hay trạng thái đăng nhập; không sao chép danh tính của dự án khác để xóa lỗi.
- Đối chiếu API, thành phần và quyền riêng tư theo phiên bản thư viện cơ sở và framework. Kiểm tra vòng đời trang/thành phần, cập nhật trạng thái bất đồng bộ và dọn dẹp khi gỡ bỏ, ràng buộc sự kiện, điều hướng quay lại và nhấn lặp lại. Việc chạy đạt trên phía WeChat không tự động suy ra đạt trên H5 hoặc các nền tảng Mini Program khác.

## Gỡ lỗi và kiểm thử tích hợp

Ưu tiên tái sử dụng Công cụ nhà phát triển WeChat khả dụng cùng CLI/MCP của nó; trước tiên xác nhận trạng thái cài đặt, trạng thái đăng nhập, năng lực công cụ và đường dẫn dự án. Khi không có công cụ tương ứng, hãy hoàn tất kiểm tra mã nguồn, kiểu dữ liệu và build, không bịa đặt kết quả trình mô phỏng.

Khi sử dụng giao diện `wechatide` phiên bản mới, tuân thủ quy tắc kiểm tra trạng thái và tác vụ bất đồng bộ tại cổng tích hợp sẵn; `cli`/`cli.bat` cũ hoặc `miniprogram-ci` không giả danh cùng một tập lệnh. Chuỗi xem trước cũ vốn đã khả dụng vẫn sử dụng theo đúng năng lực của chính nó.

Khi kiểm thử tích hợp API, đối chiếu riêng từng phần gồm tham số yêu cầu, phiên định danh, tên miền hợp lệ/điều kiện mạng, môi trường backend và trạng thái trả về. Thành công sau khi tắt kiểm tra tên miền trên Công cụ nhà phát triển không chứng minh dùng được trên điện thoại; dữ liệu giả lập và kết quả từ backend thật phải ghi rõ riêng biệt. Bao phủ các trạng thái liên quan đến tác vụ như chưa đăng nhập, thử lại khi thất bại và dữ liệu trống, không chỉ nhìn phần hiển thị trang.

## Xem trước và bàn giao

`miniprogram-ci` có thể thực thi các tác vụ liên quan đến biên dịch như xem trước, tải lên và build npm; trước khi sử dụng cần kiểm tra các điều kiện tiên quyết thực tế như dự án, AppID, tệp khóa riêng tư tải lên và cấu hình IP trên trang quản trị; tham số gọi lệnh tra cứu theo phiên bản trên máy và tài liệu chính thức, ưu tiên kế thừa thiết lập dự án và quy tắc bỏ qua khi đóng gói. Khóa riêng tư chỉ truyền cho chương trình cục bộ thông qua đường dẫn tệp, không đọc nội dung vào hội thoại.

| Hành động đã hoàn tất | Kết luận được phép rút ra |
| --- | --- |
| Build framework / kiểm tra tĩnh | Kiểm tra tương ứng đạt, chưa xác minh chạy trên WeChat |
| Khởi chạy và thao tác trên Công cụ nhà phát triển | Luồng đã kiểm thử trong trình mô phỏng đạt, ghi rõ thư viện cơ sở và trang |
| Tạo thành công mã QR xem trước | Có thể quét mã để xem trước, không đồng nghĩa điện thoại đã chạy hoặc tương tác đạt |
| Quét mã trên điện thoại vào trang đích và thao tác | Ghi lại thiết bị/môi trường WeChat và luồng xác minh thực tế |
| Tải lên phiên bản phát triển | Tải lên thành công; không đồng nghĩa đã hoàn tất thiết lập bản trải nghiệm, xét duyệt hoặc phát hành chính thức |

Khi người dùng yêu cầu xác minh trên điện thoại và có đủ công cụ, tiếp tục đi tới trang đích và thực hiện tương tác; khi cần người dùng quét mã, cung cấp tệp mã QR, tham số điểm vào và các bước nghiệm thu ngắn gọn, giữ nguyên trung thực các phần chưa thực hiện. Một lần xem trước thành công không thể thay thế cho xác minh API thật và xác minh lúc chạy (runtime).

Cổng thông tin chính thức: [Cấu hình dự án](https://developers.weixin.qq.com/miniprogram/dev/devtools/projectconfig.html), [Tài liệu CI](https://developers.weixin.qq.com/miniprogram/dev/devtools/ci.html), [Kho CI chính thức của WeChat](https://github.com/wechat-miniprogram/miniprogram-ci-dist), [Dự án mẫu chính thức](https://github.com/wechat-miniprogram/miniprogram-demo). Khi không thể truy cập tài liệu, có thể tra cứu kho chính thức và trợ giúp của công cụ cục bộ, không được coi nội dung chưa đọc là đã xác minh.
