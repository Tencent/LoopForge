# Nhập module

Khi thêm lời gọi mới, trước tiên hãy kiểm tra phần export và khai báo Kit của SDK mục tiêu. Ưu tiên `@kit.*` khi SDK mục tiêu hỗ trợ và dự án sử dụng Kit; các import `@ohos.*` hiện có không phải đều mất hiệu lực toàn bộ, không ép buộc đổi hàng loạt đường dẫn gói chỉ vì sửa một component.

| Tính năng | Kit thường dùng / Gợi ý ký hiệu |
|---|---|
| Ngữ cảnh UI, node, đường cong | `@kit.ArkUI`: UIContext, BuilderNode, FrameNode, NodeController, ComponentContent, curves, LengthMetrics |
| Ability, Want, Context | `@kit.AbilityKit`: UIAbility, Want, common |
| Ngoại lệ hệ thống | `@kit.BasicServicesKit`: BusinessError |
| Hình ảnh | `@kit.ImageKit`: image |
| Tệp tin | `@kit.CoreFileKit`: fileIo |
| Nhật ký | `@kit.PerformanceAnalysisKit`: hilog |
| Âm thanh / Đa phương tiện | Phân biệt audio của `@kit.AudioKit` với media của `@kit.MediaKit` |

Bảng chỉ đóng vai trò gợi ý định vị, không đảm bảo mọi phiên bản đều export cùng một ký hiệu. Import theo nhu cầu, tránh sao chép toàn bộ bảng vào tệp.

- Các component khai báo như Column, Text, Button cùng các kiểu component toàn cục của SDK mục tiêu thường không cần import. Hãy kiểm tra khai báo hiện tại để biết NavPathStack, Resource, AttributeModifier thuộc về đâu, đừng nhồi nhét tất cả tên vào `@kit.ArkUI`.
- Enum `Curve` khác với namespace `curves`; các factory đường cong như `curves.cubicBezierCurve` cần import namespace.
- Namespace `promptAction` khác với kiểu thực thể `PromptAction`, không thể chỉ đổi chữ hoa/thường rồi coi là thay thế tương đương. Với các thao tác trên component, có thể lấy thực thể từ `UIContext.getPromptAction()`.
- Tương tự, cần phân biệt namespace `mediaquery` và kiểu `MediaQuery`, chọn phần export theo ngữ nghĩa lời gọi.
- Khi kiểu có tồn tại nhưng không thể import, trước tiên hãy kiểm tra khai báo toàn cục, Kit chính xác và phiên bản, không đoán đường dẫn.

[UIContext](02-uicontext.md) · [Cú pháp](00-arkts-syntax.md)
