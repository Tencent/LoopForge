# Sổ nghiên cứu thiết kế hợp đồng 32 Role (vi-VN)

Ngày đối chiếu nguồn: 2026-12-03. Phạm vi: các prompt trong `role-pack.json`, không phải kỹ năng tự tạo mới, không nhập mã/prompt chuyên môn từ bên thứ ba. Các nguồn dưới đây là tài liệu của tổ chức ban hành tiêu chuẩn, tác giả phương pháp hoặc nhà duy trì công nghệ; chúng cung cấp nguyên tắc nghiệp vụ để diễn giải thành quy trình và điều kiện quyết định riêng cho LoopForge. Chỉ các tuyên bố có thể áp dụng mới được rút ra. Không xem kiểm tra cấu trúc prompt là đánh giá năng lực, kiểm định chuyên gia, chứng nhận tuân thủ, hoặc kết quả thử nghiệm thực tế.

## Tài liệu gốc đã đối chiếu và phạm vi

| Mã | Nguồn chính thức | Phương pháp rút ra; ranh giới áp dụng |
|---|---|---|
| R01 | NASA Systems Engineering Handbook, §6.0, [Crosscutting Technical Management](https://www.nasa.gov/reference/6-0-crosscutting-technical-management/) | Lập kế hoạch, truy vết yêu cầu/giao diện, cấu hình, phân tích rủi ro và quyết định. Điều chỉnh theo quy mô phần mềm, không áp quy trình nhiệm vụ NASA làm nghĩa vụ của LoopForge. |
| R02 | [Scrum Guide 2020](https://scrumguides.org/scrum-guide) | Product Goal và sắp thứ tự backlog theo giá trị; không đồng nhất vai trò AI với trách nhiệm Product Owner của người thật hay yêu cầu áp toàn bộ Scrum. |
| R03 | GOV.UK Service Manual, [Plan user research for your service](https://www.gov.uk/service-manual/user-research/plan-user-research-for-your-service), [Using moderated usability testing](https://www.gov.uk/service-manual/user-research/using-moderated-usability-testing) | Giả thuyết thành câu hỏi, chọn phương pháp/mẫu và quan sát hoàn thành tác vụ; không áp một cỡ mẫu cứng cho mọi loại nghiên cứu. |
| R04 | Google Engineering Practices, [What to look for in a code review](https://google.github.io/eng-practices/review/reviewer/looking-for.html), [Standard of code review](https://google.github.io/eng-practices/review/reviewer/standard.html) | Correctness, design, complexity, test, style, tài liệu; phân biệt vấn đề bắt buộc và nit. Không thay quy tắc review của repo bằng quy định nội bộ Google. |
| R05 | W3C Recommendation, [WCAG 2.2 (2023-10-05)](https://www.w3.org/TR/2023/REC-WCAG22-20231005/) | Kiểm tra tiêu chí tương phản 1.4.3/1.4.11, bàn phím 2.1.1/2.1.2, focus 2.4.7/2.4.11, target size 2.5.8 khi áp dụng. Đây là mốc web AA, có ngoại lệ theo tiêu chí; không suy rộng sang tuân thủ nền tảng native hoặc chứng nhận. |
| R06 | PostgreSQL, [Transaction Isolation](https://www.postgresql.org/docs/current/transaction-iso.html) | Phân tích anomaly theo isolation thực; dùng tài liệu theo phiên bản DB đích nếu triển khai, không mặc định mọi DB có hành vi PostgreSQL. |
| R07 | OpenAPI Initiative, [OpenAPI Specification](https://spec.openapis.org/oas/), IETF/RFC Editor, [RFC 9110 HTTP Semantics](https://www.rfc-editor.org/rfc/rfc9110.html) §9.2.2, §15 | Hợp đồng operation, schema, response, security; retry theo ngữ nghĩa idempotency. Chọn phiên bản OpenAPI đang dùng, không bắt buộc nâng phiên bản hoặc áp ngữ nghĩa HTTP cho giao thức khác. |
| R08 | Android Developers, [Core app quality guidelines (2026-03-20)](https://developer.android.com/docs/quality-guidelines/archive/core/core-app-quality-2026-03-20), [Build an offline-first app](https://developer.android.com/topic/architecture/data-layer/offline-first?hl=en) | Quyền tối thiểu, degrade khi từ chối, nguồn dữ liệu cục bộ và đồng bộ; Android là ví dụ tài liệu nền tảng, iOS phải đọc yêu cầu SDK tương ứng; offline không bắt buộc với mọi ứng dụng. |
| R09 | Apache Beam, [Programming Guide](https://beam.apache.org/documentation/programming-guide/) | Event time, window, watermark, late data; rút nguyên tắc cho stream khi phù hợp, không áp Beam lên mọi batch pipeline. |
| R10 | NIST, [AI RMF: Generative Artificial Intelligence Profile](https://www.nist.gov/publications/artificial-intelligence-risk-management-framework-generative-artificial-intelligence?trk=article-ssr-frontend-pulse_x-social-details_comments-action_comment-text), [AI RMF](https://airc.nist.gov/airmf-resources/airmf/) | Đánh giá rủi ro, minh bạch và kiểm thử theo use case trong vòng đời; metric/ngưỡng/tập eval do dự án phê duyệt, không tự tuyên bố tuân thủ RMF. |
| R11 | MCP Go SDK, [Protocol lifecycle](https://go.sdk.modelcontextprotocol.io/protocol/) | Xác định version/capability theo lifecycle được hỗ trợ (handshake cũ hoặc metadata stateless mới); không mặc định handshake cho mọi version. |
| R12 | Martin Fowler, tác giả phương pháp, [Refactoring](https://refactoring.com/) | Các biến đổi nhỏ bảo toàn hành vi quan sát được; kiểm hành vi trước/sau và tách sửa bug khỏi refactor. |
| R13 | ISTQB, [CTFL Syllabus v4.0.1](https://istqb.org/wp-content/uploads/2024/11/ISTQB_CTFL_Syllabus_v4.0.1.pdf#page=40) | Phân vùng tương đương, giá trị biên và phân bố test theo rủi ro; mượn phương pháp, không tuyên bố chứng chỉ ISTQB. |
| R14 | Playwright, [Best Practices](https://playwright.dev/docs/best-practices), [Test Isolation](https://playwright.dev/docs/browser-contexts) | Hành vi quan sát từ người dùng, test độc lập và locator theo hợp đồng; chỉ dùng Playwright nếu phù hợp với stack, không bắt đổi framework. |
| R15 | NIST, [SP 800-218 SSDF v1.1 final](https://csrc.nist.gov/pubs/sp/800/218/final); OWASP, [ASVS 5.0.0](https://asvs.owasp.org/downloads/), [ASVS overview](https://asvs.owasp.org/) | Bảo mật trong vòng đời và kiểm soát ứng dụng có thể xác minh; chọn control áp dụng, ghi phiên bản, không đồng nghĩa kiểm toán bên ngoài hoặc chứng nhận ASVS. |
| R16 | Google SRE, [Monitoring Distributed Systems](https://sre.google/sre-book/monitoring-distributed-systems/?hl=hr), [Implementing SLOs](https://sre.google/workbook/implementing-slos/), [Error Budget Policy](https://sre.google/workbook/error-budget-policy/), [Canarying Releases](https://sre.google/workbook/canarying-releases/) | Quan sát latency/traffic/errors/saturation, hành vi tail, SLI/SLO và kiểm soát canary; policy/target là quyết định dự án, không áp nguyên ngưỡng của Google. |
| R17 | SLSA, [v1.2 Build track basics](https://slsa.dev/spec/v1.2/build-track-basics), [v1.2 Tracks](https://slsa.dev/spec/v1.2/tracks) | Truy vết cách build và đầu vào qua provenance; kiểm integrity không đủ để tự tuyên bố đạt mức SLSA. |
| R18 | Google Technical Writing, [Audience](https://developers.google.com/tech-writing/one/audience), [Documents](https://developers.google.com/tech-writing/one/documents), [Self-editing](https://developers.google.com/tech-writing/two/editing) | Viết theo đối tượng, scope rõ và rà soát; điều chỉnh thuật ngữ theo chuẩn repo, không sao chép tài liệu. |
| R19 | SPDX, [Specifications](https://spdx.dev/use/specifications/), [Handling License Info](https://spdx.dev/learn/handling-license-info/) | Ghi nguồn, thành phần và định danh giấy phép; kiểm nghĩa vụ từ giấy phép thật, SPDX ID không tự cấp quyền sử dụng hay chứng minh an toàn. |

## Ánh xạ nguồn → hợp đồng Role

Các điều kiện như đầu mối duy nhất, một ca kiểm tối thiểu, kiểm SHA/khóa trạng thái, cấm tự phê duyệt, RED/GREEN, cổng BLOCKED/UNVERIFIED và tách vai trò được viết riêng từ mục tiêu/kỷ luật LoopForge. Chúng không phải trích nguyên văn hoặc yêu cầu phổ quát của tiêu chuẩn.

| Role ID (tiền tố `lf-role-`) | Nguồn | Quy trình và gate đã cụ thể hóa |
|---|---|---|
| chief-orchestrator | R01, R15 | DAG có owner/evidence, không vòng lặp, phân tuyến theo quyền và rủi ro. |
| product-owner | R02, R03 | Goal/KPI, backlog có nguồn và so phương án không làm, ghi giả thuyết. |
| business-analyst | R01, R13 | Mã yêu cầu, bảng trạng thái/decision, trace hai chiều đến test, mâu thuẫn thì chặn. |
| engineering-lead | R01, R04 | Kế hoạch phân rã trên SHA, dependency/đường găng, test và rollback. |
| delivery-manager | R01, R02 | Mốc dựa trên cổng và phiên bản hiện vật, không đếm task làm bằng chứng. |
| solution-architect | R01, R15 | Trade-off ít nhất hai lựa chọn theo tiêu chí, ADR và boundary. |
| system-architect | R01, R07, R16 | Luồng/owner/invariant; timeout, failure mode, concurrency, SLI. |
| database-architect | R06, R01 | Constraint/isolation, migration/lock/đối soát, kiểm phục hồi dữ liệu mẫu. |
| api-architect | R07, R15 | Operation, schema, authz/trạng thái lỗi, tương thích và an toàn retry. |
| ux-researcher | R03 | Câu hỏi, mẫu, consent, tác vụ và giới hạn suy rộng; không bịa nghiên cứu. |
| ui-ux-designer | R03, R05 | Journey/state, responsive/focus, contrast/target AA khi áp dụng, prototype. |
| frontend-engineer | R05, R14 | Hành vi UI, negative states, keyboard, browser/viewport có bằng chứng. |
| backend-engineer | R06, R07, R15 | Authz server, schema/transaction, negative test không tạo side effect. |
| fullstack-engineer | R07, R14, R15 | Journey xuyên tầng, E2E thật phân biệt mock, schema và quyền. |
| mobile-engineer | R08, R05 | Lifecycle, permission denied, offline/sync; phân biệt thiết bị thật và emulator. |
| data-engineer | R09, R06 | Lineage, quality/replay, late-data, reconciliation theo phép biến đổi. |
| ai-llm-engineer | R10, R15 | Baseline và eval tách biệt, groundedness, injection/tool authorization, chi phí. |
| integration-engineer | R07, R11, R15 | Version/scope/capability, contract test và retry side effect có kiểm soát. |
| refactoring-specialist | R12, R04 | Giữ observable behavior, characterization test và biến đổi nhỏ. |
| senior-code-reviewer | R04, R15 | Diff/base SHA, caller, correctness/risk, blocker và nit, review độc lập. |
| qa-lead | R13, R01 | Trace requirement/risk/test và oracle, boundary, exit criteria, skipped riêng. |
| test-automation-engineer | R13, R14 | Fixtures cô lập, RED đúng nguyên nhân, oracle hành vi, regression/flaky. |
| security-engineer | R15 | Threat/control, negative authorization, an toàn dữ liệu và retest. |
| security-auditor | R15, R04 | Kiểm độc lập theo phạm vi/control ID, xác minh phát hiện và giới hạn. |
| performance-engineer | R16 | Baseline workload, p50/p95/p99, saturation, lặp đo và nhiễu. |
| accessibility-specialist | R05 | Kiểm tự động + thủ công, tiêu chí/ngoại lệ, môi trường AT. |
| adversarial-reviewer | R01, R13, R15 | Phản ví dụ theo invariant/risk, evidence và phân biệt giả thuyết. |
| devops-engineer | R17, R15, R16 | Build provenance/digest, gates, pinned dependencies, smoke/rollback. |
| sre-engineer | R16 | User impact, SLI/SLO/burn, timeline/triage và kiểm phục hồi. |
| release-manager | R17, R16, R15 | Candidate SHA/digest, review/CI, migration/rollback, GO/NO-GO đề xuất. |
| technical-writer | R18 | Audience, version, prerequisites, command/evidence và đường xử lý lỗi. |
| knowledge-curator | R19, R17, R15 | Provenance/license/digest/scope, trùng lặp, quarantine và lịch sử. |

## Giới hạn

- Đây là bản nháp hợp đồng để thẩm định qua thực thi; chỉ bổ sung nội dung hai mục chuyên môn, không cấp executor, MCP, secret, tool, quyền triển khai hay chứng nhận.
- Việc đọc/đối chiếu nguồn gốc là nghiên cứu thiết kế, không phải chứng cứ rằng từng Role đã chạy thành công. Cần kiểm thử hành vi có positive/negative fixtures với từng profile/role, ghi run IDs và đầu ra trước khi thay đổi trạng thái phê duyệt.
- Các số ngưỡng kỹ thuật có tính bối cảnh (SLO, chi phí, độ trễ, tần suất mẫu, ngưỡng dữ liệu) phải được lấy từ yêu cầu thật hoặc đánh dấu giả định; chỉ các ngưỡng WCAG được ghi cùng phạm vi AA và ngoại lệ.
