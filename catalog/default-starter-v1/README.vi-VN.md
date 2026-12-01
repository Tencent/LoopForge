# Default Starter Templates — candidate v1

Ba mẫu không cần LLM, marketplace, repository hoặc MCP; dữ liệu tổng hợp, không triển khai hoặc sửa source người dùng. Đây là bộ mẫu hướng dẫn làm quen với Engine, không phải Universal Catalog đã chứng nhận. SQL là **ứng viên seed**, chưa được gọi bởi installer, migration hoặc startup. Chỉ áp dụng trên staging cô lập sau review; không áp dụng trên production hay preview đang sử dụng.

| ID | Mục đích | Tiêu chí nghiệm thu |
| --- | --- | --- |
| `generic-starter-artifacts` | Tạo artifact và kiểm chứng bản đã bàn giao | Hai script thành công; artifact `input` chứa `starter fixture v1`; `verification` chứa `artifact verified`. Nếu input thiếu hoặc sai, script không được báo thành công. |
| `generic-starter-approval` | Phê duyệt thủ công và làm lại | `report` tồn tại trước phê duyệt; `finish` chưa chạy; từ chối chạy lại `prepare`, tối đa 2 lần; chỉ sau phê duyệt mới có `completion`. |
| `generic-starter-pipeline` | Pipeline gọi SOP con thật | Có child run thành công và artifact `verification` được import; bước cuối đọc artifact đã chuyển giao và tạo `pipeline-result`. |

## Sử dụng trong staging

1. Dùng platform chứa thay đổi hỗ trợ `AGENTFLOW_ARTIFACT_INPUT_PREFIX`. Tạo DB thử nghiệm, áp dụng schema và public catalog theo hướng dẫn triển khai hiện có.
2. Kiểm tra ba ID chưa tồn tại, sao lưu DB, review SQL. Sau phê duyệt staging, áp dụng `seed-candidate.sql` bằng MySQL client của instance thử nghiệm. `INSERT IGNORE` giữ nguyên bản đã chỉnh sửa; không ghi đè template cũ. Không tự động thêm vào seed mặc định hoặc gọi installer.
3. Chọn project thử nghiệm, không gắn repository, model, MCP hay credential. Chọn mẫu trong danh sách LOOP chung, dùng sandbox Docker chuẩn (hoặc native sandbox được quản trị viên cho phép trong bản sao staging). Bắt đầu run, kiểm tra lịch sử và artifact. Với mẫu approval, thử từ chối một lần rồi phê duyệt. Mẫu pipeline tham chiếu ID SOP con ổn định; giữ SOP con khả dụng.
4. Chỉ gỡ bỏ ba ID do lần cài này tạo sau khi xác nhận không còn project/run/dependency sử dụng và đã có backup. Không tự xóa bản đã chỉnh sửa hoặc dữ liệu của người dùng.

## Contract đường dẫn cho script

Engine cung cấp `AGENTFLOW_ARTIFACT_INPUT_PREFIX` trong shell/Python script (bao gồm script được dispatch qua Runner). Giá trị rỗng khi chạy trong workspace riêng, hoặc prefix đã sanitize của run khi chia sẻ workspace, gồm hậu tố `--`. Đọc artifact bàn giao qua `.agentflow/inputs/${AGENTFLOW_ARTIFACT_INPUT_PREFIX}<source-node-id>/<artifact-name>.<extension>` từ root workspace; không dò toàn bộ thư mục hoặc fallback sang artifact của run cha. Không cấp thêm quyền hoặc thay đổi boundary.

## Kiểm thử và giới hạn

`go test ./internal/engine -run '^TestDefaultStarterTemplate' -count=1 -v` đọc chính payload SQL và chạy Engine thật với native sandbox riêng (chỉ thay profile Docker bằng profile test native). Kiểm tra approval/rework và nested SOP. Đây không phải chứng nhận Docker/production hay Agent/LLM. Tên, mô tả và hướng dẫn mẫu dùng tiếng Việt; ngôn ngữ khác chưa có bản dịch riêng. MySQL 8.4.13 cô lập: kiểm tra 3 row JSON hợp lệ, chạy seed hai lần không trùng, giữ tên do operator chỉnh sửa và byte script mẫu khớp decoder test. Đây là schema subset, chưa phải fresh install/upgrade toàn platform. Cần nghiệm thu Docker, browser, full installation/upgrade, independent review và quyết định release trước khi chuyển SQL vào default seed. Không thay thế 4 generic AI templates hiện có hoặc 32 Roles / 24 SOP / 8 Pipeline draft của Universal Catalog.
