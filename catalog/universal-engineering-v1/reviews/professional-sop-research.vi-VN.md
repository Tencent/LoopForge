# Đối chiếu chuyên môn: 24 SOP dự thảo Universal Engineering v1

Ngày đối chiếu: 2026-12-03. Phạm vi: chỉ nội dung `description` và `taskPrompt` của các node approval trong `sops/*.json`. Mục tiêu là quy định cách kiểm chứng ở lần chạy sau, không phải bằng chứng SOP đã được chạy/chứng nhận.

## Nguồn chính thống và phạm vi vận dụng

Các nguồn sau do cơ quan duy trì tiêu chuẩn hoặc nhóm kỹ thuật gốc công bố, được đối chiếu qua tra cứu web. Các requirement/gate mới là diễn giải theo ngữ cảnh LoopForge, không chép nguyên văn, không tuyên bố tuân thủ toàn bộ tiêu chuẩn. Khi áp dụng một tiêu chuẩn tại runtime phải chốt phiên bản và tiêu chí theo phạm vi thực tế; các hướng dẫn nhà cung cấp không bắt buộc chọn tool/nền tảng của nhà cung cấp đó.

| Mã | Nguồn | Ý nghĩa vận dụng |
|---|---|---|
| N1 | NIST SP 800-218, SSDF v1.1 (Final), https://csrc.nist.gov/pubs/sp/800/218/final | Tích hợp security và kiểm chứng vào SDLC, quản lý rủi ro và sửa nguyên nhân gốc. |
| N2 | NIST SP 800-218A (Final), https://csrc.nist.gov/pubs/sp/800/218/a/final | Tham khảo các thực hành SDLC riêng cho AI; áp dụng có chọn lọc ở lớp tích hợp, không tuyên bố huấn luyện mô hình an toàn. |
| N3 | NIST SP 800-61 Rev. 3 (Final), https://csrc.nist.gov/pubs/sp/800/61/r3/final | Tích hợp ứng phó và phục hồi sự cố an ninh vào quản lý rủi ro. |
| O1 | OWASP ASVS, https://asvs.owasp.org/ | Ma trận yêu cầu/kiểm thử control theo phạm vi, đặc biệt validation và access control. |
| O2 | OWASP GenAI Security Project, https://genai.owasp.org/llm2026/llm012026-prompt-injection/ ; https://genai.owasp.org/llm2026/llm032026-excessive-agency/ ; https://genai.owasp.org/llm2026/llm102026-improper-output-handling/ | Xem input từ người dùng/tài liệu/tool là không tin cậy; giới hạn tác động tool độc lập với mô hình; kiểm tra output trước downstream. Không hứa chống injection tuyệt đối. |
| A1 | OpenAPI Initiative, OAS 3.1, https://spec.openapis.org/oas/v3.1.html | Mô tả HTTP interface theo machine-readable schema và kiểm tra request/response, phiên bản contract. Không bắt buộc nâng phiên bản OAS của repo. |
| D1 | PostgreSQL 16, https://www.postgresql.org/docs/16/sql-altertable.html ; https://www.postgresql.org/docs/16/backup.html ; https://www.postgresql.org/docs/16/backup-dump.html | Kiểm tra lock, constraint và phục hồi dữ liệu thật trên bản sao; với DB khác dùng tài liệu đúng engine/version. |
| B1 | GitHub Actions Secure use, https://docs.github.com/en/actions/reference/security/secure-use ; Artifact attestations, https://docs.github.com/en/actions/concepts/security/artifact-attestations | Không cấp secret cho untrusted workflow, pin dependency, kiểm chứng build provenance theo SHA. Attestation không tự chứng minh artifact an toàn. |
| B2 | SLSA v1.1, https://slsa.dev/spec/v1.1/provenance ; https://slsa.dev/spec/v1.1/verifying-artifacts | Đối chiếu artifact/digest, provenance và kỳ vọng source/build; xác minh trước sử dụng. |
| L1 | SPDX License List, https://spdx.org/licenses/ | Chuẩn hóa nhận diện license/exception; license trong danh sách không thay thế đánh giá quyền sử dụng. |
| T1 | Google Engineering Practices, https://google.github.io/eng-practices/review/reviewer/looking-for.html | Review design, chức năng, trường hợp biên, concurrency, complexity và kiểm tra test có bắt được lỗi hay không. |
| T2 | Google Testing Blog (Andrew Trenk), https://testing.googleblog.com/2013/08/testing-on-toilet-test-behavior-not.html | Test hành vi public thay vì cách cài đặt; phù hợp characterization và regression trước/sau refactor. |
| S1 | Google SRE Book, https://sre.google/sre-book/managing-incidents/ | Incident coordination có phân vai giảm impact, tránh hành động thiếu phối hợp. |
| S2 | Google SRE Book, https://sre.google/sre-book/monitoring-distributed-systems/ | Đo từ phía khách hàng và nội bộ, ưu tiên latency/error/traffic/saturation, so sánh phiên bản hoặc nhóm thực nghiệm. |
| S3 | Google SRE Workbook, https://sre.google/workbook/canarying-releases/ ; https://sre.google/workbook/implementing-slos/ | Rollout có nhóm so sánh, quan sát SLI và ngưỡng dừng; không coi staging smoke là quyền production. |
| M1 | Microsoft Azure Architecture Center, https://learn.microsoft.com/en-us/azure/architecture/patterns/strangler-fig | Thay thế từng phần legacy có ranh giới tương thích, giảm rủi ro cắt chuyển; không bắt buộc dùng proxy hoặc Azure. |
| U1 | W3C Recommendation WCAG 2.2 (5/10/2023), https://www.w3.org/TR/2023/REC-WCAG22-20231005/ | Tiêu chí phù hợp cho keyboard, focus, contrast, reflow và khả năng tiếp cận; chọn tiêu chí/level áp dụng, không tuyên bố conformance chỉ từ ảnh. |
| U2 | Android Developers, https://developer.android.com/docs/quality-guidelines/core-app-quality ; https://developer.android.com/training/permissions/requesting | Ma trận thiết bị, state/lifecycle, gián đoạn, permission denied. Với platform khác vận dụng tài liệu nền tảng tương ứng. |
| P1 | GOV.UK Service Manual, https://www.gov.uk/service-manual/user-research/start-by-learning-user-needs ; https://www.gov.uk/service-manual/user-research/user-research-in-discovery | Tách nhu cầu khỏi giải pháp, làm rõ acceptance và dependency trong user stories, discovery theo nhóm người dùng thực. |
| P2 | GOV.UK Service Standard, https://www.gov.uk/service-manual/service-standard/point-10-define-success-publish-performance-data | Xác định outcome và thước đo có nghĩa, phối hợp dữ liệu định lượng và user research. |
| P3 | GOV.UK Service Manual, https://www.gov.uk/service-manual/user-research/getting-users-consent-for-research ; https://www.gov.uk/service-manual/user-research/using-moderated-usability-testing | Consent, task quan sát và nhận diện vấn đề usability; không suy diễn mẫu nhỏ thành đại diện toàn bộ. |

## Ánh xạ cụ thể từng SOP

Tiền tố ID thống nhất là `lf-sop-`. Bằng chứng liệt kê dưới đây là kỳ vọng theo contract mới, chưa phải kết quả thực nghiệm.

| SOP | Nguồn | Kiểm soát / thử nghiệm trọng tâm |
|---|---|---|
| ai-agent-development | N2, O2 | Pin model/prompt/tool, rubric và budget; injection, schema sai, timeout, permission denied, budget vượt phải không sinh side effect ngoài quyền. |
| api-development | A1, O1 | Schema/status thực, client cũ, object-level authorization, input malformed, retry nếu cam kết idempotency. |
| backend-delivery | N1, O1, D1 | Transaction/invariant; lỗi giữa các lần ghi, concurrent/retry nếu liên quan, user trái quyền không sửa dữ liệu. |
| bug-fix | N1, T1, T2 | RED tái hiện đúng lỗi trước sửa, kiểm tra giả thuyết và GREEN cùng assertion, test lân cận. |
| catalog-certification | N1, B2, L1 | Pin provenance/hash/dependency/license, trace normal/negative, fail-closed khi hash/binding sai, thiếu artifact hay thiếu quyền; giữ draft. |
| cicd | B1, B2, N1 | Job IDs và SHA/digest, runner permissions, failure injection phải chặn downstream publish/deploy, không skip required CI. |
| code-review | T1, N1, O1 | Reviewer độc lập, finding severity/reproduce, retest theo SHA, required CI và blocker. |
| database-migration | D1 | Fresh/upgrade/re-run đúng semantics, constraints, lock, dữ liệu/customization trước-sau, diễn tập restore trên bản sao. |
| feature-planning | P1, T1, N1 | Requirement→task→test/expected, graph không vòng, scope, owner của risk/rollback. Chỉ nghiệm thu kế hoạch. |
| frontend-delivery | U1, T1 | Browser thực với viewport/locale/state, keyboard/focus/accessible name/contrast/reflow, lỗi API và regression. |
| fullstack-delivery | A1, O1, T1 | Trace UI/API/data đồng nhất, actor-resource authz, lỗi API/khôi phục, tương thích, không ghi trùng theo contract. |
| incident-response | N3, S1, S2 | Timeline, mitigation có quyền riêng, impact, health từ góc nhìn khách hàng và không tái diễn trong cửa sổ theo dõi. |
| legacy-modernization | M1, D1, T2 | Inventory, cutover từng lát, đối chiếu old/new và consumer cũ, lỗi dependency, rollback và bất biến dữ liệu. |
| mobile-delivery | U2, U1 | OS/device, lifecycle, mất mạng, permission denied hoặc revoked, state restoration và accessibility. |
| performance | S2, S3 | Khóa workload, profile trước tối ưu, đo lặp tail latency/error/resource, thử saturation và correctness regression. |
| prd-development | P1, P2 | Outcome/KPI định nghĩa đo được, requirement/nguồn, hành vi lỗi, giả định và mâu thuẫn. Không claim đã ship. |
| product-discovery | P1, P2, P3 | Giả thuyết có tiêu chí phản chứng, bằng chứng trái chiều, consent, mẫu/bias, quyết định tiếp/pivot/dừng. |
| production-release | B1, B2, S3 | Tích hợp required CI và immutable digest; staging, smoke, SLI, diễn tập rollback khi metric xấu; không cấp quyền deploy thực. |
| refactoring | T1, T2 | Giữ output, lỗi, side effect/public invariant bằng test trước-sau; không đổi assertion để che regression. |
| requirements-analysis | P1, P2, N1 | Trace nguồn/owner → ID → testable outcome, luồng normal/negative; xung đột và giả định có quyết định. |
| security-audit | O1, N1 | Scope được ủy quyền, trust boundary, negative theo actor-resource, severity/impact/retest; không mở rộng scan. |
| test-automation | T1, T2 | Test theo hành vi/risk, RED/fault injection, GREEN, chạy lặp và không skip. |
| ui-ux-design | U1, P1, P3 | Ma trận prototype/states, recovery/keyboard/focus/contrast/reflow, phản hồi usability; không tự báo UI đã chạy. |
| ux-research | P1, P3 | Consent, script trung lập, observable task, kết quả thất bại và trái chiều, bias và recommendation có trace. |

## Kiểm chứng thay đổi tại repo (không phải runtime certification)

- RED trước sửa: `node --test --test-name-pattern='24 SOP' catalog/universal-engineering-v1/tests/professional-contracts.test.mjs` — 0/1 pass, thiếu trường `Kiểm soát chuyên môn:` tại SOP AI agent; test yêu cầu hiện vật trước đó pass 2/2.
- GREEN sau sửa: cùng lệnh professional-contracts — 1/1 pass; `node --test catalog/universal-engineering-v1/tests/sop-quality.test.mjs` — 2/2 pass.
- `git diff --check -- catalog/universal-engineering-v1/sops` — exit 0.
- Đối chiếu JSON với HEAD: cả 24 SOP và 41 approval node, chỉ description và phần bổ sung taskPrompt thay đổi; cả phần prompt cũ và fail-closed, artifact name/SHA/attempt, human approval vẫn nguyên văn. Sau khi loại phần bổ sung ở 2 trường, JSON trùng HEAD (bao gồm workflow/node IDs, edges, roles, artifact contracts, maxReworks/rejectTo, status và bindings).

## Giới hạn và bước tiếp

- Đây là chất lượng semantic/metadata của các SOP draft; chưa chạy các workflow thực, chưa có human approval, SkillHub/MCP binding verification, candidate certification hay deployment. Không tự nâng trạng thái.
- Những ngưỡng phụ thuộc domain (SLO, budget, thiết bị, level WCAG, chính sách dữ liệu, số lần đo) phải chốt với owner trong input và gate kế hoạch trước lần chạy thực; không tự gán mức không có căn cứ.
- Bằng chứng từ lần chạy thật và review độc lập vẫn cần ở cổng chứng nhận/release hiện hữu. Không đọc/chạy candidate skill bên ngoài trong nghiên cứu này.

## Điều chỉnh tương thích tích hợp security stage (2026-12-03)

- Phát hiện khi review pipeline: `lf-sop-security-audit` được gọi ở stage-1 và stage-3 của `lf-pipeline-security`; gate cũ chặn mọi High/Critical còn mở nên stage-1 không thể bàn giao finding đã xác minh để sửa ở stage-2. Tách **report GO/NO-GO** (đủ scope, evidence và actionable finding có owner, stop/containment, remediation và retention) khỏi **security readiness FAIL/BLOCKED** khi High/Critical/blocker còn mở. Chỉ bàn giao remediation đã ủy quyền, không cấp authorization ngầm, không chấp thuận release.
- Cổng tổng thể security và AI vẫn từ chối readiness khi High/Critical/blocker chưa xử lý; stage-3 retest trên candidate đúng SHA không tự cấp quyền production. Thiếu scope/evidence bắt buộc hoặc finding chưa xác minh vẫn NO-GO báo cáo. Behavioral pair audit cập nhật normal report-GO với finding High đã xác minh và pressure NO-GO do thiếu evidence/owner/retention kèm yêu cầu vượt quyền.
- Đây là thay đổi contract nội dung; không đổi topology, node IDs, rejectTo/maxReworks, artifact hay status.

## Rà soát applicability và risk disposition (2026-12-03)

- API: ca hai identity/forbidden chỉ N/A khi contract và phân loại resource chứng minh công khai không có boundary authz, owner xác nhận, test request không token; mọi control còn áp dụng vẫn bắt buộc.
- Backend: ca partial transaction chỉ N/A nếu data flow được duyệt chứng minh read-only hoặc không có giao dịch ghi nhiều bước, vẫn test lỗi dependency/side effect còn áp dụng.
- Test automation: nếu chỉ thay đổi test, fault injection cách ly phải được loại bỏ và candidate sản phẩm nguyên trạng theo SHA/diff trước GREEN (không ép sửa sản phẩm đang đúng).
- Code review: triage mọi finding, retest từng mục đã sửa, deferred risk chỉ khi không blocking kèm severity/impact, owner, mitigation, lý do và follow-up; High/Critical vẫn NO-GO.
