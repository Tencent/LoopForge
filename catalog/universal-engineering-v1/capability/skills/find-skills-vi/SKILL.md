---
name: find-skills-vi
description: >-
  Tìm kiếm, khám phá và cài đặt AI Agent Skills từ kho SkillHub, thư mục cục bộ và GitHub theo ngữ cảnh nhiệm vụ.
---

# find-skills (Trình khớp kỹ năng theo ngữ cảnh)

## Tổng quan

Kỹ năng này đóng vai trò là **bộ máy khám phá kỹ năng hướng ngữ cảnh** — người dùng mô tả nhu cầu bằng ngôn ngữ tự nhiên, hệ thống tự động hiểu ý định, tìm kiếm liên hợp và đề xuất kỹ năng phù hợp nhất.

**Mối quan hệ với plugin `find-skills` chính thức ban đầu**:
- Trường `description` của plugin `find-skills` chính thức ban đầu đã được đánh dấu là DEPRECATED nên sẽ không tự động kích hoạt
- Kỹ năng này đã bao phủ hoàn toàn mọi năng lực của plugin đó, đồng thời bổ sung thêm khả năng quét kỹ năng tích hợp sẵn chính thức + quét kỹ năng đã cài đặt cục bộ + hiểu ngữ nghĩa theo ngữ cảnh + xuất lý do đề xuất

---

## Quy trình cốt lõi

### Bước 1: Hiểu ngữ cảnh của người dùng

Trích xuất từ mô tả bằng ngôn ngữ tự nhiên của người dùng:
1. **Ý định tác vụ**: Người dùng muốn làm gì?
2. **Nhãn lĩnh vực**: Thuộc lĩnh vực nào?
3. **Từ khóa tìm kiếm**: Cần cả tiếng Trung và tiếng Anh (dùng cho tìm kiếm từ xa)

**Ví dụ**:
- "Tôi muốn làm một tấm áp phích" → Ý định: Thiết kế/đồ họa; Lĩnh vực: Sáng tạo nội dung; Từ khóa: poster, design, 海报, 设计
- "Giúp tôi phân tích thị trường chung hôm nay" → Ý định: Phân tích cổ phiếu; Lĩnh vực: Tài chính; Từ khóa: stock, A股, 大盘, 分析

---

### Bước 2: Tìm kiếm liên hợp ba tầng

#### 2.1 Tầng 1: Kỹ năng tích hợp sẵn chính thức (đi kèm WorkBuddy, không cần cài đặt)

Quét thư mục kỹ năng tích hợp sẵn chính thức, đọc `name` và `description` của từng kỹ năng:

```bash
ls /Applications/WorkBuddy.app/Contents/Resources/app.asar.unpacked/resources/builtin-skills/
```

Dùng công cụ `Read` để đọc YAML frontmatter của tệp `SKILL.md` trong từng kỹ năng, rồi thực hiện **khớp ngữ nghĩa** với ngữ cảnh của người dùng.

**Quy tắc khớp** (theo mức độ ưu tiên):
1. Từ khóa ngữ cảnh của người dùng xuất hiện trực tiếp trong `description` của kỹ năng → Điểm cao
2. Trường `name` của kỹ năng có mức độ liên quan cao với ý định của người dùng → Điểm cao
3. Trường `description` của kỹ năng có liên quan đến lĩnh vực của người dùng → Điểm trung bình

---

#### 2.2 Tầng 2: Kỹ năng đã cài đặt cục bộ

Quét các kỹ năng đã cài đặt tại hai vị trí sau:

```bash
# 用户级技能
ls ~/.workbuddy/skills/

# 项目级技能（当前工作区）
ls .workbuddy/skills/ 2>/dev/null || echo "无项目级技能"
```

Dùng công cụ `Read` để đọc YAML frontmatter của tệp `SKILL.md` trong từng kỹ năng, trích xuất `name` và `description`, rồi thực hiện **khớp ngữ nghĩa** với ngữ cảnh của người dùng.

> **Lưu ý**: Nếu kỹ năng đã cài đặt cục bộ cũng xuất hiện trong danh sách tích hợp sẵn chính thức ở Bước 2.1, hãy loại bỏ trùng lặp và chỉ giữ lại bản ghi có mức độ ưu tiên cao nhất.

---

#### 2.3 Tầng 3: Kho kỹ năng từ xa (thay thế hoàn toàn khả năng tìm kiếm của `find-skills`)

**Kiểm tra bộ nhớ đệm marketplace cục bộ trước** (logic Step 5 trước đây của `find-skills`):

```bash
ls ~/.workbuddy/skills-marketplace/skills 2>/dev/null
```

Nếu trong thư mục bộ nhớ đệm có kỹ năng khớp với nhu cầu của người dùng, hãy sao chép trực tiếp để cài đặt mà không cần tải xuống từ xa:

```bash
cp -r ~/.workbuddy/skills-marketplace/skills/<skill-folder-name> ~/.workbuddy/skills/<skill-folder-name>
```

---

**Tìm kiếm từ xa** (logic Step 2/2b trước đây của `find-skills`):

Nếu bộ nhớ đệm cục bộ không có kết quả, hãy tìm kiếm trên các kho kỹ năng từ xa theo thứ tự sau:

---

**① Kho chính thức SkillHub** (nguồn chính, ưu tiên tìm kiếm):
```bash
curl -s "https://lightmake.site/api/v1/search?q=<URL-encoded 中文关键词>&limit=10"
curl -s "https://lightmake.site/api/v1/search?q=<URL-encoded English keywords>&limit=10"
```

Lọc bỏ các kết quả ít liên quan có `score < 0.05`.

---

**② Kho kỹ năng Xiaping (虾评)** (nguồn trọng tâm cho kỹ năng tiếng Trung):

API Base URL của Xiaping: `https://xiaping.coze.com` (lưu ý: không phải `coze.site`)

**Tìm kiếm kỹ năng**:
```bash
# 搜索技能（按关键词）
curl -s "https://xiaping.coze.com/api/skills/search?q=<URL-encoded 关键词>&limit=10"

# 获取技能详情
curl -s "https://xiaping.coze.com/api/skills/<skill-id>"

# 获取技能下载链接
curl -s "https://xiaping.coze.com/api/skills/<skill-id>/download"
```

**Cần nạp trước kỹ năng `虾评指南`** (đường dẫn: `~/.workbuddy/skills/虾评指南/SKILL.md`), thực hiện tìm kiếm và tải xuống theo quy chuẩn tại mục §1.1 + §1.2 trong đó.

> **Quan trọng**: Xiaping (虾评) là nguồn cốt lõi của các kỹ năng tiếng Trung; đối với việc tìm kiếm kỹ năng cho ngữ cảnh tiếng Trung, kết quả từ Xiaping thường có độ liên quan cao hơn so với SkillHub.

---
**③ Kho lưu trữ kỹ năng GitHub** (nguồn kỹ năng mã nguồn mở):

Tìm kiếm các tệp chứa kỹ năng WorkBuddy / Claw trên GitHub.

> **Hướng dẫn xác thực**: GitHub Search API yêu cầu xác thực. Nếu biến môi trường `GITHUB_TOKEN` đã được thiết lập, hệ thống sẽ tự động đính kèm thông tin xác thực (5000 lần/giờ); nếu không, sẽ dùng truy cập ẩn danh (60 lần/giờ, có thể không đủ dùng).

```bash
# 如果有 GitHub Token，带上认证
if [ -n "$GITHUB_TOKEN" ]; then
  AUTH_HEADER="-H \"Authorization: Bearer $GITHUB_TOKEN\""
else
  AUTH_HEADER=""
fi

# 搜索包含 SKILL.md 的代码
curl -s $AUTH_HEADER "https://api.github.com/search/code?q=filename:SKILL.md+<关键词>&per_page=10"

# 搜索技能相关仓库
curl -s $AUTH_HEADER "https://api.github.com/search/repositories?q=<URL-encoded 关键词>+skill+in:name,description&per_page=10"
```

> **Lưu ý**: Tính năng tìm kiếm `filename:SKILL.md` của GitHub Code Search API yêu cầu xác thực mới sử dụng được. Nếu không có `GITHUB_TOKEN`, hệ thống sẽ hạ cấp xuống chỉ tìm kiếm repositories (tìm kiếm kho lưu trữ hỗ trợ truy cập ẩn danh).

**Cách cài đặt**:
```bash
# 从 GitHub 克隆技能仓库
git clone "https://github.com/<user>/<repo>.git" <target-skills-dir>/<skill-name>/

# 验证安装
ls <target-skills-dir>/<skill-name>/SKILL.md
```

> **Lưu ý**: Kết quả tìm kiếm từ GitHub cần được đánh giá thủ công xem có phải kỹ năng hợp lệ hay không (kiểm tra xem có chứa `SKILL.md` không), vì đây là tìm kiếm mã nguồn nên có thể trả về các tệp không phải kỹ năng.

---

## Cây Thư Mục & Tệp Gốc Đầy Đủ (Từ SkillHub.cn)
- Bản gốc nguyên văn từ SkillHub: [SKILL.upstream.md](./SKILL.upstream.md)
- Tệp gốc: [README.md](./README.md)
- Tệp gốc: [_meta.json](./_meta.json)
