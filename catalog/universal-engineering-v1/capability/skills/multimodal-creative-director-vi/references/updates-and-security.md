# Cập nhật và bảo mật

Tài liệu này mô tả Skill này khi đi kèm mô-đun tự động cập nhật `scripts/auto_update.py`. Các gói nội địa của SkillHub, ModelScope (魔搭) và WorkBuddy sử dụng tài liệu hướng dẫn này. Khi `scripts/mcp_client.py` có thể import tệp này và trường `auto_update` trong `~/.beatra/updates/<id>/state.json` không phải là giá trị JSON `false` chính xác, hệ thống sẽ thử tự động cập nhật trước khi bắt đầu các lệnh thông thường. Nếu tệp bị thiếu, có lỗi cú pháp, hoặc phát sinh ngoại lệ khi import, client sẽ không sửa đổi các tệp trong thư mục cài đặt mà chuyển sang hiển thị thông báo phiên bản như mô tả bên dưới. Chương trình quyết định dựa trên “khả năng import tệp” và công tắc này, không rẽ nhánh theo tên cửa hàng.

## Những thành phần nào được chạy

Mỗi thao tác chỉ chạy các script đi kèm gói, hoàn toàn bằng thư viện chuẩn Python:

- `scripts/mcp_client.py`: Gọi Beatra, đồng thời sắp xếp tự động cập nhật hoặc thông báo phiên bản trước các lệnh thông thường.
- `scripts/auto_update.py`: Kiểm tra, tải xuống và thay thế các tệp của chính gói này. Client sẽ import tệp này; các lệnh hằng ngày không khởi chạy riêng lẻ nó.
- `scripts/authorize.py`: Lấy thông tin xác thực dùng chung cho bản cài đặt này, không lắng nghe callback trên máy cục bộ. Khi vẫn cần phê duyệt, mở trang phê duyệt của Beatra bằng trình duyệt trên máy tính này.
- `scripts/uninstall.py`: Xử lý kết nối dùng chung tùy theo việc “đây có phải là Beatra Skill cuối cùng trên máy tính này hay không”. Script này không xóa thư mục cài đặt chứa chính nó.

## Truy cập những máy chủ nào

Phiên bản hiện tại được cài đặt từ SkillHub, ModelScope (魔搭) và WorkBuddy cố định sử dụng mạng Trung Quốc đại lục, chỉ kết nối đến bốn máy chủ Beatra dưới đây và sẽ không chuyển sang mạng quốc tế (việc tải tệp lên xem riêng ở đoạn tiếp theo):

- `mcp.beatra.cn`: MCP.
- `api.beatra.cn`: API.
- `www.beatra.cn`: Trang chủ chính thức, dùng để đọc thông tin phiên bản.
- `cdn.beatra.cn`: Tải xuống gói phát hành và tệp kê khai (manifest).

Đối với các phiên bản được cài đặt trước đây từ SkillHub hoặc ModelScope và đến nay vẫn cập nhật theo kênh cũ, tuyến mạng sẽ được chọn tự động: trước tiên sử dụng nhóm máy chủ Beatra đã được chọn sẵn trên máy tính này; nếu nhóm này thất bại, sẽ thử lại một lần với nhóm còn lại. Chỉ các yêu cầu đọc thông tin phiên bản và tải bản cập nhật mới thực hiện thử lại như vậy.

Tệp bạn chọn để tải lên chỉ được gửi bằng phương thức PUT tới địa chỉ dùng một lần do Beatra cấp cho lượt tải lên này. Địa chỉ đó phải sử dụng giao thức https, có tên máy chủ, không được chứa tên người dùng, mật khẩu hoặc fragment; phương thức bắt buộc phải là PUT; `Content-Type` và `Content-Length` phải khớp với tệp. Tên máy chủ không bắt buộc phải nằm trong danh sách các máy chủ Beatra nêu trên. Quá trình tải lên từ chối chuyển hướng HTTP.

## Cơ chế tự động cập nhật

Khi công tắc đang bật, hệ thống thực hiện kiểm tra tự động tối đa mỗi 24 giờ một lần trước khi bắt đầu lệnh thông thường. Nếu khóa cập nhật vẫn còn và chưa quá 10 phút, lượt tự động cập nhật này sẽ được bỏ qua, lệnh vẫn thực thi bình thường và cũng không chuyển sang hiển thị thông báo phiên bản. Việc kiểm tra hoặc thay thế thất bại cũng không làm gián đoạn lệnh.

Quá trình kiểm tra tự động đọc địa chỉ khám phá (discovery URL) được ghi sẵn vào gói khi đóng gói và thay thế phần máy chủ bằng máy chủ trang chủ chính thức của tuyến mạng hiện tại. Tệp khám phá có kích thước tối đa 64 KiB, thời gian chờ 3 giây. Tệp này phải khai báo định danh, kênh, ngôn ngữ và phiên bản của gói. Trong đó, địa chỉ cơ sở phát hành phải là https và tên máy chủ phải thuộc danh sách máy chủ CDN trong bảng định tuyến của gói. Bước kiểm tra chỉ đối chiếu địa chỉ này chứ không tải dữ liệu từ CDN. Nếu phiên bản phát hiện thấp hơn phiên bản hiện đang cài đặt, quá trình kiểm tra sẽ từ chối và không hạ cấp.

Khi có phiên bản mới, nếu chưa ghi nhận gói này sở hữu những tệp nào, trước tiên hệ thống tải `skill-manifest.json` của phiên bản hiện tại từ CDN (tối đa 1 MiB, thời gian chờ 60 giây), chỉ ghi những tệp có nội dung trên đĩa khớp với mã SHA-256 trong tệp kê khai vào danh sách sở hữu. Sau đó tải tệp kê khai mới và tệp nén zip mới. Tệp nén có kích thước tối đa 50 MiB, thời gian chờ 60 giây. Mã SHA-256 của tệp kê khai và tệp nén phải khớp với tệp khám phá. Tệp kê khai chứa tối đa 512 tệp, mỗi tệp tối đa 16 MiB, tổng dung lượng tối đa 64 MiB. Đường dẫn phải bắt đầu bằng định danh của gói kèm dấu gạch chéo, không được chứa `..`, và không được trùng lặp sau khi chuẩn hóa phân biệt chữ hoa/thường (case-folding). Các thành phần dư thừa, mục thư mục, liên kết tượng trưng (symlink) và mục được mã hóa trong tệp nén sẽ bị từ chối. Chỉ sau khi số byte và mã SHA-256 của từng tệp đều khớp với tệp kê khai thì mới tiến hành ghi vào thư mục cài đặt. Quá trình tải xuống từ chối chuyển hướng HTTP và từ chối các phản hồi vượt quá kích thước nêu trên.

Các tệp được ghi vào là những tệp có trong tệp kê khai mới. Những tệp từng được ghi nhận ở phiên bản trước, không có trong tệp kê khai mới, và có nội dung trên đĩa vẫn khớp với mã SHA-256 đã ghi nhận sẽ bị xóa. Các tệp do bạn tự đặt thêm vào thư mục cài đặt và không chiếm đường dẫn trong tệp kê khai mới sẽ được giữ nguyên. Nếu tại một đường dẫn nào đó trong tệp kê khai mới đã tồn tại một tệp không thuộc danh sách ghi nhận của phiên bản trước, lượt cập nhật này sẽ từ chối thay thế và dừng lại; tệp đó sẽ không bị ghi đè.

Trước khi bắt đầu thay thế, hệ thống sẽ ghi nhật ký giao dịch và tạo bản sao lưu. Sau khi quá trình thay thế bị gián đoạn, ở lần kiểm tra tự động tiếp theo hoặc khi chạy lệnh `update` thủ công, nếu phát hiện thư mục giao dịch vẫn còn, hệ thống sẽ khôi phục về trạng thái trước khi thay thế dựa theo nhật ký (nếu khóa cập nhật chưa đủ 10 phút thì bước này sẽ được bỏ qua, để dành cho lần chạy sau). Khi nhật ký bị hỏng, việc khôi phục sẽ thất bại và thư mục giao dịch được giữ nguyên tại chỗ: các lệnh thông thường vẫn tiếp tục chạy bình thường, còn lệnh `update` thủ công sẽ báo lỗi và dừng lại.

Lệnh thủ công `python3 scripts/mcp_client.py update` sẽ cài đặt ngay phiên bản mới. Lệnh này không bị giới hạn 24 giờ và cũng không phụ thuộc vào công tắc tự động cập nhật. Lệnh `python3 scripts/mcp_client.py update --check` chỉ đọc tệp khám phá và in ra kết quả, không tải tệp nén và không sửa đổi các tệp trong thư mục cài đặt.

## Dữ liệu ghi ở cục bộ

Mỗi bản cài đặt tương ứng với `~/.beatra/updates/<id>/`. `<id>` là 24 ký tự thập lục phân đầu tiên trong mã SHA-256 của đường dẫn cài đặt sau khi phân giải. Trên hệ thống POSIX, thư mục này có quyền truy cập (mode) là 0700.

Trình cập nhật ghi vào đây:

- `state.json` (POSIX 0600): `schema_version`, `auto_update`, `last_checked_at`, `installed_version`, `owned_files`. Khi tệp bị thiếu hoặc hỏng, trạng thái đọc được chỉ có `schema_version`, và công tắc được coi là bật.
- `update.lock` (POSIX 0600): Tồn tại trong suốt thời gian diễn ra một lượt cập nhật.
- `transaction/journal.json` (POSIX 0600) và `transaction/backup/`: Tồn tại trong suốt thời gian diễn ra quá trình thay thế. Bản sao lưu lưu giữ nội dung tệp trước khi thay thế.

Trong cùng thư mục, client còn ghi `registration.json` (bộ nhớ đệm đăng ký cài đặt, không gửi lặp lại cùng một nội dung trong vòng 24 giờ) và `source.json` (nguồn gốc của bản cài đặt này). Quá trình tự động cập nhật và thông báo phiên bản dùng chung trường `last_checked_at` trong `state.json`. Trình cập nhật không sửa đổi bất kỳ nội dung nào khác trong `~/.beatra/` ngoài các tệp nêu trên.

Kết nối vẫn sử dụng các tên tệp sau: `credentials.json`, `installation.json`, `host.json`, `pending_authorization.json` do `scripts/authorize.py` ghi; `network.json`, `skills.json`, `balance-holds.json` do `scripts/mcp_client.py` ghi (`skills.json` cũng được ghi khi ủy quyền).

Đối với các tệp mới được thay thế vào thư mục cài đặt, nếu tại đường dẫn đó trước đây chưa có tệp nào thì dùng quyền POSIX 0644; nếu trước đây đã có tệp thì giữ nguyên các bit quyền cũ.

## Công tắc và thao tác thủ công

Chạy trong thư mục cài đặt:

    python3 scripts/mcp_client.py update --auto off

Client in ra `Automatic Beatra package updates are disabled.` Kể từ đó, các lệnh thông thường sẽ không tự động cập nhật nữa.

    python3 scripts/mcp_client.py update --auto on

Client in ra `Automatic Beatra package updates are enabled.` Khi trạng thái bị thiếu, không đọc được, hoặc mang giá trị khác, tất cả đều được coi là bật. Chỉ có giá trị JSON `false` mới là tắt.

    python3 scripts/mcp_client.py update

Khi có phiên bản mới sẽ cài đặt ngay lập tức và in ra `Beatra package updated to <version>; the next process will use it.` Nếu đã là phiên bản hiện tại thì in ra `Beatra package is current at <version>.`

    python3 scripts/mcp_client.py update --check

Chỉ kiểm tra. Khi có phiên bản mới sẽ in ra `Beatra package update available: <current> -> <available>.` Khi không có phiên bản mới sẽ in ra câu thông báo đã ở phiên bản hiện tại nêu trên.

Khi sử dụng đồng thời `--check` và `--auto`, client sẽ báo lỗi `Use either --check or --auto, not both`.

Khi trong thư mục cài đặt không có `scripts/auto_update.py` khả dụng, tham số `--auto` sẽ không tồn tại. Cả `update` và `update --check` đều chỉ in ra báo cáo phiên bản dưới đây chứ không cài đặt.

## Thông báo phiên bản sau khi tắt

Khi công tắc đang tắt, hoặc tệp trình cập nhật không khả dụng, hệ thống sẽ đọc tệp kê khai phiên bản công khai của gói tối đa mỗi 24 giờ một lần trước khi bắt đầu lệnh thông thường. Tệp kê khai nằm tại đường dẫn `/skills/<package>/sources.json` trên cùng máy chủ trang chủ chính thức của địa chỉ khám phá, dung lượng tối đa 64 KiB, thời gian chờ 3 giây. Client chỉ dựa vào bản ghi cục bộ trên máy để xác định bản sao này đến từ đâu. Khi nguồn đó có phiên bản mới hơn, hệ thống sẽ in một dòng ra luồng lỗi chuẩn (stderr): `Beatra notice: <package> <version> is available from <store> (installed: <installed>). Update with: <command>`. Bước này không cài đặt tệp. Khi đọc thất bại sẽ không in gì cả và lệnh vẫn chạy bình thường. Khi không nhận diện được nguồn cài đặt thì không thông báo.

Việc phán đoán được thực hiện theo thứ tự dưới đây và dừng lại ngay khi khớp một hàng. `<package>` trong bảng dưới là định danh của gói này; ở hàng 2, nếu slug trong bản ghi ClawHub phù hợp với định dạng tên gói (chữ thường, chữ số, dấu gạch ngang, độ dài từ 1 đến 64) thì dùng slug đó để thay thế. Đối với bản ghi ClawHub, trước tiên kiểm tra `.clawhub/origin.json`, nếu không đọc được hoặc không phân tích cú pháp được thì kiểm tra tiếp `.clawdhub/origin.json`. Nếu phiên bản tệp đọc được không phải là 1, hoặc `registry`, `slug`, `installedVersion` không phải là chuỗi khác rỗng, hoặc `installedAt` không phải là số hữu hạn, thì không áp dụng bản ghi ClawHub và tiếp tục kiểm tra các hàng sau. `github-repo` chỉ được nhận diện nếu nằm trong phần đầu 16 KiB của tệp `SKILL.md`, thuộc phần frontmatter được bao quanh bởi `---`, dưới dạng một dòng có thụt lề bắt đầu bằng `github-repo:`.

| Thứ tự | Bản ghi cục bộ | Lệnh được in ra |
| --- | --- | --- |
| 1 | `sourceKind` của bản ghi ClawHub nêu trên là `skills-sh` | Không thông báo |
| 2 | Có bản ghi ClawHub nêu trên và `sourceKind` không phải `skills-sh` | `clawhub update <package> --workdir <thư mục cấp thứ 2 trở lên từ thư mục cài đặt> --dir <tên thư mục cha của thư mục cài đặt>`, kèm theo `add --force if it reports local changes` |
| 3 | Thư mục cha của thư mục cài đặt có `.skills_store_lock.json`, với `version` tối thiểu bằng 1 và `skills` chứa gói này | `skillhub install <package> --force --dir <thư mục cha đó>` |
| 4 | Phần frontmatter của `SKILL.md` có chứa `github-repo` | `gh skill update <package>`. Nếu thư mục cấp thứ 3 trở lên từ đường dẫn cài đặt tồn tại và không phải thư mục chính của người dùng (home directory), kèm thêm `(run in <thư mục đó>)` |
| 5 | Từ cấp thứ 2 đến cấp thứ 5 trở lên từ thư mục cài đặt, xét từ gần đến xa, tệp `skills-lock.json` đầu tiên có `version` tối thiểu bằng 1 và `skills` chứa gói này, với nguồn bắt đầu bằng `beatra-ai/` | `npx skills update <package> -p -y (run in <thư mục chứa tệp khóa>)` |
| 6 | Nguồn của cùng tệp khóa đó là `modelscope.cn` | `npx skills update <package> -p -y (run in <thư mục chứa tệp khóa>)`. Đây là tệp khóa của skills CLI |
| 7 | Nguồn của cùng tệp khóa đó không thuộc hai loại trên | Không thông báo |
| 8 | Cấp thứ 3 trở lên từ đường dẫn cài đặt chính là thư mục chính của người dùng, đồng thời `~/.agents/.skill-lock.json` có `version` tối thiểu bằng 3, `skills` chứa gói này, và nguồn bắt đầu bằng `beatra-ai/` hoặc là `modelscope.cn` | `npx skills update <package> -g -y` |
| 9 | Cùng tệp khóa toàn cục đó đáp ứng hai điều kiện về phiên bản và gói này, nhưng nguồn không thuộc hai loại trên | Không thông báo, và không xét tiếp hàng 10, 11 |
| 10 | Tệp `install-source.json` trong thư mục cài đặt có phiên bản là 1 và `source` là `workbuddy` | `open this Skill in WorkBuddy and update it there` |
| 11 | `source` trong cùng tệp `install-source.json` đó là `website`, và kênh của gói này là `canonical` | `reinstall from <trang cài đặt>`. Trang cài đặt là địa chỉ khám phá được thay đuôi `/install.json` thành `install.md` nếu kết thúc bằng `/install.json`; nếu không, lệnh sẽ dùng chính địa chỉ khám phá đó. Khi kênh không phải `canonical`, hàng này không áp dụng |
| 12 | Không có trường hợp nào ở trên | Không thông báo |

Bản sao có `scripts/auto_update.py` và đang bật công tắc sẽ thực hiện tự động cập nhật, không in theo bảng trên. Các gói nội địa từ cửa hàng ModelScope (魔搭) thuộc loại này. Hàng `modelscope.cn` chỉ xuất hiện khi trình cập nhật không khả dụng hoặc công tắc đã tắt, đồng thời trên máy cục bộ có tệp khóa của skills CLI.

## Dữ liệu nào được gửi báo cáo

Báo cáo do Skill này chủ động gửi đi là thông tin đăng ký cài đặt, xem [Đăng ký cài đặt](installation-registration.md). Bản đăng ký bao gồm định danh và phiên bản gói, kênh và ngôn ngữ, tuyến mạng, nguồn cài đặt, cùng thông tin môi trường chạy tổng quát: hệ điều hành, phiên bản hệ điều hành, kiến trúc, phiên bản Python, khu vực (locale), độ lệch múi giờ tính bằng phút. Không bao gồm tên người dùng, đường dẫn, biến môi trường hoặc địa chỉ. Cùng một nội dung sẽ không được gửi lặp lại trong vòng 24 giờ. Việc gửi thất bại không làm gián đoạn các lệnh tiếp theo.

Khi thiết lập phiên MCP, `initialize` sẽ gửi kèm tên client `beatra-skill-<package>` và phiên bản gói.

Trước khi đăng ký, client sẽ ghi thông tin gói này vào `~/.beatra/skills.json` (định danh, môi trường agent, đường dẫn cài đặt, thời gian), để quá trình gỡ cài đặt xác định xem trên máy tính này còn Beatra Skill nào khác hay không. Đây là tệp cục bộ trên máy.

## Gỡ cài đặt

Chạy `scripts/uninstall.py`. Script này không xóa thư mục cài đặt chứa chính nó, mà đưa thư mục đó vào trường `delete_next` trong kết quả để bên gọi xóa sau cùng. Khi danh sách kỹ năng không chứng minh được đây là Beatra Skill cuối cùng, `~/.beatra/` sẽ được giữ nguyên. Khi chứng minh được, nếu trên máy cục bộ có thông tin xác thực, hệ thống sẽ gửi yêu cầu thu hồi trước. Nếu mã trạng thái máy chủ trả về không phải 200 và cũng không phải 401, toàn bộ tệp cục bộ đều không bị thay đổi để có thể chạy lại sau. Trong các trường hợp còn lại, xóa các tệp có tên sau: `credentials.json`, `installation.json`, `host.json`, `skills.json`, `registrations.json`, `network.json`, `balance-holds.json`, `pending_authorization.json`, `.authorize.lock`. Tiếp theo, xóa `state.json`, `update.lock`, `registration.json`, `source.json` trong từng thư mục cài đặt bên dưới `~/.beatra/updates/`. Các thư mục cài đặt này, `~/.beatra/updates/` và `~/.beatra/` chỉ bị xóa khi đã rỗng, do đó thư mục `transaction/` còn sót lại từ một quá trình thay thế bị gián đoạn sẽ được giữ lại.
