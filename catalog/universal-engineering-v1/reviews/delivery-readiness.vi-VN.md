# Universal Engineering Catalog — ranh giới nghiệm thu

Catalog v0.2.0 hiện là candidate, **không phải release đã Certified**. Mọi
asset thuộc 32 Role, 24 SOP và 8 pipeline tiếp tục ở trạng thái draft; không
được thêm vào SQL seed khi chưa có quyết định certification độc lập.

## Dependency và quality gates

1. Xác minh source candidate, định danh và snapshot của từng asset; chạy
   validator và matrix-integrity.
2. Kiểm tra hợp đồng Role bằng API và kho dữ liệu test; resolve đúng rules,
   skills và quyền, không bỏ qua binding thiếu.
3. Rà soát SkillHub theo provenance, phiên bản, file hashes, license, quyền
   và behavior. Không sử dụng package chỉ vì có kết quả tìm kiếm hoặc signature.
4. Xác minh server/tool MCP, scope, auth, input/output và negative tests trước
   khi duyệt binding. Không gắn server chưa được duyệt vào Role.
5. Kiểm thử SOP và pipeline trên engine: required/optional outputs, SHA-256,
   path, media type, attempt, rework, lỗi và approval. Native shell fixture
   chỉ chứng minh luồng điều phối, không chứng minh hành vi model.
6. Chạy kiểm thử model thật theo behavioral-protocol, thẩm định độc lập và
   phê duyệt con người theo acceptance.md. Gate không tự cấp Certified;
   snapshot runtime phải được đối chiếu với nguồn và dependency đã duyệt.
7. Chỉ sau khi đủ bằng chứng mới thiết kế migration/seed SQL idempotent,
   kiểm tra collision/customization, fresh install và upgrade. Không seed
   từ application startup. Rerun CI, build từ main và staging/live smoke.

## Risk register

| Severity | Rủi ro / tác động | Kiểm soát hiện tại | Điều kiện đóng |
| --- | --- | --- | --- |
| High | Thiếu behavioral traces và phê duyệt độc lập; không thể chứng minh 64/64 assets | Draft-only, strict gate, không tự chứng nhận | Thu đủ 1.872 records theo ma trận 156 tài nguyên, đánh giá provenance, rubric và human signoff |
| High | 50 mục tiêu SkillHub chưa có package được duyệt; bất thường chronology/provenance trong hồ sơ signed archive | Quarantine, không gắn/cài external package | Xác minh version, license, timeline, file content và execution trong môi trường cách ly, review |
| High | 7 nhóm năng lực MCP chưa được phê duyệt; auth/schema/tool permissions chưa có live evidence | Không cấp binding hoặc bật platform MCP trong Role dự thảo | Server/tool allowlist, least privilege, xác thực và live positive/negative tests |
| High | Seed/migration từ candidate có thể ghi đè tài nguyên người dùng hoặc tạo dependency thiếu | Test SQL cấm ID pending, không tạo seed UEC | 64 asset Certified; SQL được review và test fresh + upgrade/collision |
| High | Native sandbox trên Linux có host root read-only; workspace nằm dưới checkout có thể đọc Git ancestor. Model thực tế đã thử lệnh Git ngoài fixture, dù prompt cấm | Dừng run khi phát hiện, không phê duyệt hoặc chạy thêm trên host chứa dữ liệu thực; không coi filesystem read-only là bảo mật đọc | Dùng disposable host/VM hoặc Docker đã kiểm chứng giới hạn filesystem, đặt workspace ngoài checkout; negative tests truy cập file ngoài fixture |
| High | Model/provider chỉ resolve không chứng minh thực thi; Grok ACP không phải workflow executor, OpenCode adapter BYOK không chứng minh native free-tier | Pin executor/model cụ thể, không fallback mặc định; dừng khi auth/rate-limit/timeout hoặc provider không được hỗ trợ | Kiểm thử đúng capability/credential/model trên Runner thật và thu terminal evidence |
| High | Native local executor hiện có thể trả output dù process lỗi; status semantics cần đánh giá riêng với gate verification | Completion telemetry yêu cầu terminal frame và clean exit, không chứng nhận từ output hoặc status đơn lẻ; không đổi semantics cũ trong bản sửa telemetry | Audit local executor failure/recovery contract bằng regression tests, không làm suy yếu CodeBuddy/CLI tương thích |
| Medium | Evidence gate kiểm tính nhất quán pin nhưng không tự chứng minh danh tính reviewer hoặc tính thật của trace | Hash/record/identity metadata gate, human provenance review | Đối chiếu snapshot, review identity và trace thật |
| Medium | Legacy skills không có toàn bộ hash manifest; không có bằng chứng package integrity | Duy trì tương thích legacy, reject file pinned hỏng | Migrate/verify snapshot đã pin trước khi sở hữu trạng thái Certified |
| Medium | UI designer chưa có editor riêng cho SOP artifact inputs hoặc certification record | Export/API staging, status draft rõ, browser tests | UI/API certification record thật và live tests |
| Medium | Reattach child run dựa vào ID đã lưu; kiểm tra ownership bổ sung có thể tăng defense-in-depth | Không có thay đổi quyền hay nguồn ID trong bản sửa contract | Audit boundary trước khi mở thêm đường tạo/reattach child run |

Nguồn bằng chứng: running engine/API tests, source matrix và checklist trong
thư mục reviews. Không ghi real credentials, raw traces chưa redact hoặc dữ liệu
production vào GitHub. Structural, fixture, contract và import tests được báo cáo
riêng với model-backed, live MCP/SkillHub và independent human approval.
