# Tra cứu nhanh toán tử tìm kiếm, bộ lọc thời gian và Bangs

Sử dụng kết hợp với SKILL.md. Script sẽ tự động thực hiện mã hóa URL; khi ghép liên kết thủ công hoặc dùng công cụ thu thập dữ liệu trang web,
vui lòng mã hóa phần trăm đối với khoảng trắng, chữ Hán, ký tự `&` và các ký tự tương tự (script đã xử lý sẵn, không cần chuyển đổi thủ công).

## I. Toán tử nâng cao phổ biến

| Toán tử | Ý nghĩa | Ví dụ | Google/Bing | Baidu/360/Sogou | DDG |
|---|---|---|---|---|---|
| `"cụm từ"` | Khớp chính xác cụm từ | `"mô hình ngôn ngữ lớn" ảo giác` | ✅ | ✅ | ✅ |
| `OR` / `|` | Bất kỳ từ khóa nào | `langchain OR llamaindex` | ✅ | Baidu/360 dùng `|` | ✅ |
| `-từ` | Loại trừ từ khóa | `python -snake` | ✅ | ✅ | ✅ |
| `site:tên_miền` | Tìm kiếm trong trang | `site:github.com transformer` | ✅ | ✅ | ✅ |
| `filetype:phần_mở_rộng` | Chỉ định loại tệp | `báo cáo thường niên filetype:pdf` | ✅ (Bing tương tự) | Baidu/360 ✅ | Dùng `f:pdf` |
| `intitle:từ` | Tiêu đề chứa từ khóa | `intitle:MCP hướng dẫn` | ✅ | ✅ | ✅ |
| `inurl:từ` | URL chứa từ khóa | `inurl:docs api` | ✅ | ✅ | Hỗ trợ một phần |
| `*` | Ký tự đại diện giữ chỗ | `"* như một dịch vụ" mô hình kinh doanh` | ✅ | Hỗ trợ yếu | ✅ |
| `( )` | Nhóm từ khóa | `(LLM OR mô hình lớn) đánh giá` | ✅ | Không hỗ trợ | ✅ |
| `《Tên tác phẩm》` | Khớp chính xác dấu ngoặc tên tác phẩm/sách | `《Lược sử loài người》 đánh giá sách` | — | ✅ Baidu | — |

Các tổ hợp thực dụng:

```text
site:docs.pytest.org fixture 报错        # 限定官方文档
filetype:pdf 2025 行业研究报告           # 找报告原文
"Connection reset" intitle:解决          # 找排错文章
大模型 评测 -广告 -推广                    # 降低软文干扰
```

Các toán tử đều có thể kết hợp chồng lên nhau, nhiều điều kiện nối với nhau bằng khoảng trắng mang nghĩa "VÀ".

## II. Lọc theo phạm vi thời gian

| Công cụ tìm kiếm | Tham số | Giá trị |
|---|---|---|
| Google / Google HK | `&tbs=qdr:X` | `h` giờ, `d` ngày, `w` tuần, `m` tháng, `y` năm |
| Sogou | `&tsn=X` | `1` một ngày, `2` một tuần, `3` một tháng, `4` một năm |
| DuckDuckGo | Trường biểu mẫu `df=X` | `d`/`w`/`m`/`y` (đã tích hợp sẵn trong script) |
| Baidu | `&gpc=stf%3D<起unix>%2C<止unix>%7Cstftype%3D2` | Dấu thời gian bắt đầu và kết thúc tùy chỉnh, cần tự quy đổi |
| Bing/360 | Không có tham số ngắn công khai ổn định | Dùng "từ khóa + năm" để thu hẹp phạm vi, hoặc chọn bộ lọc thời gian trong trình duyệt |

Script cung cấp tham số thống nhất cho ba công cụ đầu tiên: `--time h|d|w|m|y`.

```bash
python scripts/multi_search.py "AI 新闻" -e google --time d --fetch
python scripts/multi_search.py "发布会" -e sogou --time w --fetch
```

## III. DuckDuckGo Bangs (chuyển nhanh bằng `!`)

Đặt `!tên_bí_danh` ở đầu hoặc cuối cụm truy vấn, DDG sẽ chuyển thẳng đến kết quả tìm kiếm nội bộ của trang tương ứng, nhanh hơn việc đi vòng qua công cụ tìm kiếm:

| Bang | Đích đến | Bang | Đích đến |
|---|---|---|---|
| `!g` | Google | `!gh` | GitHub |
| `!so` | Stack Overflow | `!w` | Wikipedia |
| `!yt` | YouTube | `!b` | Bing |
| `!wa` | WolframAlpha | `!map` | Bản đồ |
| `!r` | Reddit | `!amz` | Amazon |
| `!tw` | X/Twitter | `!gi` | Google Hình ảnh |

Ví dụ: `tương thích phiên bản tensorflow cuda !gh` đi thẳng tới tìm kiếm GitHub; `100 USD to CNY !wa` đi thẳng tới kết quả tính toán.
Xem danh sách đầy đủ tại duckduckgo.com/bangs (9000+).

## IV. Kinh nghiệm xây dựng từ khóa truy vấn

1. **Khớp ngôn ngữ với chỉ mục**: Dùng từ tiếng Trung cho công cụ nội địa Trung Quốc, dùng từ tiếng Anh cho công cụ quốc tế; cùng một chủ đề có thể tìm một lượt cho mỗi ngôn ngữ
   (ví dụ: tiếng Trung "向量数据库选型" + tiếng Anh "vector database comparison 2026").
2. **Rộng trước hẹp sau**: Lượt đầu chỉ dùng 2–3 từ khóa cốt lõi; nếu kết quả phân tán thì thêm `""`, `site:`, `-từ_loại_trừ` để thu hẹp.
3. **Đặt thông báo lỗi trong dấu ngoặc kép**: Bọc đoạn thông báo lỗi đầy đủ bằng `""`, tỷ lệ tìm trúng tăng lên rõ rệt.
4. **Viết lại khi kết quả trống**: Đổi từ đồng nghĩa, đổi ngôn ngữ, bỏ bớt từ khóa thứ yếu; không gửi lặp lại nguyên văn.
5. **Đi đường vòng qua site: đối với trang chuyên biệt**: Tìm kiếm nội bộ trên Zhihu/Stack Overflow/WeChat có cơ chế chống thu thập dữ liệu mạnh,
   dùng `site:tên_miền từ_khóa` tìm trên Bing/Baidu sẽ ổn định hơn.
