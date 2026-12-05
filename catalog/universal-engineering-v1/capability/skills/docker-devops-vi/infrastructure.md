# Các bẫy hạ tầng

## Mạng

- `localhost` trong container là chính container đó, không phải host — hãy dùng `host.docker.internal`
- Cần bind `0.0.0.0` để container có thể truy cập được — `127.0.0.1` chỉ cục bộ trong container
- `-p 5432:5432` không kèm IP = bind tới mọi interface = công khai nếu không có firewall
- Khởi động lại container làm thay đổi IP — hãy dùng network alias, không hardcode IP

## DNS

- DNS mặc định là 127.0.0.11 nội bộ — không dùng /etc/resolv.conf của host
- `--dns` ghi đè hoàn toàn — không phải thêm vào mà là thay thế
- DNS caching trong daemon — các thay đổi DNS bên ngoài mất thời gian để lan truyền
- Container không có network thì không có DNS — ngay cả localhost cũng không phân giải được

## Volumes

- Volume ẩn danh (`VOLUME` trong Dockerfile) tích tụ không giới hạn — không bao giờ tự động bị xóa
- `docker system prune` KHÔNG xóa volume — cần chỉ định rõ `--volumes`
- Quyền của bind mount: user trong container so với user trên host — không khớp = permission denied
- NFS volume có độ trễ = hiệu năng cực tệ — đặc biệt là với node_modules

## Storage Driver

- `overlay2` là mặc định nhưng overlayfs trên kernel cũ = phát sinh các bug tinh vi
- Storage driver khác nhau giữa dev/prod = hành vi khác nhau
- Log không giới hạn sẽ phình to vô hạn — hãy dùng `--log-opt max-size=10m`
- `/var/lib/docker` bị đầy = daemon bị treo — giám sát là thiết yếu

## Tài nguyên

- Không có giới hạn `--memory` = container có thể dùng hết toàn bộ RAM và kích hoạt OOM killer
- `--memory` không có `--memory-swap` = swap = 2x memory — mức này có thể rất lớn
- `--cpus=0.5` là giới hạn, không phải đặt trước — các container khác vẫn có thể dùng
- Java trong container không có `-XX:+UseContainerSupport` sẽ không nhận đúng giới hạn

## Bảo mật

- `--privileged` vô hiệu hóa TOÀN BỘ bảo mật — hầu như không bao giờ cần thiết
- `--cap-add` phân quyền chi tiết tốt hơn privileged — chỉ cấp đúng những gì bạn cần
- Quyền root trong container có thể chính là root trên host — dùng user namespace để tránh
- Secret trong biến môi trường có thể bị nhìn thấy qua `docker inspect` — hãy dùng secrets/mounts
