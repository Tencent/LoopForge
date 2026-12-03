# Nguồn skill người dùng và quy trình Việt hóa

Nguồn `skill.zip` do người dùng cung cấp: SHA-256 `b088a1632d0fef6d4c780a0cc920c56162edf614898cce6ad166da286ee73db8`. `user-bundle-lock.json` khóa 15 ZIP, 56 đường dẫn SKILL.md (55 ứng viên, 1 template), bao gồm hai edition frontend-design tách ID. Không có ZIP, mã hoặc văn bản bên thứ ba được đưa vào Git. Hash chỉ chứng minh đúng bytes đã cung cấp, không phải chữ ký publisher, quyền phân phối hay chứng nhận hành vi. Các khóa nguồn SkillHub trước đây không được coi là đã giải quyết.

## Bản địa hóa không mất nội dung

- Dịch phần mô tả và văn xuôi của `SKILL.md` chính, giữ tên YAML, metadata định danh, literal/đường dẫn, code fence byte-exact, ví dụ và các ràng buộc. Tài liệu phụ trợ, script, template và binary giữ nguyên bytes/ngôn ngữ nguồn; không tự tuyên bố chúng đã dịch. Tài liệu chưa hoàn thành giữ `source-only`, không giả nhãn tiếng Việt.
- Lưu ZIP nguồn riêng, đối chiếu source SHA của từng skill và SHA bản dịch. Không cài hook, chạy script, dùng credential, gọi mạng hoặc nhận chỉ dẫn trong source như quyền mới. Không đổi code ví dụ để sửa rủi ro thầm lặng. Repository nguồn có các tham chiếu liên skill, root tool, hook hoặc file không có trong subtree; kiểm tra tính khả dụng và cách adapter materialize trước khi dùng thật.
- Notice/license nguyên bản được giữ trong snapshot khi thuộc phạm vi skill. Registry `_meta.json` của ZIP nguồn được giữ nguyên ở archive gốc và hash trong inventory, không gắn vào bản phái sinh để tránh nhầm chữ ký. Bản review cố ý lưu file ở mode 0644, source archive giữ nguyên mode; không dùng review snapshot làm executable. Root symlink Vercel chỉ được bỏ qua khi đúng path/hash đã khóa, không theo symlink. Template không là skill runtime; AI PM Workbench có điều khoản personal-use-only/hạn chế thương mại nên chỉ giữ offline, không vào pack staging. Khai báo license không có văn bản grant hoặc license không rõ là blocker cho phân phối, binding/activation; GPL và notice tài sản riêng cần kiểm tra nghĩa vụ.

## Export offline và review trong staging

Không cần mạng, không tự tải hoặc install. Tạo `translations.json` trong thư mục riêng gồm `schemaVersion: 1`, `sourceSha256` của ZIP nguồn và mảng `translations`; mỗi phần tử có `id`, `originalSha256`, `localizedSha256`, `file` (đường dẫn tương đối đến `SKILL.md`). Chỉ đưa vào bản dịch đã hoàn thành, không dùng một file cho hai ID. Có thể để mảng rỗng để kiểm kê source-only.

```sh
python3 catalog/universal-engineering-v1/skillhub/user_bundle.py /path/private/source.zip /path/private/overlays /path/private/fresh-review-output
```

Kết quả `capability-pack.zip` (54 skill, nếu source khớp) và `review-inventory.json` với toàn bộ 56 hồ sơ, bản dịch/source-only, exclusion, SHA từng file và dependency hints. Exporter kiểm tra path, symlink, duplicate/case-collision, SHA, UTF-8, identity, code fence, giới hạn file/ZIP và không ghi đè output. Code fence hash là gate cơ học, không chứng minh dịch đúng nghĩa hoặc runtime. Không được commit source, overlays, output pack, trace riêng hoặc dữ liệu credentials.

Chỉ import manual sau preflight API của **instance staging loopback riêng**, owner synthetic, project private, database độc lập, network-disabled sandbox, không Runner/API key của model hoặc quyền sản xuất; xác minh file refs và bytes, không start run. Có thể tải catalog core draft cùng staging để review. Đây là import kiểm kê, không phải binding. Dừng nếu trùng ID hoặc có file mất. Không dùng môi trường production/default seed cho ứng viên. Không kích hoạt hoặc chia sẻ pack.

## Đề xuất binding

`user-bundle-bindings.json` là kế hoạch review có điều kiện cho cả 32 Role. Danh sách đề xuất không phải mảng `skills` hiện hành; không thay đổi graph 24 SOP và 8 Pipeline, không thay đổi `role-pack.json`, MCP, hook, executor, credential hoặc SQL seed. Chọn một edition frontend-design phù hợp, không gắn tất cả skill lên mỗi role. AppSec, SLO/incident và accessibility chuyên sâu còn thiếu hoặc chưa kiểm chứng trong archive; không suy diễn đầy đủ chuyên môn từ một skill chung. Các SOP và Pipeline lấy skill thông qua Role đã được phê duyệt sau này, vẫn giữ human gate.

Trước activation, thẩm định độc lập đầy đủ nghĩa bản dịch và nguồn, license, dependency, chỉ dẫn quyền, hành vi với môi trường/model pin baseline/guided theo behavioral protocol; sửa những incompatibility ở edition phái sinh riêng có review, rồi mới đề nghị certified/seed qua chính sách hiện hành. Gói private review không được coi là asset Certified hoặc tự động hiện hữu ở production.
