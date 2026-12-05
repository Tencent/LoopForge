# Bẫy bảo mật

## Người dùng

- Container mặc định chạy với quyền root — các công cụ quét bảo mật sẽ gắn cờ cảnh báo
- Chỉ thị `USER` sau `RUN` cần quyền root = build thất bại
- User trong container có UID 1000 = có thể trùng với một user khác trên host — dễ gây nhầm lẫn
- `--user` lúc runtime ghi đè USER trong Dockerfile — nhưng quyền tệp vẫn giữ nguyên

## Secrets

- `ENV SECRET=x` hiển thị rõ trong `docker history` và `docker inspect`
- `ARG` dùng cho secrets cũng hiển thị trong history — không an toàn
- `COPY secrets.txt` bị ghi cứng (baked) vào layer — dù bạn có xóa sau đó thì vẫn còn trong layer trước đó
- `--env-file` an toàn lúc runtime nhưng tệp phải được bảo vệ trên host

## BuildKit Secrets

- `RUN --mount=type=secret` không khả dụng nếu không có DOCKER_BUILDKIT=1
- Secret mount chỉ khả dụng trong lệnh RUN đó — không được lưu giữ lại
- Secret ID phải khớp chính xác — gõ sai = build thất bại mà không có thông báo rõ ràng
- Secret không khả dụng trong các stage không mount tường minh

## Quét Image

- Các lỗ hổng bảo mật trong base image bị kế thừa — hãy cập nhật base thường xuyên
- Chỉ scan trong CI mà không scan trên registry = các image có lỗ hổng vẫn chạy ở production
- CVE đã "fixed" trong package nhưng base image chưa cập nhật = vẫn còn lỗ hổng
- Distroless image khó scan hơn — ít CVE được báo cáo hơn, chứ không phải ít lỗi hơn

## Runtime

- `--privileged` = quyền truy cập đầy đủ vào thiết bị host, kernel module, v.v.
- `--cap-add SYS_ADMIN` gần như tệ ngang với privileged — cần tránh
- `-v /:/host` mount thư mục root của host = coi như xong (game over) nếu container bị xâm nhập
- `--pid=host` cho phép xem/kill các tiến trình của host từ bên trong container

## Mạng

- Container trong bridge network có thể truy cập metadata service (169.254.x.x)
- Nếu không có `--network=none`, container mặc định có quyền truy cập mạng
- Publish port mà không có firewall = công khai ra internet
- Container có thể gửi request tới các container khác trong cùng network — không có sự cô lập

## Chuỗi cung ứng

- Base image từ registry công khai có thể chứa mã độc — hãy xác minh publisher
- Tag `latest` có thể bị chiếm quyền (hijack) — hãy dùng digest cho các image quan trọng
- Các dependency tải về khi build có thể thay đổi — dùng lock file + verified mirror
