# Universal Engineering Pack — integrated candidate v0.2.0

106 tài nguyên dự thảo: 32 vai trò, 24 quy tắc, 18 kỹ năng lõi, 24 SOP, 8 pipeline.
50 năng lực SkillHub mục tiêu và 7 nhóm năng lực MCP được ánh xạ trong
integration-plan.json; đây là yêu cầu năng lực, không phải package đã pin hoặc
server được cấp quyền. Trạng thái toàn bộ catalog: draft, chưa certified.

## Thử nghiệm staging

1. Chạy validator từ repository root:
   node catalog/universal-engineering-v1/tests/validate.mjs
2. Export bundle vào thư mục mới bằng:
   python3 catalog/universal-engineering-v1/export.py /tmp/lf-sdlc-bundle --project-id STAGING_PROJECT_ID --sandbox-id STAGING_SANDBOX_ID
   Thay ID bằng ID đã xác minh. Bundle chứa capability-pack.zip, role-pack.json,
   24 SOP, 8 pipeline, integration-plan.json và install-plan.json (thứ tự và SHA256).
3. Kiểm tra checksum, project, sandbox, quyền và tất cả ID xung đột trước khi ghi.
   Import capability pack bằng preflight/import, sau đó role pack. Role để trống
   executor/model, cần cấu hình executor hợp lệ tại instance để chạy Agent thật.
4. Dùng API PUT /api/workflows để tạo SOP trước pipeline. Payload mới có revision=0.
   Không ghi đè ID có sẵn. API là upsert, không atomic; chỉ dùng staging riêng
   với một writer. Kiểm tra kết quả từng bước, không publish/share/run tự động.
5. SOP con nhận artifact được khai báo trong sopArtifactInputs từ các ancestor
   đã thành công trong cùng project và cùng người chịu trách nhiệm. Engine kiểm
   tra attempt, tên, đường dẫn, media type, kích thước và SHA256 của nội dung
   lưu trữ; chỉ văn bản UTF-8 (tối đa 1 MiB/file, 2 MiB tổng, 64 tham chiếu).
   Đọc manifest artifact trong prompt, không dựa vào file còn lại của workspace.
   Hợp đồng cần Engine v0.2 candidate này và runtime prefix từ starter templates.
6. Chạy reviews/acceptance.md và behavioral-protocol.vi-VN.md; không coi
   structural validation, API import hoặc fixture shell là chứng nhận LLM.

## Evidence và giới hạn

API import test dùng HTTP handlers và test store thật, không cần credential
production. Native topology test chạy cả 8 pipeline với shell thay cho Agent
và approval do test harness thực hiện. Test này chứng minh orchestration và
artifact handoff, không chứng minh chất lượng Agent, approval của con người,
hay quyền trên production. UI editor chưa có giao diện chuyên dụng để chỉnh
sopArtifactInputs; dùng payload API. Chưa thay đổi SQL seed, chưa auto deploy.

## SkillHub-first và MCP

Theo skillhub/skillhub-first.vi-VN.md và reviews/release-gate-status.json:
chỉ cài package sau khi xác minh namespace/slug/version/license/hash, đọc toàn
bộ file, đánh giá provenance, kiểm hành vi staging và review độc lập.
Không cài latest ngầm, không thay thế core skills bằng package chưa duyệt.
MCP binding cần server/tool allowlist, quyền tối thiểu và negative tests;
integration-plan.json không cấp quyền hoặc bật kết nối.
Hiện chưa có SkillHub pin/install/certification hay MCP binding được duyệt.

## Hồ sơ trước đây

reviews/2026-11-24-wave2-6-evidence.json là hồ sơ lịch sử
(154 tài nguyên/mục tiêu, 308 ca đặc tả). reviews/resource-matrix.json hiện
được cập nhật lên 156 tài nguyên/mục tiêu và 312 ca, gắn commit nguồn
cc2b3423058f46dd41ed146419d6adfa09afed67. Kiểm tra toàn vẹn đối chiếu
mã blob nội bộ với nội dung hiện tại. Các ca cũ còn văn bản tiếng Anh và
chưa được nghiệm thu lại. Không tái sử dụng kết quả cũ để chứng nhận.
Cổng lặp nghiêm ngặt từ PR #27 đã được tích hợp; CLI yêu cầu tối thiểu
1.872 bản ghi, không tự chứng nhận hành vi hoặc danh tính người thẩm định.
Xem skillhub/manual-screening-2026-11-26.json,
reviews/upstream-skill-audit-2026-11-26.json và các ledger hiện hữu.
Không tự nhận review độc lập hoặc nâng trạng thái release dựa trên test fixture.

## Phương pháp kỹ thuật bổ sung

Hai kỹ năng lõi lf-tdd và lf-systematic-debugging chuyển soạn từ Superpowers MIT,
gắn gọn và tự chứa nội dung bổ trợ về chất lượng kiểm thử, lần ngược nguyên nhân,
bảo vệ nhiều lớp và chờ theo điều kiện. Gắn đúng vai trò triển khai/QA/vận hành,
không gắn cho toàn bộ vai trò. Đây là bản dự thảo chuyển soạn, không phải bản dịch
nguyên văn đầy đủ của gói nguồn; không kèm tập lệnh nguồn. Xem hồ sơ nguồn tại
reviews/user-bundle-reuse-20261201.json. Ma trận có 156 tài nguyên/mục tiêu,
312 ca thử đặc tả; chưa có nghiệm thu hành vi độc lập.
