# Danh mục công cụ tìm kiếm & Ma trận lựa chọn (16 + 10)

Tài liệu này là tài liệu tham khảo của kỹ năng multi-search-engine. Toàn bộ mẫu URL và ghi chú về khả năng truy cập đều được kiểm chứng thực tế vào 2026-10, script `scripts/multi_search.py` tích hợp sẵn cùng một bảng đăng ký này. Trong URL, `{q}` đại diện cho từ khóa truy vấn đã được mã hóa phần trăm (percent-encoding).

## I. 16 công cụ tìm kiếm cốt lõi

### 7 công cụ nội địa (truy cập trực tiếp từ Trung Quốc đại lục)

| id | Công cụ | Mẫu URL | Thu thập trực tiếp | Mục đích phù hợp |
|---|---|---|---|---|
| `bing-cn` | Bing Trung Quốc | `https://cn.bing.com/search?q={q}&ensearch=0` | Tỷ lệ thành công cao, ưu tiên hàng đầu | Trang web tổng hợp, kết quả tiếng Trung, định vị trang chủ chính thức |
| `bing-int` | Bing Quốc tế (cổng nội địa) | `https://cn.bing.com/search?q={q}&ensearch=1` | Tỷ lệ thành công cao | Trả kết quả quốc tế/tiếng Anh trực tiếp từ đại lục, thay thế Google |
| `baidu` | Baidu | `https://www.baidu.com/s?wd={q}&rn=10` | Có thể thu thập, chống cào khá mạnh | Tin tức tiếng Trung, Baijiahao, Tieba, chính phủ và dân sinh |
| `so360` | 360 Search | `https://www.so.com/s?q={q}` | Có thể thu thập | Tin tức tiếng Trung, hỏi đáp, đối chiếu chéo nội dung video |
| `sogou` | Sogou | `https://www.sogou.com/web?query={q}` | Có thể thu thập, thỉnh thoảng gặp mã xác thực | Lập chỉ mục nội dung WeChat/Zhihu/tài khoản công khai (Official Account) |
| `weixin` | Tìm kiếm WeChat | `https://weixin.sogou.com/weixin?type=2&query={q}` | Chống cào mạnh, dễ gặp mã xác thực | Bài viết tài khoản công khai WeChat (cổng web công khai duy nhất) |
| `shenma` | Shenma Search | `https://m.sm.cn/s?q={q}` | Có thể thu thập | Nội dung đuôi dài (long-tail) tiếng Trung theo góc nhìn di động |

> Lưu ý thực nghiệm (chế độ thu thập bằng script):
> - Trang kết quả của Bing Trung Quốc có cấu trúc ổn định, liên kết có thể khôi phục trực tiếp, là lựa chọn hàng đầu cho chế độ thu thập.
> - Liên kết kết quả của Baidu/360/Sogou là liên kết chuyển tiếp của công cụ tìm kiếm (`/link?url=…`), nhấp vào vẫn chuyển hướng bình thường;
>   360 sẽ để lộ địa chỉ thực trong thuộc tính `data-mdurl`, script đã tự động khôi phục.
> - Tìm kiếm WeChat dễ xuất hiện mã xác thực nếu gửi yêu cầu liên tiếp; chỉ cần truy vấn một lần, thất bại thì dừng lại, không thử lại nhiều lần.

### 9 công cụ quốc tế (cần môi trường mạng có thể truy cập Internet quốc tế)

| id | Công cụ | Mẫu URL | Mức độ thân thiện khi thu thập | Mục đích phù hợp |
|---|---|---|---|---|
| `duckduckgo` | DuckDuckGo | POST `https://html.duckduckgo.com/html/` (dự phòng `https://lite.duckduckgo.com/lite/?q={q}`) | Cao, endpoint không JS ổn định | Tìm kiếm bảo mật riêng tư, tài liệu kỹ thuật; giới hạn tốc độ khoảng 10 lần/phút |
| `google` | Google | `https://www.google.com/search?q={q}` (thu thập dùng bản cơ bản `&gbv=1`) | Trung bình | Tài liệu kỹ thuật tiếng Anh, tài liệu chính thức, độ phủ rộng |
| `google-hk` | Google Hồng Kông | `https://www.google.com.hk/search?q={q}` | Trung bình | Cổng dự phòng của Google, trọng số tiếng Trung cao hơn một chút |
| `ecosia` | Ecosia | `https://www.ecosia.org/search?q={q}` | Cao (chỉ mục Bing) | Phương án thay thế quốc tế ngang tầm khi không dùng được Google |
| `yahoo` | Yahoo | `https://search.yahoo.com/search?p={q}` | Trung bình | Tin tức tiếng Anh/tiếng Nhật, lập chỉ mục các trang web lâu đời |
| `startpage` | Startpage | `https://www.startpage.com/sp/search?query={q}` | Thấp, thường xuyên bị chặn | Nguồn kết quả Google + bảo vệ quyền riêng tư, khuyến nghị dùng trên trình duyệt |
| `brave` | Brave | `https://search.brave.com/search?q={q}` | Thấp, kiểm tra dấu vân tay trình duyệt | Chỉ mục độc lập, nội dung cộng đồng kỹ thuật |
| `qwant` | Qwant | `https://www.qwant.com/?q={q}` | Thấp | Công cụ tìm kiếm bảo mật quyền riêng tư của EU |
| `wolframalpha` | WolframAlpha | `https://www.wolframalpha.com/input?i={q}` | Không áp dụng phân tích cú pháp trang web | Tính toán toán học, quy đổi đơn vị/tỷ giá, ngày tháng và tri thức có cấu trúc |

Khả năng truy cập mạng có thể thay đổi tùy theo môi trường. Script xử lý cô lập lỗi của từng công cụ riêng lẻ và ghi rõ nguyên nhân trong báo cáo;
trong mọi trường hợp đều xuất ra liên kết tìm kiếm có thể nhấp được, đảm bảo "tối thiểu vẫn dùng được".

#### Ví dụ truy vấn WolframAlpha (đi thẳng tới liên kết, không phân tích cú pháp kết quả trang web)

| Loại | Ví dụ từ khóa truy vấn |
|---|---|
| Tính toán toán học | `integrate x^2 dx`, `solve x^2 - 5x + 6 = 0` |
| Quy đổi đơn vị/tỷ giá | `100 USD to CNY`, `10 km to miles` |
| Ngày tháng và thời gian | `days until 2027-01-01`, `2026-10-01 weekday` |
| Hằng số lý hóa/thống kê | `molecular weight caffeine`, `population of Japan` |

Chế độ thu thập bằng script chỉ cung cấp liên kết đối với công cụ này (trả về thẻ tri thức có cấu trúc chứ không phải danh sách trang web);
thêm `!wa` vào cuối từ khóa truy vấn trên DuckDuckGo cũng có thể đi thẳng tới, ví dụ `100 USD to CNY !wa`.

## II. 10 trang chuyên biệt (bổ sung qua `--vertical`, không tính vào cam kết 16 công cụ)

| id | Trang | Mẫu URL | Mô tả |
|---|---|---|---|
| `github` | GitHub | `https://github.com/search?q={q}&type=repositories` | Kho lưu trữ mã nguồn mở; có thể thu thập khi chưa đăng nhập, script đã thích ứng với cấu trúc trang mới |
| `stackoverflow` | Stack Overflow | `https://stackoverflow.com/search?q={q}` | Hỏi đáp lập trình; kết nối trực tiếp thường gặp lỗi 403, khuyến nghị đổi sang dùng `site:stackoverflow.com` qua Bing |
| `zhihu` | Zhihu | `https://www.zhihu.com/search?type=content&q={q}` | Chống cào mạnh, khuyến nghị dùng `site:zhihu.com` qua Baidu/Sogou |
| `bilibili` | Bilibili | `https://search.bilibili.com/all?keyword={q}` | Video hướng dẫn |
| `toutiao` | Toutiao | `https://so.toutiao.com/search?keyword={q}` | Tin tức/video ngắn |
| `juejin` | Juejin | `https://juejin.cn/search?query={q}` | Bài viết kỹ thuật Frontend/tiếng Trung |
| `scholar` | Google Scholar | `https://scholar.google.com/scholar?q={q}` | Bài báo khoa học, cần mạng quốc tế |
| `baiduxs` | Baidu Scholar | `https://xueshu.baidu.com/s?wd={q}` | Học thuật tiếng Trung, truy cập trực tiếp |
| `weibo` | Weibo | `https://s.weibo.com/weibo?q={q}` | Sự kiện nóng/dư luận |

Các trang chuyên biệt có chiến lược chống cào khác nhau, **mẹo chung**: khi thu thập trực tiếp thất bại, hãy quay lại công cụ tìm kiếm tổng hợp và thêm toán tử giới hạn `site:`,
ví dụ tìm `site:zhihu.com 大模型面试` trên Baidu, tìm `site:stackoverflow.com asyncio timeout` trên Bing,
tỷ lệ thành công cao hơn rõ rệt so với việc thu thập trực tiếp trang tìm kiếm nội bộ của trang web.

## III. Lựa chọn theo mục đích tìm kiếm

| Mục đích | Khuyến nghị môi trường nội địa | Khuyến nghị môi trường mạng quốc tế |
|---|---|---|
| Xác minh nhanh một sự kiện/tìm trang chủ chính thức | `bing-cn` → `baidu` | `google` → `duckduckgo` |
| Vấn đề kỹ thuật tiếng Anh/tra cứu lỗi | `bing-int` + `stackoverflow`(site: qua Bing) | `google` + `duckduckgo` + Stack Overflow |
| Chủ đề nóng, tin tức, dư luận tiếng Trung | `baidu` + `so360` + `sogou`/`weibo` | Google News / `google&tbs=qdr:d` |
| Bài viết tài khoản công khai WeChat | `weixin` → `sogou` | — |
| Mã nguồn mở/lựa chọn thư viện | `bing-int` + `github` | `github` + `google` |
| Bài báo học thuật | `baiduxs` + tìm kiếm CNKI từ bên ngoài trang | `scholar` |
| Tìm kiếm riêng tư (không lưu hồ sơ người dùng) | — | `duckduckgo`/`startpage`/`brave` |
| Toán học/tỷ giá/đơn vị/ngày tháng | Đưa trực tiếp liên kết WolframAlpha | `wolframalpha` |
| Video hướng dẫn | `bilibili`, `so360` | YouTube (có thể dùng phím tắt `!yt` trên DDG để chuyển nhanh) |

## IV. Cách chọn số lượng công cụ tìm kiếm

- **Không mặc định tra cứu toàn bộ 16 công cụ**: mỗi lần chỉ cần 2–4 công cụ liên quan nhất, vừa nhanh vừa thân thiện với trang web.
- Khi cần "đối chiếu chéo đa nguồn" (như kiểm chứng sự thật, so sánh lựa chọn), hãy chọn 3–5 công cụ bao phủ các chỉ mục khác nhau.
- Chỉ dùng `--all` khi rà soát toàn mạng, script sẽ gửi yêu cầu tuần tự với khoảng nghỉ tích hợp sẵn 1.5 giây; không rút ngắn khoảng nghỉ để quét hàng loạt.
