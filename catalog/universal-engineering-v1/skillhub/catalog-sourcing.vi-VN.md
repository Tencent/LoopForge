# Chiến lược nguồn kỹ năng cho Universal Engineering Catalog

Quyết định: giữ 18 kỹ năng lõi nội bộ hiện có làm lớp quản trị quy trình, không xem chúng là bộ chuyên môn đầy đủ cho 32 vai trò. Các kỹ năng chuyên môn ưu tiên tìm và đánh giá từ [SkillHub](https://skillhub.cn/), theo 50 mục tiêu đã khai báo. Vai trò, SOP và pipeline là thiết kế riêng của LoopForge, lấy các phương pháp kỹ thuật và chuẩn công khai làm cơ sở; không giả định một skill phổ biến phù hợp mọi ngăn xếp.

## Hai đường cung ứng sau review

1. **Gói nguyên bản:** chọn namespace/slug/version cụ thể từ SkillHub, lưu ZIP và manifest, kiểm chữ ký, lịch sử khóa, digest, giấy phép, nguồn upstream bất biến, toàn bộ mã, tệp phụ thuộc và nội dung hướng dẫn. Khi đã phê duyệt, cài trong staging qua native API với `expectedArchiveSha256` của ZIP đã review và version/namespace tường minh. Kiểm tra `source.archiveSha256` do server tính cùng các file SHA-256 trong snapshot; mọi sai lệch phải dừng. SHA khớp không chứng minh độ an toàn hoặc quyền sử dụng. API tương thích cũ vẫn cho cài không pin; đường nghiệm thu catalog không được dùng chế độ đó.
2. **Bản Việt hóa:** tải chính gói nguyên bản đã pin; chỉ dịch khi giấy phép cho phép chuyển soạn, giữ notice/license, đường dẫn, version nguồn, mã ví dụ/tập lệnh và công thức. Lập manifest SHA-256 đầu vào/đầu ra, phân biệt bản dịch với nguyên bản (không tự nhận có chữ ký của publisher hoặc ghi Source giả). Đọc toàn bộ bản dịch độc lập, đối chiếu ý nghĩa, sửa lỗi kỹ thuật có ghi nhận rõ, kiểm thử cả hành vi và quyền tối thiểu; khi được duyệt, nhập bằng cơ chế import snapshot với ID/version phái sinh riêng. Không tự động cập nhật bản Việt hóa theo marketplace.

`candidate-source-lock.json` là shortlist cách ly, **không phải danh sách được cài đặt hoặc seed**. Đợt đầu chọn Webapp Testing, Dependency Audit và SLO Implementation theo nguồn chính thức, không vì số lượt tải. Metadata lịch sử khóa SkillHub còn bất nhất. Một số playbook chứa ví dụ không an toàn (chẳng hạn tự sửa dependency, burn-rate sai, thao tác process/browser); ghi nhận và kiểm chứng trước activation. Phần dịch cách ly không được thực thi, đưa vào SQL hoặc bind.

## Tuyển chọn và chứng nhận

- Rà soát chuyên môn: đúng ngăn xếp, phạm vi, đầu vào/đầu ra, ví dụ triển khai, trường hợp biên, không trùng chức năng; ưu tiên tài liệu có chất lượng hơn gói chung chung.
- Rà soát độc lập quyền: cấm truy cập secret, host ngoài sandbox, mạng ngoài allowlist, thao tác sửa/triển khai tự động không được phép. Scan chỉ là tín hiệu, không thay thế đọc mã/hướng dẫn.
- So sánh baseline/guided bằng cùng đầu vào tổng hợp và phiên bản model; ca đúng và ca đối kháng phải quan sát artifact/hành vi, không chỉ statement PASS. Ghi chi phí, lỗi và giới hạn; dùng cổng evidence hiện có, độc lập và phê duyệt con người. Nếu skill cần code, chỉ chạy trong Docker riêng sau review.
- Binding chỉ gắn khi chuyên môn phù hợp: ví dụ Playwright cho QA/UI, SLO cho SRE, dependency audit cho security/release; không gắn tất cả 50 skill vào tất cả Roles.
- Sau khi certified, seed SQL được review thủ công theo AGENTS.md, có snapshot version/digest đã nghiệm thu, không tự tải bản latest khi khởi động. Tách dữ liệu vận hành khỏi dữ liệu staging; giữ rollback và kiểm tra idempotency/ownership. Không thay đổi hiện trạng seed ở đợt draft.

Ba vai trò chưa có shortlist chuyên sâu sau wave đầu (Điều phối trưởng, Quản lý bàn giao, Kỹ sư mobile) vẫn phải tìm ứng viên phù hợp; không lấp khoảng trống bằng gói không liên quan.
