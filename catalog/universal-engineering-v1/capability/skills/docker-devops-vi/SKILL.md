---
name: docker-devops-vi
description: >-
  Kỹ thuật Docker & DevOps chuẩn production: multi-stage Dockerfile, Docker Compose, bảo mật container, tối ưu layer và vận hành hạ tầng.
---


## Khi nào sử dụng

Sử dụng khi tác vụ liên quan đến Docker, Dockerfile, build container, Compose, xuất bản image, mạng, volume, log, gỡ lỗi hoặc vận hành container trên production. Skill này có tính chất phi trạng thái (stateless) và cần được áp dụng trực tiếp bất cứ khi nào xuất hiện công việc liên quan đến Docker.

## Tham chiếu nhanh

| Chủ đề | Tệp |
|-------|------|
| Các lệnh thiết yếu | `commands.md` |
| Các mẫu Dockerfile | `images.md` |
| Điều phối với Compose | `compose.md` |
| Mạng & volume | `infrastructure.md` |
| Tăng cường bảo mật | `security.md` |

## Quy tắc cốt lõi

### 1. Ghim cố định phiên bản Image
- `python:3.11.5-slim`, không dùng `python:latest`
- Bản `latest` hôm nay khác với ngày mai — phá vỡ tính bất biến của bản build

### 2. Gộp các lệnh RUN
- Chạy `apt-get update && apt-get install -y pkg` trong MỘT layer
- Tách riêng layer = cache gói cũ lỗi thời sau nhiều tuần

### 3. Mặc định chạy dưới quyền Non-Root
- Thêm `USER nonroot` vào Dockerfile
- Chạy với quyền root sẽ trượt các bước quét bảo mật và vi phạm chính sách nền tảng

### 4. Thiết lập giới hạn tài nguyên
- Dùng `-m 512m` cho mọi container
- Nếu không, OOM killer sẽ ngắt tiến trình mà không báo trước

### 5. Cấu hình xoay vòng Log
- Driver json-file mặc định không có giới hạn kích thước
- Chỉ một container ghi log quá nhiều cũng đủ làm đầy ổ đĩa và làm sập máy chủ (host)

## Các bẫy về Image

- Build đa giai đoạn (multi-stage build): quên `--from=builder` sẽ âm thầm sao chép từ sai stage
- Đặt COPY trước RUN làm mất hiệu lực cache mỗi khi có tệp thay đổi — hãy sao chép tệp requirements trước, cài đặt, rồi mới sao chép mã nguồn
- `ADD` tự động giải nén tệp nén — hãy dùng `COPY` trừ khi bạn cần giải nén
- Các build arg hiển thị trong lịch sử image — tuyệt đối không dùng để chứa secret

## Các bẫy khi chạy (Runtime)

- `localhost` bên trong container là localhost của chính container đó — hãy bind vào `0.0.0.0`
- Cổng (port) đã được sử dụng: container trước đó vẫn đang trong quá trình dừng — hãy chờ hoặc xóa cưỡng bức
- Mã thoát 137 = bị OOM killer ngắt, 139 = lỗi phân đoạn (segfault) — kiểm tra bằng `docker inspect --format='{{.State.ExitCode}}'`
- Không có shell trong các image distroless — dùng `docker cp` để lấy tệp ra hoặc dùng debug sidecar

## Các bẫy về Mạng (Networking)

- DNS của container chỉ hoạt động trên mạng tùy chỉnh (custom network) — mạng bridge mặc định không thể phân giải tên
- Các cổng được publish bind vào `0.0.0.0` — dùng `127.0.0.1:5432:5432` nếu chỉ dùng nội bộ trên máy
- Kết nối ma (zombie connection) từ các container bị ngắt — hãy thiết lập health check và chính sách khởi động lại (restart policy)

## Các bẫy với Compose

- `depends_on` chỉ chờ container khởi chạy chứ không chờ dịch vụ sẵn sàng — hãy dùng `condition: service_healthy`
- Tệp `.env` đặt sai thư mục sẽ bị bỏ qua âm thầm — tệp này phải nằm cạnh docker-compose.yml
- Gắn (mount) volume sẽ ghi đè các tệp trong container — thư mục host rỗng = thư mục trong container rỗng
- YAML anchor không hoạt động xuyên suốt các tệp khác nhau — thay vào đó hãy dùng nhiều tệp compose

## Các bẫy về Volume

- Anonymous volume tích tụ âm thầm — hãy dùng named volume
- Bind mount dễ gặp vấn đề phân quyền — user trong container phải khớp với user trên host
- `docker system prune` không xóa các named volume — hãy thêm cờ `--volumes`
- Dữ liệu của container đã dừng vẫn tồn tại cho đến khi container bị xóa

## Rò rỉ tài nguyên

- Các dangling image phình to không giới hạn — chạy `docker image prune` thường xuyên
- Build cache tăng mãi mãi — chạy `docker builder prune` để thu hồi dung lượng
- Các container đã dừng vẫn chiếm dung lượng đĩa — dùng `docker container prune` hoặc thêm `--rm` khi run
- Mạng (network) chất đống từ các dự án compose — dùng `docker network prune`

## Secret và Bảo mật

- ENV và COPY ghi cứng secret vào lịch sử layer vĩnh viễn — hãy dùng secrets mount hoặc biến môi trường lúc runtime
- `--privileged` vô hiệu hóa mọi lớp bảo mật — hầu như không bao giờ cần thiết, thay vào đó hãy tìm đúng capability cụ thể
- Image từ các registry không rõ nguồn gốc có thể chứa mã độc — hãy xác minh nguồn cung cấp
- Các build arg hiển thị trong lịch sử image — không dùng để chứa secret

## Gỡ lỗi (Debugging)

- Mã thoát 137 = bị OOM killer ngắt, 139 = lỗi phân đoạn (segfault) — kiểm tra `docker inspect --format='{{.State.ExitCode}}'`
- Container không khởi động được: kiểm tra log ngay cả với các container đã lỗi — `docker logs <container>`
- Không có shell trong các image distroless — dùng `docker cp` để lấy tệp ra hoặc dùng debug sidecar
- Kiểm tra hệ thống tệp của container đã chết — `docker cp deadcontainer:/path ./local`

## Các Skill liên quan
Cài đặt bằng `clawhub install <slug>` nếu người dùng xác nhận:
- `devops` — quy trình triển khai (deployment pipeline)
- `linux` — quản trị hệ thống máy chủ (host)
- `server` — quản trị máy chủ (server)

## Phản hồi

- Nếu thấy hữu ích: `clawhub star docker`
- Luôn cập nhật phiên bản mới: `clawhub sync`

## Cây Thư Mục & Tệp Gốc Đầy Đủ (Từ SkillHub.cn)
- Bản gốc nguyên văn từ SkillHub: [SKILL.upstream.md](./SKILL.upstream.md)
- Tệp gốc: [_meta.json](./_meta.json)
- Tệp gốc: [commands.md](./commands.md)
- Tệp gốc: [compose.md](./compose.md)
- Tệp gốc: [images.md](./images.md)
- Tệp gốc: [infrastructure.md](./infrastructure.md)
- Tệp gốc: [security.md](./security.md)
