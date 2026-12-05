# Nhận diện nền tảng và môi trường chạy

Đọc trang này khi thực hiện các tác vụ đa nền tảng, nền tảng mới, build hoặc liên quan đến thiết bị. Danh sách nền tảng dùng để tìm điểm vào, không phải danh sách trắng năng lực; khi chưa có chuyên mục riêng, vẫn hoàn thành tác vụ theo cấu hình dự án, công cụ hiện có và tài liệu chính thức.

## Tìm đúng dự án thực sự đang chạy trước

Kết hợp tệp kê khai (manifest), mã nguồn, tệp khóa (lockfile), script build và CI để đánh giá, không thể chỉ dựa vào một phần mở rộng tệp để quyết định tech stack. Với kho lưu trữ đa gói, hãy định vị dự án con mục tiêu trước; phân biệt thư mục mã nguồn, thư mục được sinh tự động và sản phẩm phát hành. Xem các lệnh hiện có và phần trợ giúp rồi mới chọn công cụ thực sự dùng được; không chỉ vì có tệp cấu hình mà khẳng định SDK, trình giả lập, tài khoản hay thiết bị đã sẵn sàng.

| Tín hiệu dự án | Định hướng và trọng tâm |
| --- | --- |
| `package.json`, điểm vào trang, cấu hình build trình duyệt | Web: xác nhận render phía client/server, điểm khởi chạy và trình duyệt mục tiêu |
| `build-profile.json5`, `oh-package.json5`, `.ets` | [HarmonyOS](harmonyos.md): xác nhận hệ điều hành chạy, SDK, module và thiết bị |
| `project.config.json`, `app.json`, WXML/WXSS, hoặc cấu hình framework đa nền tảng | [Mini Program](miniprogram.md): xác nhận nền tảng, mã nguồn và đầu ra biên dịch |
| Gradle, `AndroidManifest.xml`, Kotlin/Java | Android: xác nhận module, build variant, SDK và thiết bị/trình giả lập |
| Dự án/workspace Xcode, Swift, `Package.swift` | Nền tảng Apple: phân biệt ứng dụng và thư viện, xác nhận scheme, destination, ký số (signing) |
| `pubspec.yaml`, Dart; hoặc cấu hình React Native | Đa nền tảng: xác nhận nền tảng mục tiêu lần này và plugin gốc, không lấy việc đạt trên một nền tảng để thay cho các nền tảng khác |
| Desktop, game, nhúng hoặc tệp kê khai khác | Tra cứu tài liệu dự án và toolchain, chạy mục tiêu tối thiểu có thể kiểm chứng trước rồi mới mở rộng |

## Tránh phán đoán sai giữa các nền tảng

- Xác nhận sản phẩm bàn giao là trang web, WebView, ứng dụng gốc (native), Mini Program hay logic dùng chung đa nền tảng. Giữ nguyên hình thái hiện có; việc “tạo bản web trước” không thể thay thế cho nghiệm thu native.
- Chỉ tái sử dụng kết luận trên phần logic dùng chung; quyền hạn, điều hướng quay lại, chuyển đổi tiền cảnh/hậu cảnh, đường dẫn tệp, giới hạn mạng và plugin gốc cần được xác minh trực tiếp trên nền tảng mục tiêu. Trước khi sửa sản phẩm được sinh ra, hãy định vị mã nguồn gốc của nó trước.
- Khi kiểm chứng UI, ghi lại kích thước mục tiêu, phương thức nhập liệu và điểm vào thực tế; trên thiết bị di động, tùy theo mức độ liên quan của thay đổi để kiểm tra vùng an toàn (safe area), bàn phím, cử chỉ và quyền hệ thống. Khi không có thiết bị thật, tiếp tục kiểm chứng bằng mã nguồn, quá trình build và trình giả lập khả dụng, đồng thời liệt kê cụ thể các hành vi cần chờ kiểm chứng.
- Với nền tảng mới, hãy xác nhận phiên bản và cách khởi chạy tối thiểu trước; kiểm tra chéo bằng khai báo kiểu cục bộ, chẩn đoán trình biên dịch và tài liệu API chính thức. Khi không thể truy cập tài liệu, ghi rõ căn cứ và các điểm chưa chắc chắn, không áp dụng máy móc API của nền tảng tương tự.

## Cổng tài liệu chính thức

Đọc theo phiên bản thực tế của dự án, không mặc định nâng cấp toolchain: [Build Android](https://developer.android.com/build), [Xcode](https://developer.apple.com/documentation/xcode), [Tài liệu Flutter](https://docs.flutter.dev/), [Môi trường React Native](https://reactnative.dev/docs/set-up-your-environment). Đây là các cổng tra cứu tài liệu, không đồng nghĩa với việc đã hoàn tất chạy thử và kiểm thử trên môi trường tương ứng.
