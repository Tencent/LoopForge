# Find Skills · WorkBuddy Skill

Công cụ khám phá kỹ năng hai chế độ: theo ngữ cảnh + theo từ khóa (thay thế hoàn toàn plugin find-skills chính thức ban đầu).

Khi người dùng mô tả ngữ cảnh/nhu cầu bằng ngôn ngữ tự nhiên (như "tôi muốn làm một tấm áp phích", "giúp tôi phân tích cổ phiếu"), hoặc nói rõ "cài đặt kỹ năng / find skills / tìm skill", công cụ sẽ tự động tìm kiếm liên hợp qua 6 tầng **Tích hợp sẵn chính thức, Đã cài đặt cục bộ, SkillHub, XiaPing, GitHub, ClawHub** và đề xuất kỹ năng phù hợp nhất, hỗ trợ cài đặt chỉ với một cú nhấp.

## Tính năng

- **Hiểu ngữ nghĩa theo ngữ cảnh**: Tự động trích xuất ý định/lĩnh vực/từ khóa từ ngôn ngữ tự nhiên
- **Tìm kiếm liên hợp sáu tầng**: Tích hợp sẵn chính thức → Đã cài đặt cục bộ → Bộ nhớ đệm marketplace cục bộ → SkillHub → XiaPing → GitHub → ClawHub
- **Sắp xếp thông minh**: Ưu tiên đề xuất kỹ năng đã cài đặt, quy tắc khử trùng lặp đảm bảo không bị lặp lại
- **Lý do đề xuất**: Mỗi đề xuất đều kèm theo giải thích vì sao phù hợp với ngữ cảnh này
- **Cài đặt một chạm**: Tự động phát hiện client (WorkBuddy/CodeBuddy), hỗ trợ cài đặt từ mọi nguồn
- **Thay thế hoàn toàn find-skills chính thức**: Bao phủ toàn bộ tính năng gốc, đồng thời bổ sung tính năng quét kỹ năng tích hợp sẵn chính thức + quét kỹ năng đã cài đặt cục bộ + hiểu ngữ nghĩa theo ngữ cảnh

## Cài đặt

### Chợ kỹ năng WorkBuddy (Khuyên dùng)

Tìm kiếm "Find Skills" trong WorkBuddy để cài đặt chỉ với một cú nhấp.

### Cài đặt thủ công

```bash
git clone https://github.com/guipi888/find-skills.git \
  ~/.workbuddy/skills/find-skills
```

## Cách sử dụng

Chỉ cần mô tả trực tiếp ngữ cảnh trong cuộc trò chuyện WorkBuddy:

```
用户：我想做一个海报
助手：🔍 为你找到 3 个相关技能...（推荐结果）
```

## Kênh tìm kiếm kỹ năng

| Độ ưu tiên | Kênh | Mô tả |
|--------|------|------|
| 1 | Kỹ năng tích hợp sẵn chính thức | Có sẵn trong WorkBuddy, không cần cài đặt |
| 2 | Đã cài đặt cục bộ | Các kỹ năng bạn đã cài đặt sẵn |
| 3 | Bộ nhớ đệm marketplace cục bộ | Bộ nhớ đệm đã tải xuống trước đây |
| 4-① | Chợ chính thức SkillHub | Kỹ năng được chứng nhận chính thức |
| 4-② | Chợ kỹ năng XiaPing | Nguồn trọng điểm cho kỹ năng tiếng Trung |
| 4-③ | Kho mã nguồn mở GitHub | Tìm kiếm các kho lưu trữ chứa SKILL.md |
| 4-④ | ClawHub / Vercel Skills | Fallback |

## Cấu trúc dự án

```
find-skills/
├── SKILL.md           # 技能说明（本技能的核心）
├── LICENSE            # MIT License
├── README.md          # 本文件
└── .gitignore         # Git 忽略规则
```

## Về tác giả

**桂皮 Guipi** — Nhà phát triển AI Agent · Người thực hành mô hình Siêu cá nhân
Tập trung vào công cụ nâng cao hiệu suất AI và phương pháp luận công ty một người, giúp người bình thường dùng AI để trở thành siêu cá nhân

| Nền tảng | Tài khoản |
|------|------|
| 🐙 GitHub | [guipi888](https://github.com/guipi888) |
| 💬 WeChat | guipi996 (ghi rõ mục đích liên hệ) |

## Dự án liên quan

- [video-skill-router](https://github.com/guipi888/video-skill-router) — Bộ định tuyến kỹ năng sáng tạo video: siêu kỹ năng (meta-skill) AI video / animation, xác định thể loại video (quảng cáo thương mại / phổ biến kiến thức / khác) → tự động khám phá và cài đặt các gói kỹ năng như Manim/Remotion/Lottie → điều phối thực thi để xuất ra video hoàn chỉnh. Tìm kỹ năng chỉ là bước đầu tiên, sau khi tìm thấy còn phải tải xuống, cài đặt, điều phối thực thi — video-skill-router sẽ hoàn thiện nửa sau đó

## License

MIT License — Xem chi tiết tại [LICENSE](./LICENSE)
## License

MIT License — Xem chi tiết tại [LICENSE](./LICENSE)
