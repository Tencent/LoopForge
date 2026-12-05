# Universal Engineering Pack — integrated candidate v0.2.0

108 tài nguyên: 32 vai trò, 24 quy tắc, 20 kỹ năng đa tệp (`promptatlas-all-20-skills-vi`), 24 SOP, 8 pipeline.
50 năng lực SkillHub mục tiêu và 7 nhóm năng lực MCP được ánh xạ trong
integration-plan.json; đây là yêu cầu năng lực, không phải package đã pin hoặc
server được cấp quyền. Bộ 108 tài nguyên đã có seed dùng chung tại `migrations/seed/003_universal_engineering_v1.sql`.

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

## Chạy smoke bằng model thật trong môi trường riêng

Không import ID canonical vào database production dù thuộc project riêng: ID của
tài nguyên là duy nhất toàn hệ thống, và archive project không giải phóng ID.
Dùng Platform/MySQL staging riêng, chỉ lắng nghe loopback, project test không có
repository, sandbox riêng và Runner đã xác minh quyền/model. Native Linux
(bwrap) bind filesystem host ở chế độ chỉ đọc, nên **không phải** ranh giới bảo mật
cho đọc dữ liệu. Không dùng native cho smoke Role có model thật. Dùng Docker không privileged,
image/CLI đã được duyệt và host staging dùng một lần; CLI test, Platform và
Runner phải ở cùng host để canary bên ngoài workspace có ý nghĩa (điều kiện
setup do người vận hành xác minh, không phải host attestation tự động). Preflight
Engine chạy script trước import catalog và trước từng model node: yêu cầu
container, host canary không nhìn thấy, không có Docker socket, CapEff bằng 0
và NoNewPrivs bằng 1. Kiểm tra snapshot Docker, máy chạy và marker của từng
run; đây là smoke gate, không phải chứng nhận OS sandbox hoặc egress. Dừng khi agent truy cập ngoài fixture; không
coi prompt cấm thao tác Git là sandbox. Không dùng credential thực trong dữ liệu
mẫu hoặc lưu token vào trace.

Bài smoke Role opt-in dùng `e2e/api/46-uec-role-model.test.mjs`. Đặt rõ
`AGENTFLOW_E2E_BASE`, project `e2e-auto`, token qua biến môi trường hoặc file
riêng, `AGENTFLOW_E2E_UEC_DRAFT=1`, `AGENTFLOW_E2E_UEC_ROLE_MODEL=1`,
`AGENTFLOW_E2E_MODEL=1`, `AGENTFLOW_E2E_EXECUTOR`,
`AGENTFLOW_E2E_MODEL_ID` (model cụ thể đã xác minh) và
`AGENTFLOW_E2E_MODEL_SANDBOX` (ID sandbox Docker riêng project, không privileged),
và `AGENTFLOW_E2E_UEC_RUNNER_ID` (Runner e2e-local online được chỉ định
trong project preferences; không dùng auto/platform/cloud pool). Chọn một Role bằng
`AGENTFLOW_E2E_UEC_ROLE_ONLY` trước khi chạy cả pack, tránh lãng phí quota.
OpenCode workflow hiện dùng adapter BYOK `agentflow/<model>`; không giả định
ID free-tier native `opencode/<model>-free` tương thích hoặc miễn phí qua adapter.
Chỉ thử model được gateway/credential và Runner xác minh.
Chạy:

```bash
node --test --test-concurrency=1 e2e/api/46-uec-role-model.test.mjs
```

Bài smoke không được chạy đồng thời với importer canonical-ID khác. Không lấy
model mặc định hoặc executor mặc định; model pin trong metadata runtime chứng
minh cấu hình yêu cầu, không phải chứng thực model thực bởi nhà cung cấp. Không
tự phê duyệt human gate hoặc retry khi auth/rate limit lỗi.
Grok ACP Chat/Workspace không phải executor cho workflow thông thường. Một
provider gọi thành công, một artifact hợp lệ hoặc một smoke PASS không thay thế
ma trận baseline/guided, review độc lập, SkillHub/MCP approvals và certification.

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
6f2395c0f9832980b07148c6bde0b34bb10de225. Kiểm tra toàn vẹn đối chiếu
mã blob nội bộ với nội dung hiện tại. Các ca cũ còn văn bản tiếng Anh và
chưa được nghiệm thu lại. Không tái sử dụng kết quả cũ để chứng nhận.
Cổng lặp nghiêm ngặt từ PR #27 đã được tích hợp; CLI yêu cầu tối thiểu
1.872 bản ghi, không tự chứng nhận hành vi hoặc danh tính người thẩm định.
Xem skillhub/manual-screening-2026-11-26.json,
reviews/upstream-skill-audit-2026-11-26.json và các ledger hiện hữu.
Không tự nhận review độc lập hoặc nâng trạng thái release dựa trên test fixture.

## Bộ 20 kỹ năng đa tệp thay thế (promptatlas-all-20-skills-vi)

18 kỹ năng lõi 1 tệp trước đây đã được thay bằng bộ 20 kỹ năng đa tệp tiếng Việt (350 tệp gồm `SKILL.md`, `references/`, `hooks/`, `scripts/`, `templates/`): `academic-paper-vi`, `browser-agent-safety-vi`, `copywriting-growth-vi`, `data-evidence-analyst-vi`, `dev-expert-loop-vi`, `dev-god-vi`, `docker-devops-vi`, `excel-xlsx-pro-vi`, `find-skills-vi`, `frontend-design`, `humanizer-vi`, `multimodal-creative-director-vi`, `multi-search-verify-vi`, `pdf-extract-vi`, `pm-master-vi`, `ppt-architect-vi`, `ui-ux-pro-max-vi`, `ui-visual-audit`, `vibe-coding-workflow`, `webgl-motion-graphics`, và đã được gắn đồng bộ vào toàn bộ 32 Role trong `role-pack.json`.

## Đợt nâng chất lượng hợp đồng — 2026-12-03

32 Role có quy trình chuyên môn và tiêu chí quyết định riêng; 24 SOP có kiểm
soát chuyên môn và bằng chứng nghiệm thu; 8 pipeline có mục tiêu, đầu vào,
chiến lược điều phối và cổng kết thúc riêng. Xem ba hồ sơ nghiên cứu
`reviews/professional-{role,sop,pipeline}-research.vi-VN.md` để truy vết các
nguồn chính thức và điều kiện áp dụng. 128 ca hành vi của 64 asset được viết
lại theo contract mới, vẫn pending, chưa là kết quả thử model. Không thay
topology, quyền hoặc ID. Không dùng kết quả smoke của một bản prompt cũ
để nghiệm thu bản mới.

Giữ 18 core skills làm lớp bảo vệ; dùng specialist skills từ SkillHub.
Xem `skillhub/catalog-sourcing.vi-VN.md` và
`skillhub/candidate-source-lock.json`: ba ứng viên nguyên bản đã tải lại
và Việt hóa cách ly theo license, giữ mã mẫu và script nguyên bản, chưa
cài đặt/bind/seed. Metadata signing key và các lỗi trong ví dụ cần xử lý.
Không coi bản dịch là package do publisher ký, không tự động cài latest.

### Nguồn skill người dùng (draft)

Xem [quy trình intake và Việt hóa](skillhub/user-bundle-intake.vi-VN.md), source lock và proposal binding trong `skillhub/`. Không chứa ZIP nguồn/private overlay trong Git hoặc thay đổi default seed.
