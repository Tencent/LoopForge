# Tải xuống và nguồn dự phòng

Đọc tài liệu này khi việc tải xuống từ GitHub, kho dependency, toolchain hoặc trình cài đặt gặp lỗi. Dưới đây là các nguồn ứng viên và phương pháp lựa chọn, không phải cam kết khả dụng vĩnh viễn; địa chỉ và phạm vi dịch vụ được đối chiếu vào ngày 2026-10-08, khi thực thi vẫn cần xác minh lại phiên bản cần thiết và thông báo dịch vụ hiện hành. Chỉ đọc tiểu mục của hệ sinh thái liên quan lần này.

## Định vị sự cố trước, đổi nguồn sau

1. Xác nhận giai đoạn lỗi và tên miền từ thông báo lỗi: Git clone, chỉ mục gói, tệp gói, script cài đặt tải thêm tệp nhị phân, toolchain hay container. Xử lý riêng biệt lỗi DNS/hết thời gian kết nối với lỗi phân quyền hoặc giới hạn tần suất 401/403, lỗi thiếu 404 và lỗi chứng chỉ; không sửa đổi các nguồn đang hoạt động bình thường chỉ vì người dùng đang ở Trung Quốc.
2. Ưu tiên sử dụng tiếp nguồn tin cậy, bộ nhớ đệm và cấu hình mạng hiện có của dự án hoặc tổ chức. Khi xác nhận là sự cố mạng đối với tài nguyên công khai, có thể thử nguồn dự phòng tương ứng trong phạm vi ủy quyền của tác vụ, không cần hỏi xác nhận lặp đi lặp lại cho một lần chuyển đổi có thể hoàn tác. Gói riêng tư, kho riêng tư và proxy doanh nghiệp tiếp tục đi qua kênh được ủy quyền ban đầu; không chuyển tiếp tên gói/kho, Token, header xác thực hoặc URL có chữ ký tới mirror công cộng.
3. Kiểm tra phiên bản hoặc tệp chính xác bằng yêu cầu nhỏ trước rồi mới tiến hành tải xuống bình thường. Thiết lập thời gian chờ kết nối/tổng thời gian chờ hợp lý; việc HEAD bị từ chối không đồng nghĩa tệp không tồn tại, có thể xác minh bằng GET dung lượng nhỏ. Trang chủ mirror trả về 200 không đại diện cho việc tệp mục tiêu có thể tải xuống. Khi liên tục gặp cùng một lỗi, hãy thay đổi hướng điều tra thu thập bằng chứng, không dò tuần tự một danh sách dài các proxy không rõ nguồn gốc.
4. Ưu tiên tham số cho từng lệnh đơn lẻ hoặc biến môi trường tạm thời; khi cần tệp cấu hình thì dùng tệp dành riêng cho tác vụ và giữ nguyên cấu hình hiện có. Không sửa registry toàn cục, `insteadOf` của Git, tệp hosts hệ thống hoặc tệp khởi động shell chỉ để phục vụ lần tải này. Khi việc đổi nguồn dài hạn thực sự là yêu cầu của tác vụ, hãy ghi lại giá trị gốc, phạm vi áp dụng và cách khôi phục.
5. Giữ nguyên phiên bản đã khóa, commit, nền tảng và kiến trúc, giữ nguyên bước kiểm tra tính toàn vẹn/chữ ký. Không xóa tệp khóa, không sửa hash, không âm thầm hạ phiên bản, không tắt kiểm tra TLS hoặc xác minh máy chủ SSH để “khắc phục” mạng. Mã hash do mirror cung cấp chỉ hỗ trợ kiểm tra quá trình truyền tải, ưu tiên đối chiếu với tệp khóa gốc, chữ ký từ thượng nguồn hoặc bản tóm tắt độc lập đáng tin cậy.

Các ví dụ shell dưới đây dành cho bash/zsh; trên Windows sử dụng tham số công cụ tương ứng, thiết lập biến môi trường tạm thời trong tiến trình con hoặc khôi phục sau khi thực thi. Các lệnh cần được thay thế theo trình quản lý gói, tệp khóa và tác vụ hiện có, không được chạy toàn bộ từng dòng một.

## npm, pnpm, Yarn: Kho gói công khai

[npmmirror](https://npmmirror.com/) cung cấp bản sao chỉ đọc cho các gói npm công khai, registry ứng viên là `https://registry.npmmirror.com`. Không cần cài thêm cnpm chỉ để đổi nguồn; giữ nguyên trình quản lý gói mà dự án đã chỉ định.

```bash
# 已有 package-lock.json 且本任务需要重建依赖时
npm ci --registry=https://registry.npmmirror.com
# 已有 pnpm-lock.yaml，按项目锁定的 pnpm 版本使用
pnpm install --frozen-lockfile --registry=https://registry.npmmirror.com
```

Khi không có tệp khóa, sử dụng lệnh cài đặt bình thường của trình quản lý gốc theo đúng tác vụ; không được tạo trước một tệp khóa chỉ để khớp với ví dụ. Cấu hình của Yarn 1 và Yarn 2+ khác nhau: Yarn 1 dùng `registry`/`--frozen-lockfile`, còn Yarn 2+ dùng `npmRegistryServer`/`--immutable`, chọn thiết lập cho một lần chạy dựa theo tài liệu trợ giúp của phiên bản hiện tại.

Trước tiên phải xác nhận registry mặc định không đảm nhận gói riêng tư không có scope hoặc proxy tập trung của doanh nghiệp, nếu có thì không được ghi đè trực tiếp bằng `--registry`. Chỉ thay thế nguồn công khai, giữ nguyên registry của scope riêng tư và cấu hình xác thực gắn theo từng máy chủ. URL tarball/Git tường minh trong tệp khóa cũng như quá trình tải của postinstall chưa chắc thay đổi theo registry; nếu sau khi đổi nguồn vẫn lỗi thì cần kiểm tra tên miền thực tế được yêu cầu, không được thay thế hàng loạt URL hoặc integrity trong tệp khóa. Khi mirror thiếu phiên bản vừa mới phát hành thì kiểm tra trạng thái đồng bộ, không tự ý chọn phiên bản cũ hơn. Việc phát hành vẫn sử dụng kho phát hành thượng nguồn hoặc kho được dự án chỉ định.

Căn cứ cấu hình: [npm registry](https://docs.npmjs.com/cli/using-npm/registry), [phạm vi xác thực npm](https://docs.npmjs.com/cli/configuring-npm/npmrc), [cấu hình Yarn](https://yarnpkg.com/configuration/yarnrc).

## Python: PyPI

Chỉ mục ứng viên cho gói công khai:

- Thanh Hoa (TUNA): `https://pypi.tuna.tsinghua.edu.cn/simple/`, hoặc đường dẫn cùng dịch vụ được liệt kê trong tài liệu của họ.
- Aliyun: `https://mirrors.aliyun.com/pypi/simple/`.

```bash
# 使用当前项目解释器/虚拟环境，requirements.txt 取项目已有文件
python -m pip install --index-url https://pypi.tuna.tsinghua.edu.cn/simple/ -r requirements.txt
```

Giữ nguyên phiên bản, ràng buộc và hash hiện có. `--extra-index-url` sẽ tham gia vào cùng một lượt chọn ứng viên chứ không phải “chỉ dùng nguồn phụ khi nguồn chính lỗi”, đặc biệt không được dùng nó để nối lẫn gói riêng tư với mirror công cộng. Cấu hình sẵn có, biến môi trường hoặc requirements có thể đính kèm chỉ mục khác; trước khi chuyển đổi chỉ kiểm tra các mục liên quan đã được che thông tin nhạy cảm, không được xuất toàn bộ cấu hình có chứa thông tin xác thực. Các công cụ như uv, Poetry tiếp tục sử dụng công cụ gốc và cấu hình chỉ mục theo phiên bản hiện hành của chúng, không dùng pip để đi vòng qua môi trường đã khóa.

Căn cứ: [trợ giúp PyPI Thanh Hoa (TUNA)](https://mirrors.tuna.tsinghua.edu.cn/help/pypi/), [trợ giúp PyPI Aliyun](https://developer.aliyun.com/mirror/pypi), [hành vi chỉ mục của pip](https://pip.pypa.io/en/stable/cli/pip_install/). Ngay cả khi các hướng dẫn cũ cung cấp HTTP hoặc `trusted-host`, tại đây vẫn sử dụng HTTPS và kiểm tra chứng chỉ bình thường.

## GitHub: Tách riêng kho mã nguồn, mã nguồn đóng gói và Release

| Nội dung cần thiết | Đường dẫn dự phòng và ranh giới áp dụng |
| --- | --- |
| Kho Git | Nếu chỉ bị hạn chế cổng SSH 22, có thể dùng HTTPS của trang gốc; khi đã có xác thực SSH GitHub cũng có thể thử `ssh.github.com:443` chính thức. Đây là phương án dự phòng theo cổng, không phải mirror tại Trung Quốc và không đảm bảo truy cập được. Kho đồng bộ trong nước do dự án chính thức cung cấp rõ ràng cũng có thể sử dụng, cần đối chiếu commit, trạng thái đồng bộ, submodule và LFS |
| Bản chụp mã nguồn | Khi trang gốc truy cập được, có thể dùng tệp nén mã nguồn theo commit cố định từ thượng nguồn để giảm dung lượng tải; đây là một cách tải khác từ trang gốc, không đảm bảo giải quyết được việc bị chặn. Tệp nén không chứa toàn bộ lịch sử Git, nội dung submodule và LFS cần kiểm tra riêng, không thể thay thế bản clone đầy đủ hoặc Release đã biên dịch sẵn |
| Tệp nhị phân Release | Tra cứu địa chỉ phân phối chính thức của dự án trước; sau đó kiểm tra thư mục GitHub Release của Thanh Hoa (TUNA) xem có lưu đúng chính xác dự án, phiên bản, nền tảng và kiến trúc hay không, không được tự ý ghép nối một “URL mirror dùng chung” |

Kiểm tra cổng một lần khi đã có xác thực SSH:

```bash
ssh -T -o BatchMode=yes -o ConnectTimeout=10 -p 443 git@ssh.github.com
```

Đối chiếu dấu vân tay máy chủ theo [tài liệu GitHub SSH 443](https://docs.github.com/en/authentication/troubleshooting-ssh/using-ssh-over-the-https-port); khi kết nối lần đầu chưa có bản ghi máy chủ tin cậy, cần đăng ký trước theo dấu vân tay chính thức, việc `BatchMode` từ chối máy chủ lạ không phải là sự cố mạng. Thông báo xác thực thành công nhưng không cấp shell không thể chỉ dựa vào mã thoát để phán đoán nhầm là lỗi, và lỗi `Permission denied (publickey)` cũng không thể quy cho lỗi mạng. Cách này không áp dụng cho mọi bản triển khai GitHub Enterprise.

[Trợ giúp Release Thanh Hoa](https://mirrors.tuna.tsinghua.edu.cn/help/github-release/) và [danh mục](https://mirrors.tuna.tsinghua.edu.cn/github-release/) chỉ bao phủ một phần dự án; [github-raw](https://mirrors.tuna.tsinghua.edu.cn/help/github-raw/) chỉ phục vụ cho các mirror khác chứ không phải proxy Raw tùy ý. Không thể chỉ dựa vào kho trùng tên trên Gitee để kết luận là bản đồng bộ chính thức, và cũng không tích hợp sẵn danh sách các node ghproxy không thể xác minh đơn vị vận hành lẫn tính toàn vẹn. Khi người dùng đã có proxy tin cậy thì tiếp tục dùng cấu hình đó và giữ tách biệt thông tin xác thực.

## Tệp nhị phân của Node, Electron, Playwright và các công cụ tương tự

Nếu gói npm đã tải xong nhưng quá trình cài đặt vẫn hết thời gian chờ, hãy kiểm tra trước xem hệ thống có đang tải một tệp nhị phân khác hay không. [Cấu hình của đơn vị vận hành npmmirror](https://github.com/cnpm/binary-mirror-config/blob/master/package.json) liệt kê các nguồn ứng viên chuyên biệt theo sản phẩm dưới đây; chỉ chọn biến mà phiên bản trình cài đặt hiện tại hỗ trợ, không nạp tất cả các biến cùng một lúc:

| Trình tải xuống | Biến tạm thời và giá trị ứng viên |
| --- | --- |
| Bản phân phối Node của nvm | `NVM_NODEJS_ORG_MIRROR=https://cdn.npmmirror.com/binaries/node` |
| Electron | `ELECTRON_MIRROR=https://cdn.npmmirror.com/binaries/electron/` |
| Trình duyệt Playwright | `PLAYWRIGHT_DOWNLOAD_HOST=https://cdn.npmmirror.com/binaries/playwright` |
| Engine của Prisma | `PRISMA_ENGINES_MIRROR=https://cdn.npmmirror.com/binaries/prisma` |

Trước tiên cần xác minh phiên bản, nền tảng, kiến trúc và cấu trúc thư mục mà trình cài đặt yêu cầu. Với Electron xem thêm [hướng dẫn mirror chính thức](https://www.electronjs.org/zh/docs/latest/tutorial/installation); với Playwright thực hiện theo [hướng dẫn chính thức](https://playwright.dev/docs/browsers#download-from-artifact-repository) dùng CLI đã được cài đặt và khóa trong dự án để tải đúng revision trình duyệt tương ứng. Không được dùng `npx` trần khiến vô tình kéo về phiên bản mới nhất, cũng không được bỏ qua bước tải tệp nhị phân rồi tuyên bố cài đặt hoặc kiểm thử trình duyệt đã đạt.

## Maven / Gradle: Thiết lập riêng theo từng kho

[Dịch vụ Maven Aliyun](https://maven.aliyun.com/mvn/guide) cung cấp các kho khác nhau như Central, Google. Nguồn ứng viên cho Central là `https://maven.aliyun.com/repository/central`; nguồn ứng viên cho Google Maven là `https://maven.aliyun.com/repository/google`, hai nguồn này không thể thay thế cho nhau; địa chỉ xem thêm tại [tài liệu proxy kho chính thức](https://help.aliyun.com/zh/yunxiao/user-guide/repository-agent-settings).

Khi Maven cần thiết lập tạm thời, hãy gộp mục mirror sau vào tệp settings dành riêng cho tác vụ, rồi gọi bằng `mvn -s <tệp-settings-tác-vụ> <mục-tiêu-gốc>`; giữ nguyên các thiết lập profiles, servers sẵn có, thông tin xác thực vẫn do công cụ tự đọc và không được xuất toàn bộ tệp settings cho mô hình:

```xml
<mirror>
  <id>cn-central</id>
  <mirrorOf>central</mirrorOf>
  <url>https://maven.aliyun.com/repository/central</url>
</mirror>
```

Trước tiên hãy nhận diện các mirror khớp với `central` và mirror ký tự đại diện của doanh nghiệp hiện có, không được thêm trực tiếp một mục khác khiến cấu hình mất hiệu lực hoặc đi vòng qua proxy tập trung của doanh nghiệp. Không thiết lập mới `mirrorOf=*` để chiếm quyền kho riêng tư của doanh nghiệp. Maven chỉ chọn một mirror khớp cho cùng một kho chứ không coi nhiều mục mirror là danh sách dự phòng tuần tự khi lỗi, xem chi tiết tại [quy tắc mirror chính thức](https://maven.apache.org/guides/mini/guide-mirror-settings.html).

Với Gradle, trước tiên cần phân biệt đó là dependency thông thường, plugin trong `pluginManagement`, dependency Google Android, gói phân phối Gradle Wrapper hay Android SDK; theo [cấu hình kho lưu trữ](https://docs.gradle.org/current/userguide/declaring_repositories.html) chỉ thay thế kho bị ảnh hưởng, giữ nguyên bộ lọc nội dung và siêu dữ liệu xác thực. Mirror Maven không thể tự động giải quyết việc tải Wrapper hay SDK. Tương tự, HarmonyOS ohpm và SDK phải xử lý theo nguồn chính thức của toolchain gốc, không thể coi như đổi tên miền kiểu npm/Maven.

## Go, Rust, Homebrew

| Hệ sinh thái | Nguồn ứng viên và cách dùng một lần | Ranh giới cần giữ nguyên |
| --- | --- | --- |
| Go Modules | [goproxy.cn](https://goproxy.cn/); `GOPROXY=https://goproxy.cn,direct go mod download` | Giữ nguyên `go.sum`, cơ sở dữ liệu kiểm tra tính toàn vẹn và ranh giới riêng tư của `GOPRIVATE`/`GONOPROXY`; `direct` vẫn có thể truy cập tới trang gốc không kết nối được |
| Toolchain Rust | [Thanh Hoa (TUNA) rustup](https://mirrors.tuna.tsinghua.edu.cn/help/rustup/); chỉ thiết lập `RUSTUP_DIST_SERVER=https://mirrors.tuna.tsinghua.edu.cn/rustup` cho lệnh rustup cần thiết | Dùng đúng toolchain dự án chỉ định, không nhân tiện đổi nguồn để nâng cấp lên stable/latest; các bản nightly cũ có thể không còn được lưu giữ |
| Dependency Cargo | [RsProxy](https://rsproxy.cn/); từ Cargo 1.68+ có thể dùng `sparse+https://rsproxy.cn/index/` | Đây là thay thế nguồn của crates.io, không giải quyết dependency từ Git và cũng không chỉ thiết lập mỗi biến của rustup; giữ nguyên Cargo.lock và bước xác thực |
| Homebrew | [Thanh Hoa (TUNA) bottles](https://mirrors.tuna.tsinghua.edu.cn/help/homebrew-bottles/); thiết lập một lần `HOMEBREW_API_DOMAIN=https://mirrors.tuna.tsinghua.edu.cn/homebrew-bottles/api` và `HOMEBREW_BOTTLE_DOMAIN=https://mirrors.tuna.tsinghua.edu.cn/homebrew-bottles` | API, bottle, kho Git của chính brew và luồng tải thượng nguồn của cask là khác nhau; hai thành phần sau xử lý riêng theo lỗi thực tế |

Dấu phẩy của Go chỉ chuyển sang nguồn tiếp theo khi gặp lỗi 404/410, lỗi hết thời gian chờ sẽ không tự động fallback; dấu gạch đứng biểu thị tiếp tục với mọi lỗi, không được dùng nó để đi vòng qua sự từ chối của proxy doanh nghiệp. Quy tắc chính thức xem tại [Go Modules](https://go.dev/ref/mod#goproxy-protocol). Không thiết lập `GOSUMDB=off` để bỏ qua lỗi.

Khi đã xác nhận Cargo không có cấu hình thay thế nguồn xung đột sẵn có và đã có tệp khóa, có thể dùng [cấu hình một lệnh chính thức](https://doc.rust-lang.org/cargo/reference/config.html#command-line-overrides):

```bash
cargo --config 'source.crates-io.replace-with="rsproxy-sparse"' \
  --config 'source.rsproxy-sparse.registry="sparse+https://rsproxy.cn/index/"' \
  fetch --locked
```

Chỉ mục Git/kho mã nguồn của chính Homebrew xem thêm tại [trợ giúp Homebrew Thanh Hoa (TUNA)](https://mirrors.tuna.tsinghua.edu.cn/help/homebrew/), không được chạy cập nhật toàn cục hoặc thay thế toàn bộ tap chỉ để cài đặt một dependency.

## Docker và các nguồn khác

Không nhầm lẫn nguồn cài đặt phần mềm Docker CE với kho chứa container Docker Hub. Tính đến ngày đối chiếu trang này, [tài liệu Aliyun ACR](https://help.aliyun.com/zh/acr/user-guide/accelerate-the-pulls-of-docker-official-images) đã thông báo rõ ràng rằng bộ tăng tốc mirror cũ đã ngừng đồng bộ các image mới nhất, đồng thời địa chỉ tăng tốc có giới hạn về quyền truy cập và mục đích sử dụng; không gán cứng địa chỉ tăng tốc công cộng từ các hướng dẫn cũ.

Ưu tiên kho container có thể truy cập do bên phát hành dự án công bố hoặc kho tạo phẩm sẵn có của tổ chức, đồng thời đối chiếu digest, nền tảng và nguồn gốc của image. Khi cần đăng ký dịch vụ đám mây như lưu trữ tạo phẩm nước ngoài, xử lý theo đúng tài khoản, chi phí và ủy quyền thực tế; không tự ý mở dịch vụ, khởi động lại Docker hoặc thay thế toàn bộ cấu hình registry của máy chủ chỉ vì lỗi tải xuống. Tải xong phải xác minh chạy thử, thẻ `latest` không chứng minh được tính mới của image.

Với các hệ sinh thái chưa được liệt kê trong trang này, kiểm tra từ thượng nguồn cùng [danh mục trợ giúp Thanh Hoa (TUNA)](https://mirrors.tuna.tsinghua.edu.cn/help/) và [danh mục mirror Aliyun](https://developer.aliyun.com/mirror/) xem tài nguyên đó có thực sự được cung cấp hay không. Gói hệ thống chọn nguồn theo bản phân phối, phiên bản và kiến trúc, giữ nguyên xác minh chữ ký; không đoán đường dẫn dựa trên tên miền tương tự.

## Khi hoàn tất hoặc vẫn bị chặn

Ghi lại tên miền lỗi ban đầu, nguồn dự phòng đã dùng, phiên bản/commit, kết quả đối chiếu tính toàn vẹn và kết quả cài đặt/biên dịch thực tế. Chuyển đổi tạm thời không được để lại cấu hình lưu lâu dài; các sửa đổi cấu hình dự án cần thiết phải được nêu rõ riêng. Nếu mọi nguồn ứng viên tin cậy đều thiếu tệp hoặc không thể truy cập, hãy tiếp tục các công việc không phụ thuộc vào lượt tải đó và để lại chính xác tên tài nguyên cùng phân loại lỗi; không được lấy việc lệnh đổi nguồn chạy thành công để thay thế cho bước xác minh tải xuống, cài đặt hoặc chức năng.
