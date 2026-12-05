# Vận hành LoopForge Local, Multi-Runner & Nhiều tài khoản Antigravity (`agy`)

Tài liệu ghi lại toàn bộ cấu hình thực chiến đã kiểm chứng khi chạy fork `LoopForge` trên Windows (không bật WSL 2 / Hyper-V), bật native sandbox `bubblewrap` trên Ubuntu 24.04 và vận hành nhiều tài khoản Antigravity (`agy`) song song qua các máy thực thi (`agentflow-runner`).

---

## 1. Triển khai trên Windows không bật WSL 2 / Hyper-V

Khi máy Windows cần tắt Hyper-V / VBS (ví dụ giữ Intel VT-x thuần cho giả lập Android như LDPlayer), không dùng Docker Desktop (vốn đòi `VirtualMachinePlatform` / WSL 2), hãy chạy LoopForge trong **VMware Workstation Pro + VM Ubuntu 24.04**:

```powershell
# Tắt hẳn Hypervisor trên Windows để không xung đột với giả lập VT-x
bcdedit /set hypervisorlaunchtype off
```

Trong VM Ubuntu 24.04 (`192.168.237.128`), build đúng mã nguồn fork thay vì kéo image release gốc (`ghcr.io/tencent/loopforge:...`):

```bash
cd ~/LoopForge
# Bỏ qua sidecar trình duyệt và gói CodeBuddy mặc định nếu chỉ dùng Antigravity / các CLI khác
LOOPFORGE_YES=1 AGENTFLOW_BROWSER=off CODEBUDDY_PACKAGE= bash ./start.sh dev
```

Mở cổng `8090` từ VM về `localhost:8090` trên Windows qua SSH port-forward:

```powershell
ssh -i "C:\Users\musas\.gemini\antigravity\scratch\loopforge-vm\id_ed25519" `
  -N -L 0.0.0.0:8090:127.0.0.1:8090 ubuntu@192.168.237.128
```

---

## 2. Sửa lỗi `bubblewrap` (`native_sandbox_available = 0`) trên Ubuntu 24.04

Ubuntu 24.04 mặc định chặn unprivileged user namespaces qua AppArmor, khiến `bwrap --ro-bind / / true` lỗi `bwrap: setting up uid map: Permission denied` và Runner báo `native_sandbox_available = 0`.

Khắc phục vĩnh viễn trên host Ubuntu chạy Runner:

```bash
echo 'kernel.apparmor_restrict_unprivileged_userns=0' | sudo tee /etc/sysctl.d/99-loopforge-bwrap.conf
sudo sysctl -w kernel.apparmor_restrict_unprivileged_userns=0
bwrap --ro-bind / / true && echo "BWRAP_OK"
```

Sau khi bật, khởi động lại các service `agentflow-runner` để nền tảng nhận `native_sandbox_available = 1`.

---

## 3. Cài đặt Antigravity CLI (`agy`) chính chủ trên Linux x64

Manifest phát hành chính chủ (đã cấu hình trong `internal/managedcli/vendor.go`):

- Manifest URL: `https://antigravity-cli-auto-updater-974169037036.us-central1.run.app/manifests/linux_amd64.json`
- Lưu ý: Archive giải nén ra binary tên **`antigravity`** (không phải `agy`), cần symlink về `/usr/local/bin/agy` và xác thực SHA-512 từ manifest trước khi dùng.

```bash
python3 - <<'PY'
import json, urllib.request, hashlib, tarfile, os, shutil
m = json.loads(urllib.request.urlopen(
    "https://antigravity-cli-auto-updater-974169037036.us-central1.run.app/manifests/linux_amd64.json",
    timeout=15
).read().decode())
tmp = "/tmp/agy.tar.gz"
urllib.request.urlretrieve(m["url"], tmp)
h = hashlib.sha512(open(tmp, "rb").read()).hexdigest()
assert h.lower() == m["sha512"].lower()
shutil.rmtree("/tmp/agy_unpack", ignore_errors=True)
os.makedirs("/tmp/agy_unpack", exist_ok=True)
with tarfile.open(tmp, "r:gz") as tf:
    tf.extractall("/tmp/agy_unpack")
PY
sudo rm -rf /opt/agy && sudo mkdir -p /opt/agy
sudo cp -a /tmp/agy_unpack/. /opt/agy/
sudo chmod +x /opt/agy/antigravity
sudo ln -sf /opt/agy/antigravity /usr/local/bin/agy
sudo ln -sf /opt/agy/antigravity /usr/local/bin/antigravity
rm -rf /tmp/agy.tar.gz /tmp/agy_unpack
agy --version
```

---

## 4. Chạy nhiều tài khoản Antigravity (`agy`) song song trên 1 máy Linux

Theo thiết kế trong `internal/runtime/runner_login_antigravity.go`:
- Mỗi `agentflow-runner` khóa chặt vào **1 danh tính tài khoản Antigravity** (`verifyAntigravityRefreshIdentity` từ chối nếu refresh trả về email/subject khác).
- Khi chạy trên Linux với `DBUS_SESSION_BUS_ADDRESS=""` (không dùng keyring chung của desktop), Runner đọc và lưu OAuth token theo file:
  `$HOME/.gemini/antigravity-cli/antigravity-oauth-token`.

Vì vậy, để chạy `N` tài khoản Antigravity đồng thời (ví dụ 5 máy `agy-acc-1` → `agy-acc-5`, mỗi máy `-concurrency 4` = 20 sandbox song song), chỉ cần chạy `N` service `systemd` độc lập với `HOME`, `-state`, `-workspace` và `-name` tách riêng:

```ini
# /etc/systemd/system/loopforge-runner-agy-1.service
[Unit]
Description=LoopForge Execution Machine agy-acc-1
After=network-online.target docker.service
Wants=network-online.target

[Service]
Type=simple
User=ubuntu
Group=docker
Environment=HOME=/home/ubuntu/agy-profiles/acc1
Environment=DBUS_SESSION_BUS_ADDRESS=
Environment=PATH=/usr/local/sbin:/usr/local/bin:/usr/sbin:/usr/bin:/sbin:/bin
Environment=AGENTFLOW_RUNNER_BINARY=/usr/local/bin/agentflow-runner
Environment=AGENTFLOW_GATE_MCP_BINARY=/usr/local/bin/agentflow-gate-mcp
WorkingDirectory=/home/ubuntu/agy-profiles/acc1
ExecStart=/usr/local/bin/agentflow-runner -server http://127.0.0.1:8090 -token <BIND_TOKEN> -name agy-acc-1 -state /home/ubuntu/agy-profiles/acc1/state.json -workspace /home/ubuntu/agy-profiles/acc1/workspace -concurrency 4 -labels agy,acc1 -auto-update=false
Restart=always
RestartSec=5

[Install]
WantedBy=multi-user.target
```

### Đăng nhập OAuth cho từng profile

Có 2 cách đăng nhập vào đúng hồ sơ `$HOME` của từng Runner (`acc1`..`acc5`):

1. **Qua giao diện Web trên `#/runners` (khuyến nghị, có kiểm soát)**:
   - Tại thẻ Runner (khi đang `online` và thuộc quyền sở hữu của bạn), bấm nút **`⋯`** trên dòng runtime (`Antigravity`, `Claude Code`, `Codex`, `CodeBuddy`, `Grok Build`, `OpenCode`) → chọn **`Đăng nhập CLI trên web`** (hoặc **`Đăng nhập OAuth trên web`** với Grok).
   - Hệ thống mở modal tương tác PTY qua `POST /api/runners/:id/cli-login`, chỉ chạy **đúng lệnh đăng nhập trong whitelist** gắn đúng `HOME` của Runner đó (tuyệt đối không mở shell host tự do), tự tách liên kết OAuth (`https://...`) để bấm mở trình duyệt và cho gửi mã/URL callback hoặc `/exit`. Khi đóng phiên, Runner tự làm mới danh sách runtime và heartbeat.

2. **Trực tiếp trên máy chủ Runner (`agy` không có subcommand `login`)**:

   `agy` v1.5.25 đăng nhập bằng chế độ CLI tương tác (`agy`), truyền `SSH_CONNECTION="local"` và `DBUS_SESSION_BUS_ADDRESS=""` để ép lưu token vào đúng file dưới `$HOME`:

   ```bash
   HOME=/home/ubuntu/agy-profiles/acc1 DBUS_SESSION_BUS_ADDRESS="" SSH_CONNECTION="local" agy
   # Hoàn tất OAuth trên trình duyệt -> gõ /exit hoặc Ctrl+C -> restart service:
   sudo systemctl restart loopforge-runner-agy-1.service
   ```

   Hoặc dùng script bọc `/usr/local/bin/agy-login-profile <1..5>` đã cài sẵn trong VM.

---

## 5. Lưu ý sử dụng trong Chat workbench (`#/collaboration`)

1. **Đặt máy mặc định cá nhân**: Tại `#/runners`, bấm **Đặt làm mặc định cá nhân** trên `agy-acc-1` (hoặc chọn thủ công máy thực thi trong thanh composer) và giữ chế độ xác thực Antigravity là **Đăng nhập tài khoản** (`authMode: local`) — không cần nhập API key ở `Cài đặt cá nhân`.
2. **Phạm vi dự án (`Dự án trải nghiệm LoopForge` chặn runner cá nhân)**:
   - Khi ô dự án ở Chat đang chọn `Dự án trải nghiệm LoopForge` (`projectId=welcome`), toàn bộ runner cá nhân trả về `canUseInConversation: false` do không có quyền chia sẻ vào dự án mẫu, khiến giao diện ẩn danh sách máy thực thi và báo `Thêm trình thực thi để bắt đầu trò chuyện`.
   - Hãy chuyển ô dự án sang **`Trò chuyện cá nhân`**, hoặc tạo/tham gia một dự án bạn có quyền ghi rồi chia sẻ máy trong phần **Dự án được chia sẻ** (**Dùng trong dự án này**).

---

## 6. Seed mặc định toàn bộ Universal Engineering Pack v1 (`108` tài nguyên & 20 skill đa tệp)

Bộ `108` tài nguyên chuẩn hóa (`24` rules, `20` core skills gồm `350` tệp từ gói `promptatlas-all-20-skills-vi`, `32` roles, `24` SOPs, `8` pipelines) trong `catalog/universal-engineering-v1` được tạo thành file seed idempotent `migrations/seed/003_universal_engineering_v1.sql` bằng:

```bash
python3 scripts/generate-uec-seed.py
node catalog/universal-engineering-v1/tests/validate.mjs
python3 -m unittest discover -s catalog/universal-engineering-v1 -p "test_export.py"
node --test catalog/universal-engineering-v1/tests/*.test.mjs
```

Các thuộc tính được thiết lập để dùng chung xuyên mọi dự án (kể cả dự án mới tạo):
- `rules`, `skills` (+ bảng `skill_files` nạp đầy đủ `350` tệp con với nội dung và `sha256` khớp `fileRefs`), `agents` (roles): đều bật `shared: true`, không gắn `projectId` riêng; role giữ trống `executorId`/`model` để tự nhận executor của người chạy hoặc runner của dự án.
- `workflows` (24 SOP + 8 Pipeline): bật `shared: true`, `generic: true`, `status: "published"`, `version: 1`, `revision: 1`, `publishedRevision: 1`, `sandboxProfileId: "generic-docker"`.
- **Nạp lại khi nâng cấp từ bộ 18 skill `lf-*` cũ trên MySQL đã khởi tạo**: Vì `003_universal_engineering_v1.sql` dùng `INSERT IGNORE` (để bảo toàn chỉnh sửa tay nếu có), khi thay đổi bộ skill/role mặc định cần xoá các bản ghi mặc định cũ trước rồi nạp lại:

```bash
MYSQL_CID=$(docker compose ps -q mysql)
docker exec -i "$MYSQL_CID" sh -c 'MYSQL_PWD="$MYSQL_ROOT_PASSWORD" mysql -u root "${MYSQL_DATABASE:-agentflow}"' <<'SQL'
DELETE FROM skill_files WHERE skill_id LIKE 'lf-%';
DELETE FROM skills WHERE id LIKE 'lf-%';
DELETE FROM agents WHERE id LIKE 'lf-role-%';
SQL
docker exec -i "$MYSQL_CID" sh -c 'MYSQL_PWD="$MYSQL_ROOT_PASSWORD" mysql -u root "${MYSQL_DATABASE:-agentflow}"' < migrations/seed/003_universal_engineering_v1.sql
docker compose restart platform
```

- **Lưu ý runtime trong sandbox Runner**: Trong VM Ubuntu 24.04, Python ở host là `3.12.3`, nhưng bên trong `bubblewrap` / môi trường thực thi container `generic-docker` dùng `/usr/bin/python3` là **Python `3.11.2`** (`SQLite 3.40.1`). Khi chạy tác vụ Python trong workflow, nên bám chuẩn Python `3.11+` stdlib hoặc đóng gói phụ thuộc rõ ràng trong repo/sandbox.

---

## 7. Kết quả kiểm chứng E2E & các lỗi nhỏ còn tồn đọng

### Đã kiểm chứng hoàn tất End-to-End (dự án nhỏ thực tế)
- **Lượt chạy `run-1796463272776589216` (`lf-sop-backend-delivery` — *Phát triển dịch vụ máy chủ*)** trên project `UEC Live Test`, dùng task workspace và runner `agy-acc-1`:
  - Lưu đúng `828` ký tự đầu vào từ `#runInput` vào `runs.input`.
  - Chạy trọn vẹn **`8 / 8` bước (`100% hoàn tất`, `0` lỗi, `0` retry)**: `business-analyst` (`lf-requirements.md`, `47,765` bytes) → `api-architect` (`lf-api-contract.md`, `57,794` bytes) → Gate `approve-plan` → `backend-engineer` (`app.py` + `test_app.py`, `lf-backend-report.md`) → `senior-code-reviewer` (`lf-code-review.md`) → `test-automation-engineer` (mở rộng lên `37` test, `lf-test-report.md`) → `security-auditor` (`lf-security-review.md`) → Gate `accept` (**`10` artifact snapshots**).
  - Kiểm chứng lại trực tiếp trong `/home/ubuntu/agy-profiles/acc1/workspace/runs/run-1796463272776589216/workspace` bằng `python3 -m unittest -v test_app.py`: **`37/37` test đạt trong `2.517s`**.

### Các lỗi phát hiện qua Live Test đã được khắc phục
- **Nút `Kiểm thử` (`POST /api/runners/runtimes/test`) trên runtime `Antigravity`**: Đã sửa bằng cách bỏ `--model default` khi gọi `agy` ở chế độ tài khoản cục bộ (`internal/httpapi/assistant.go`) và bổ sung đơn vị test `TestRunnerCLITestAntigravityOmitsDefaultModel`.
- **Chuỗi chưa Việt hóa ở chế độ `VI` & lỗi hiển thị UI**: Đã bổ sung Việt hóa cho các chuỗi còn sót trên toàn bộ màn hình chính (`Workspace root`, `Shared projects`, `Worker 日志` -> `Nhật ký worker`, `Project default LOOP`, `Run requirements`, `Pre-run configuration check passed...`, `Execution location · Platform server`, `Send back to ...`, `Report an issue`, `Pin as regression sample`, cùng 7 thông báo lỗi từ `runner_runtime_check.go`), bỏ mũi tên kép trên select xác thực Runner và tránh chồng chữ badge sản phẩm trên sơ đồ bước.
- **Dọn tiến trình Web CLI Login Modal**: Đã vá race condition khi đóng modal trong lúc `open` chưa trả về (`web/app/runners.js`) và gửi `SIGKILL` trực tiếp cả PID lẫn `-PGID` trong `TerminalPool.stop()` (`internal/runtime/workspace_terminal.go`).
