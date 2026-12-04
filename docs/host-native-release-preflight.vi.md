# Preflight triển khai LoopForge host-native (đọc-only)

Trạng thái: **runbook/preflight, chưa triển khai live**. Đây là đường triển khai dành cho bản binary chạy trên host. **Không chạy `./start.sh pull`** để cập nhật tiến trình host-native: lệnh đó thuộc Docker Compose.

## Các điều kiện dừng bắt buộc

- Checkout branch `main` sạch; binary candidate chứa `vcs.revision` đúng HEAD. Có rollback binary độc lập.
- Backend được quản lý bằng systemd user service và có ingress proxy/traffic-switch service hoạt động. Việc có file unit hoặc lắng nghe trực tiếp trên Tailscale **không đủ**.
- Backend và Runner còn sống, đều nhận đúng supplementary group của Docker socket.
- Có backup database không rỗng và **đã restore thực tế trên MySQL thử nghiệm cô lập**, khớp SHA-256 của backup. Receipt chỉ ghi nhận xác nhận của người vận hành, **không thay thế kiểm tra restore**.
- Có xác nhận drain mới trong 10 phút, `active_runs=0`; đồng thời phải kiểm tra connections/in-flight requests và dừng nhận công việc mới ngoài script.
- Trước cutover cần rà soát các migration schema, đặc biệt migration 041/042, chuẩn bị SQL rollback hoặc restore đầy đủ; rotate Runner bind token trong maintenance window.

Nếu thiếu điều kiện, **không cutover**. Script không thay đổi dịch vụ, Docker, database, tài liệu hay secrets. Không có tùy chọn `--apply`.

## Cách chạy

Operator chuẩn bị binary đã build từ main, binary rollback, file backup, và hai receipts sau khi đã xác minh bằng quy trình độc lập:

```text
restore.receipt:
backup_sha256=<64 ký tự SHA-256 của file dump đã thực sự restore>
restore_ok=true

drain.receipt:
drained_at_epoch=<Unix seconds, phải trong vòng 600 giây>
active_runs=0
```

Sau đó chạy trên máy chứa đúng service:

```bash
bash scripts/deploy/host-native-preflight.sh \
  --repo /path/to/clean-main-checkout \
  --candidate /path/to/agentflow-new \
  --rollback /path/to/agentflow-previous \
  --backend-pid <backend-pid> --runner-pid <runner-pid> \
  --backend-service loopforge-backend.service \
  --proxy-service loopforge-ingress.service \
  --backup /private/backup/loopforge.sql \
  --restore-receipt /private/backup/restore.receipt \
  --drain-receipt /private/backup/drain.receipt
```

`exit 0` chỉ nói rằng các bằng chứng khai báo vượt qua kiểm tra tĩnh tại thời điểm chạy. `exit 2` là **BLOCKED**. Không coi `PRECHECK PASS` là deploy thành công hoặc certification.

## Cutover và rollback (ngoài phạm vi script)

1. Backup MySQL bằng phương án nhất quán (ví dụ `mysqldump --single-transaction` với credentials lấy qua secret manager/interactive; **không đưa mật khẩu vào argv/log**), kiểm tra SHA-256, restore thử ở schema/container cô lập và kiểm tra dữ liệu.
2. Build + full CI + review đúng commit `main`; tạo immutable candidate và immutable rollback artifacts. Đảm bảo migration mới không vô hiệu hóa rollback binary cũ.
3. Đóng nhận job mới; đợi hết phiên/in-flight request hoặc dừng phiên theo maintenance đã thông báo, ghi lại drain evidence. Cấu hình ingress để chuyển hướng và quay lại nhanh, kiểm tra session/persistence.
4. Chạy preflight. Chỉ khi xác minh bổ sung kết quả restore, routing, các khách hàng đang kết nối và CI mới bắt đầu cutover thủ công bằng service manager.
5. Kiểm tra health/API/UI, Runner heartbeat, `capabilities.docker`, nhóm quyền tiến trình, workflow thực thi, error rate; rollback traffic/binary ngay nếu lỗi.
6. Nếu migration phá compatibility, phục hồi database từ backup **đã thử restore**, đồng bộ binary và Runner, xác minh lại toàn bộ rồi mới mở traffic. Xoay Runner token bị lộ trong output chẩn đoán, không ghi token trong report.
7. Chạy certification thực tế qua CLI (ví dụ Codex), ghi riêng phiên bản/exit code/log đã redacted, không tự đánh dấu Certified khi chưa có kết quả model thật.

## Kiểm thử tự động

```bash
node --test webtest/tests/host-native-preflight.test.mjs
bash -n scripts/deploy/host-native-preflight.sh
```

Fixture test giả lập binary/service/`proc` và Docker group không có quyền truy cập production. Chế độ fixture chỉ mở bằng `LOOPFORGE_PREFLIGHT_TEST_MODE=1` và luôn in `TEST FIXTURE ONLY`; **không thể dùng kết quả này làm bằng chứng triển khai thật**.
