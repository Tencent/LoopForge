# Hồ sơ nghiên cứu hợp đồng Pipeline chuyên môn (2026-12-03)

## Mục tiêu và giới hạn

8 pipeline có lộ trình chuyên môn riêng: điều kiện bắt đầu, các chặng SOP đã
khai báo, bằng chứng chuyển giao và tiêu chí người thẩm định quyết định. Đây là
hợp đồng điều phối của candidate draft, không phải chứng nhận kỹ thuật, cấu
hình công cụ mới hay bảo đảm rằng các kiểm soát đã được thực thi.

## Nguồn sơ cấp tham khảo và áp dụng

Đã đọc trang chính thức dưới đây vào 2026-12-03. Nội dung được diễn giải theo
bối cảnh LoopForge, không sao chép nguyên văn hay đưa package bên ngoài vào repo.

| Nguồn, phiên bản/tài liệu | Nguyên tắc áp dụng cho pipeline |
| --- | --- |
| [NIST SP 800-218, SSDF v1.1 (Final, 2022)](https://csrc.nist.gov/pubs/sp/800/218/final) | Gắn bảo mật vào các chặng SDLC, không chỉ cuối quy trình; theo dõi khắc phục, retest và nguyên nhân gốc. Áp dụng feature, bug, security, greenfield và modernization. |
| [NIST AI RMF 1.0, AI RMF Core](https://airc.nist.gov/airmf-resources/airmf/5-sec-core/) | Đánh giá rủi ro theo ngữ cảnh, đo chất lượng và xác định điều kiện tiếp tục; áp dụng pipeline AI với eval định trước, giới hạn quyền, audit, negative tests và rủi ro dư. Không giả định các chức năng RMF là các bước tuyến tính bắt buộc. |
| [OWASP ASVS 5.0.0, Overview](https://asvs.owasp.org/) | Kiểm chứng kiểm soát bảo mật ứng dụng bằng yêu cầu/test có định danh; áp dụng security audit trước và sau remediation, quyền truy cập và regression trên đúng candidate. Không hàm ý đã đạt ASVS level. |
| [DORA, Working in small batches](https://dora.dev/capabilities/working-in-small-batches/) | Chia thành lát cắt có thể kiểm chứng, giảm phạm vi thay đổi và rút ngắn phản hồi; áp dụng feature, greenfield, bug và modernization. |
| [DORA, Test automation](https://dora.dev/capabilities/test-automation/) | Nhận phản hồi kiểm thử trong suốt delivery, không chờ cuối quy trình; các SOP triển khai cần test sớm, chặng QA cuối xác minh lại candidate và hồi quy. |
| [DORA, Database change management](https://dora.dev/capabilities/database-change-management/) | Migration script được version hóa cùng code, lưu bằng chứng phiên bản/môi trường áp dụng, quản lý compatibility và downtime. Áp dụng modernization; fresh/upgrade/idempotency và phục hồi là tiêu chí cụ thể của SOP nội bộ. |
| [Google SRE Workbook, Incident Response](https://sre.google/workbook/incident-response/) | Xác định người chịu trách nhiệm, điều phối, giảm tác động, ghi timeline và xác minh phục hồi; áp dụng operations trước khi sửa CI/CD, không coi việc mở incident là đã khôi phục. |
| [Google SRE Workbook, Canarying Releases](https://sre.google/workbook/canarying-releases/) | Chọn metrics phản ánh tác động tới người dùng và ngưỡng đánh giá thích hợp; áp dụng health/readiness, rollback rehearsal trong operations và greenfield. Không tự chạy rollout production. |
| [GitHub Docs, About protected branches](https://docs.github.com/en/repositories/configuring-branches-and-merges-in-your-repository/managing-protected-branches/about-protected-branches) | Required checks và review phải áp dụng cho phiên bản dự định merge; không bypass branch protection hoặc xem chấp thuận bản cũ là duyệt bản mới. |
| [SLSA v1.2, Build: Verifying artifacts](https://slsa.dev/spec/v1.2/verifying-artifacts) | Đối chiếu digest, provenance, nguồn tin cậy và thông số mong đợi trong phạm vi bằng chứng hiện có; áp dụng certification và release readiness. Digest artifact trong engine không phải SLSA attestation, không khẳng định đạt SLSA Build Level. |

## Đối chiếu topology hiện hữu

| Pipeline | Lộ trình và tín hiệu quyết định chuyên môn |
| --- | --- |
| `greenfield` | Discovery → requirements → planning → fullstack → testing → release readiness; có dữ liệu kiểm chứng nhu cầu, acceptance, candidate end-to-end, build/test và health/rollback staging. |
| `feature` | Requirements → planning → fullstack → review → testing; truy xuất acceptance ID tới diff, contract và test; không mở rộng ngoài scope feature. |
| `bug` | Bug fix → review → testing; RED đúng lỗi, nguyên nhân gốc được kiểm chứng, GREEN và regression. |
| `security` | Audit → backend delivery → audit lại; đối chiếu finding ID trước/sau, severity, negative permission tests và retest độc lập. |
| `modernization` | Legacy modernization → database migration → testing; baseline và compatibility, version migration, invariants, fresh/upgrade/idempotency và rollback/restore. |
| `ai` | Requirements → AI agent development → security audit → testing; pin candidate cuối, truy xuất phạm vi thay đổi sau stage-2, chạy lại eval/tích hợp bị ảnh hưởng và security regression trên đúng bản bàn giao. |
| `operations` | Incident response → CI/CD → release readiness; timeline và phục hồi có metric, gate CI dương/âm, release candidate có provenance và rehearsal. |
| `certification` | Catalog certification → testing; trace thật, rubric, hash, nguồn và pin; không thay thế model/human evidence bằng fixture, không tự chứng nhận hay seed. |

Các pipeline chỉ nhận artifact đã khai báo từ ancestor thành công, qua
manifest gắn node/attempt/tên/SHA-256; phải phân biệt báo cáo cùng tên do các
node khác nhau sinh. SHA-256 của artifact chứng minh toàn vẹn nội dung truyền
giao; SHA commit/build hoặc identity phiên bản mô hình/config cần đối chiếu
trong báo cáo, không được suy diễn từ hash artifact. Không dựa vào file tồn
dư trong workspace hoặc dùng kết quả cũ để duyệt candidate đã thay đổi. Riêng
pipeline AI, remediation ở stage-3 có thể đổi code/prompt/config/model sau
eval stage-2. Stage-4 phải pin candidate cuối, truy xuất phạm vi thay đổi tới
ca eval/tích hợp chịu ảnh hưởng và chạy lại chúng (kèm security retest, regression)
trên đúng candidate; report stage-2 của phiên bản trước chỉ là lịch sử, không
phải bằng chứng nghiệm thu candidate cuối. Nếu
không có đủ bằng chứng, gate người có quyền phải từ chối thay vì giả định đạt.

Luồng vẫn chỉ có success edge; mỗi SOP node giữ `maxAttempts=1`. Chặng lỗi
không đi tiếp; người duyệt cuối có thể từ chối để quay về `stage-1` với
`maxReworks=2` theo cấu hình cũ, không thêm edge/retry/automation. Không mở
rộng quyền, thay đổi binding hoặc merge/deploy/publish tự động. Pipeline
`greenfield` và `operations` chỉ nghiệm thu readiness; production cần quyền
riêng. Không còn High/Critical hay gate bắt buộc thiếu mới đủ điều kiện duyệt;
ghi các rủi ro không blocking và follow-up trong báo cáo hiện có.

## Bằng chứng thay đổi và giới hạn nghiệm thu

- RED trước sửa: test mục `8 pipeline` lỗi đúng lý do
  `lf-pipeline-ai: missing actionable Mục tiêu:`.
- GREEN sau sửa: `node --test --test-name-pattern='8 pipeline' catalog/universal-engineering-v1/tests/professional-contracts.test.mjs` — PASS 1/1.
- Validator: `node catalog/universal-engineering-v1/tests/validate.mjs` —
  PASS 15/15, gồm invalid rejection, missing output/input, premature
  certification và unapproved MCP binding.
- Localization: `node --test catalog/universal-engineering-v1/tests/vi-localization.test.mjs` — PASS 2/2.
- Đối chiếu JSON với HEAD: 8/8 chỉ thay `description` và
  `nodes[accept].taskPrompt`; toàn bộ ID, version, revision, trạng thái draft,
  sandbox profile, SOP routing, artifact inputs/outputs, edge topology và
  approval/rework giữ nguyên. `git diff --check` cho 8 pipeline không lỗi.

Các kiểm tra này xác nhận nội dung và cấu trúc, không xác nhận behavior model
thật, chất lượng dữ liệu thực, tính độc lập reviewer hay quyền trên production.
Hợp đồng mô tả và prompt phê duyệt là hướng dẫn con người; không thêm cơ chế
enforcement, không đổi engine/runner. Các kiểm tra matrix, full test/CI và
review tích hợp do task tổng thể thực hiện. Giữ các rủi ro hiện hữu trong
delivery-readiness.vi-VN.md; không nâng trạng thái release/CERTIFIED từ kiểm
tra này. Cần behavioral protocol, evidence khớp phiên bản nguồn và phê duyệt
độc lập trước chứng nhận.
