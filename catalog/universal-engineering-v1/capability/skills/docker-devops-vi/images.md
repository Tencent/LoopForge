# Các Bẫy Khi Build Image

## Layer Cache

- `COPY . .` trước `RUN npm install` = cache bị vô hiệu hóa ở mỗi lần thay đổi mã nguồn
- `apt-get update` và `apt-get install` trong các lệnh RUN tách rời = các gói bị lỗi thời (stale) sau vài tuần
- `--no-cache` khi build sẽ xóa TOÀN BỘ cache — không chỉ riêng bước hiện tại
- Cache của một stage không được dùng ở stage khác — multi-stage phải rebuild lại từ đầu

## Multi-Stage

- `--from=builder` bị gõ sai = âm thầm sao chép nhầm stage
- `COPY --from=0` là stage đầu tiên, không phải stage có tên "0"
- Stage không đặt tên + sắp xếp lại thứ tự stage = `--from=N` trỏ đến một stage khác
- Các tệp được sao chép từ stage trước bị mất quyền — hãy sao chép với `--chmod`

## Base Image

- `python:latest` hôm nay ≠ `python:latest` ngày mai — các bản build không thể tái lập
- `alpine` không có glibc = nhiều tệp nhị phân không hoạt động — gây ra các lỗi khó hiểu
- Các image `slim` không có công cụ shell = không thể debug
- Image "latest" có thể là một major version khác — gây ra breaking changes

## COPY vs ADD

- `ADD` với URL có tải xuống nhưng không lưu cache — rebuild = tải lại từ đầu
- `ADD` với .tar.gz sẽ tự động giải nén — dễ gây bất ngờ nếu bạn không lường trước
- `COPY` không mở rộng wildcard giống như shell — `COPY *.json ./` có thể không hoạt động như bạn mong đợi
- `.dockerignore` bị bỏ qua trong các bản build từ xa (docker build - < Dockerfile)

## ARG vs ENV

- `ARG` không khả dụng sau `FROM` — mỗi stage cần phải khai báo lại
- `ARG` có giá trị mặc định + ghi đè bằng giá trị rỗng = sử dụng giá trị mặc định, không phải giá trị rỗng
- `ARG` hiển thị trong `docker history` — không dùng cho secrets
- `ENV` tồn tại ở runtime — `ARG` chỉ có trong lúc build

## Bẫy Dung Lượng

- `rm -rf /var/lib/apt/lists` ở lệnh RUN tách biệt = không thu hồi được dung lượng (do cơ chế layer)
- `npm install --production` sau `npm install` = dev dependencies vẫn còn nằm ở layer trước đó
- `.git` bị sao chép theo = tốn thêm hàng megabyte nếu không có .dockerignore
- Nhiều lệnh `RUN apt-get` = mỗi lệnh tạo thành một layer chứa cache của apt
