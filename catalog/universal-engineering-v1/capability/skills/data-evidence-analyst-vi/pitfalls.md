# Các cạm bẫy phân tích — Ví dụ chi tiết

## Nghịch lý Simpson

**Bản chất:** Một xu hướng xuất hiện trong dữ liệu tổng hợp bị đảo ngược khi bạn phân tách theo một biến số then chốt.

**Ví dụ:**
- Tổng thể: Phương án A đạt tỷ lệ thành công 80%, Phương án B đạt 85% -> "B tốt hơn"
- Nhưng khi phân tách theo mức độ nghiêm trọng:
  - Ca nhẹ: A=90%, B=85% -> A tốt hơn
  - Ca nặng: A=70%, B=65% -> A tốt hơn
- Nghịch lý: A tốt hơn ở CẢ HAI nhóm, nhưng B trông có vẻ tốt hơn về tổng thể vì B nhận nhiều ca nhẹ hơn

**Cách phát hiện:** Luôn phân tách theo các biến gây nhiễu hiển nhiên (loại người dùng, khoảng thời gian, nguồn, mức độ nghiêm trọng) trước khi kết luận.

---

## Thiên lệch sống sót

**Bản chất:** Rút ra kết luận chỉ từ những "người sống sót" mà bỏ qua những người đã rời bỏ.

**Ví dụ:**
- "Những người dùng hoàn thành quy trình làm quen (onboarding) có tỷ lệ giữ chân 80%!"
- Vấn đề: Bạn chỉ đang nhìn vào những người dùng đã thể hiện sự cam kết bằng việc hoàn tất quy trình làm quen
- 60% người dùng đã bỏ dở quy trình làm quen không nằm trong tập dữ liệu "người dùng" của bạn

**Cách phát hiện:** Đặt câu hỏi "Ai KHÔNG có mặt trong tập dữ liệu này mà lẽ ra phải có?" Bao gồm cả người dùng đã rời bỏ, các lần thử thất bại và những người không chuyển đổi.

---

## So sánh các khoảng thời gian không tương đương

**Bản chất:** So sánh các chỉ số giữa những khoảng thời gian có độ dài hoặc đặc điểm khác nhau.

**Ví dụ:**
- Doanh thu tháng 2 (28 ngày) so với tháng 1 (31 ngày)
- Lưu lượng truy cập tuần lễ hội so với tuần bình thường
- Quý 4 (mùa lễ hội) so với Quý 1 đối với thương mại điện tử

**Cách phát hiện:**
- Chuẩn hóa theo mỗi ngày, mỗi người dùng hoặc mỗi phiên
- So sánh cùng kỳ năm trước (YoY) thay vì các tháng liền kề
- Đánh dấu rõ ràng các yếu tố mùa vụ

---

## p-Hacking (So sánh bội)

**Bản chất:** Chạy nhiều kiểm định thống kê cho đến khi tìm thấy một kết quả "có ý nghĩa thống kê", rồi chỉ báo cáo duy nhất kết quả đó.

**Ví dụ:**
- Kiểm định 20 phân khúc người dùng khác nhau để tìm chênh lệch về tỷ lệ chuyển đổi
- Ở mức p=0.05, theo xác suất ngẫu nhiên thuần túy đã có thể kỳ vọng 1 kết quả "có ý nghĩa"
- Báo cáo: "Phân khúc X cho thấy mức cải thiện có ý nghĩa thống kê!" (chọn lọc có chủ đích)

**Cách phát hiện:**
- Áp dụng hiệu chỉnh Bonferroni (chia alpha cho số lượng kiểm định)
- Đăng ký trước giả thuyết trước khi xem dữ liệu
- Báo cáo TẤT CẢ các kiểm định đã chạy, không chỉ những kiểm định có ý nghĩa

---

## Tương quan giả trong chuỗi thời gian

**Bản chất:** Hai biến số cùng có xu hướng biến động theo thời gian trông có vẻ tương quan với nhau, nhưng mối quan hệ đó là vô nghĩa.

**Ví dụ:**
- "Doanh thu và số lượng nhân viên tương quan tới 95%!"
- Cả hai đều tăng trưởng theo thời gian. Khi kiểm soát yếu tố thời gian, không có mối quan hệ nào.
- Kinh điển: "Doanh số kem tương quan với số ca tử vong do đuối nước" (cả hai đều tăng vào mùa hè)

**Cách phát hiện:**
- Loại bỏ xu hướng (detrend) khỏi cả hai chuỗi trước khi tính tương quan
- Kiểm tra xem mối quan hệ có còn giữ nguyên trong từng khoảng thời gian không
- Đặt câu hỏi: "Có cơ chế nhân quả nào không, hay chỉ là cùng chung xu hướng theo thời gian?"

---

## Cộng gộp tỷ lệ phần trăm

**Bản chất:** Tính trung bình cộng các tỷ lệ phần trăm thay vì tính lại từ tổng số gốc.

**Ví dụ:**
- Cửa hàng A: 10/100 = 10% chuyển đổi
- Cửa hàng B: 5/10 = 50% chuyển đổi
- Sai: "Tỷ lệ chuyển đổi trung bình là 30%"
- Đúng: 15/110 = 13.6% chuyển đổi

**Cách phát hiện:** Không bao giờ lấy trung bình cộng các tỷ lệ phần trăm. Cộng tổng tử số, cộng tổng mẫu số rồi tính lại.

---

## Thiên lệch chọn mẫu trong kiểm thử A/B

**Bản chất:** Nhóm thử nghiệm và nhóm đối chứng khác biệt một cách có hệ thống trước khi áp dụng tác động thử nghiệm.

**Ví dụ:**
- Người dùng chủ động đăng ký tính năng mới so với những người không đăng ký
- Nhóm dùng sớm (đăng ký vào thứ Hai) so với cuối tuần (đăng ký vào thứ Sáu)
- Người dùng nhìn thấy thử nghiệm (tải đủ nhanh) so với những người không thấy

**Cách phát hiện:**
- Xác minh các chỉ số trước thử nghiệm được cân bằng
- Sử dụng phân tích theo ý định điều trị (intention-to-treat)
- Kiểm tra sự hao hụt khác biệt giữa các nhóm

---

## Nhầm lẫn quan hệ nhân quả

**Bản chất:** Giả định X gây ra Y trong khi mối quan hệ thực tế có thể là: Y gây ra X, Z gây ra cả hai, hoặc chỉ là sự trùng hợp ngẫu nhiên.

**Ví dụ:**
- "Người dùng tích cực (power user) có tỷ lệ giữ chân cao hơn"
- Việc sử dụng tích cực gây ra tỷ lệ giữ chân cao? Hay chính những người dùng được giữ chân lâu dài mới trở thành người dùng tích cực theo thời gian? Hay một yếu tố thứ ba (vai trò công việc) thúc đẩy cả hai?

**Cách phát hiện:**
- Bạn có thể chạy một thử nghiệm không? (phân bổ ngẫu nhiên tác động thử nghiệm)
- Có tồn tại một thử nghiệm tự nhiên nào không? (thay đổi chính sách, triển khai tính năng)
- Tối thiểu: kiểm soát các biến gây nhiễu hiển nhiên
