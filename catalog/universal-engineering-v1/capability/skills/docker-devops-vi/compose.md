# Các bẫy thường gặp trong Compose

## depends_on

- `depends_on: [db]` chỉ chờ CONTAINER khởi động — không chờ dịch vụ sẵn sàng (ready)
- `condition: service_healthy` yêu cầu phải định nghĩa healthcheck — thiếu nó sẽ lỗi âm thầm
- Phụ thuộc vòng (circular dependency) không báo lỗi — compose sẽ cố phân giải và có thể lỗi ngẫu nhiên
- depends_on không ảnh hưởng đến `docker compose run` — các dịch vụ phụ thuộc không được khởi động

## Biến môi trường

- `.env` phải nằm cùng cấp với `docker-compose.yml` — đặt trong thư mục con sẽ không được đọc
- `${VAR}` chưa được định nghĩa = chuỗi rỗng, không báo lỗi — gây ra lỗi âm thầm
- `${VAR:-default}` chỉ áp dụng khi VAR chưa được định nghĩa — VAR="" dùng chuỗi rỗng, không dùng giá trị mặc định
- `env_file` không chấp nhận cú pháp export — `export VAR=x` sẽ bị lỗi

## Volumes

- Mount volume đè lên thư mục đã có tệp = các tệp trong container biến mất
- Bind mount từ thư mục trống trên host = thư mục trong container bị trống
- `./path` tính tương đối theo tệp compose, không phải theo thư mục làm việc hiện tại (cwd)
- Named volume lần đầu tiên sẽ sao chép nội dung từ container — các lần sau thì không

## Mạng (Networks)

- Mạng bridge mặc định không có DNS giữa các container — tên sẽ không phân giải được
- Tên container ≠ tên service — hãy dùng tên service cho DNS
- `network_mode: host` vô hiệu hóa toàn bộ mạng của compose — không chỉ riêng container đó
- Mạng external không được tự động tạo — mạng này phải tồn tại trước

## Build

- `build: .` dùng Dockerfile, `build: { dockerfile: X }` dùng cho tên tệp khác
- Toàn bộ build context được gửi tới daemon — thư mục lớn = build chậm
- `image:` + `build:` đi cùng nhau = build và gắn tag theo tên đó
- Cache build mặc định không được chia sẻ giữa các compose project khác nhau

## Healthcheck

- Healthcheck trong compose sẽ ghi đè cấu hình trong Dockerfile
- `start_period` không tính vào số lần thử lại (retries) — bỏ qua lỗi trong N giây đầu tiên
- `test: ["CMD", "curl", ...]` — CMD chạy qua exec, CMD-SHELL chạy qua shell
- Exit code 0 = healthy, 1 = unhealthy, 2 = dành riêng (không sử dụng)
